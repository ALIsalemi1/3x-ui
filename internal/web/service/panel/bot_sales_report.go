package panel

import (
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

type BotSalesPeriod struct {
	RevenueToman int64 `json:"revenueToman"`
	Purchases    int64 `json:"purchases"`
	Renewals     int64 `json:"renewals"`
}

type BotSalesReport struct {
	OwnerId         int            `json:"ownerId"`
	Username        string         `json:"username"`
	Today           BotSalesPeriod `json:"today"`
	Month           BotSalesPeriod `json:"month"`
	ActiveCustomers int64          `json:"activeCustomers"`
	Timezone        string         `json:"timezone"`
}

// Approval time determines the sale period. Wallet top-ups and free trials
// are not sales, so they never inflate revenue or conversion counts.
func (s *BotService) SalesReport(ownerId int, now time.Time) (*BotSalesReport, error) {
	loc, err := (&service.SettingService{}).GetTimeLocation()
	if err != nil {
		return nil, err
	}
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	report := &BotSalesReport{OwnerId: ownerId, Timezone: loc.String()}
	db := database.GetDB()
	if err := db.Model(&model.User{}).Where("id = ?", ownerId).Select("username").Scan(&report.Username).Error; err != nil {
		return nil, err
	}
	for _, period := range []struct {
		start  time.Time
		result *BotSalesPeriod
	}{{today, &report.Today}, {month, &report.Month}} {
		err := db.Model(&model.BotOrder{}).
			Where("owner_id = ? AND status = ? AND kind IN ? AND final_amount_toman > 0 AND reviewed_at >= ? AND reviewed_at <= ?", ownerId, model.BotOrderApproved, []string{model.BotOrderKindPurchase, model.BotOrderKindRenewal}, period.start.UnixMilli(), now.UnixMilli()).
			Select("COALESCE(SUM(final_amount_toman),0) AS revenue_toman, COALESCE(SUM(CASE WHEN kind = 'purchase' THEN 1 ELSE 0 END),0) AS purchases, COALESCE(SUM(CASE WHEN kind = 'renewal' THEN 1 ELSE 0 END),0) AS renewals").Scan(period.result).Error
		if err != nil {
			return nil, err
		}
	}
	err = db.Table("bot_subscriptions AS s").Joins("JOIN client_traffics AS t ON t.email = s.client_email").
		Where("s.owner_id = ? AND t.enable = ? AND (t.expiry_time <= 0 OR t.expiry_time > ?) AND (t.total = 0 OR t.up + t.down < t.total)", ownerId, true, now.UnixMilli()).
		Distinct("s.customer_id").Count(&report.ActiveCustomers).Error
	return report, err
}

func (s *BotService) SalesReports(now time.Time) ([]BotSalesReport, error) {
	var owners []int
	if err := database.GetDB().Model(&model.BotConfig{}).Order("owner_id").Pluck("owner_id", &owners).Error; err != nil {
		return nil, err
	}
	reports := make([]BotSalesReport, 0, len(owners))
	for _, id := range owners {
		report, err := s.SalesReport(id, now)
		if err != nil {
			return nil, err
		}
		reports = append(reports, *report)
	}
	return reports, nil
}
