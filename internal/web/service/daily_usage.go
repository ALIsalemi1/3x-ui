package service

import (
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const usageDays = 30

var usageLocation atomic.Pointer[time.Location]

func SetUsageLocation(loc *time.Location) { usageLocation.Store(loc) }

func usageTime(now time.Time) time.Time {
	if loc := usageLocation.Load(); loc != nil {
		return now.In(loc)
	}
	return now
}

type dailyDeltas map[int]model.DailyUsage

func (d *dailyDeltas) add(id int, up, down int64) {
	if id <= 0 || (up <= 0 && down <= 0) {
		return
	}
	if *d == nil {
		*d = make(dailyDeltas)
	}
	row := (*d)[id]
	row.TrafficID = id
	row.Up = addScaledTraffic(row.Up, max(0, up))
	row.Down = addScaledTraffic(row.Down, max(0, down))
	(*d)[id] = row
}

// Use a savepoint so a failed chart write cannot discard quota updates.
// A rollback of the outer traffic transaction also rolls back the chart.
func (d dailyDeltas) record(tx *gorm.DB, now time.Time) {
	if len(d) == 0 {
		return
	}
	day := usageTime(now).Format(time.DateOnly)
	rows := make([]model.DailyUsage, 0, len(d))
	for _, id := range slices.Sorted(maps.Keys(d)) {
		row := d[id]
		row.Day = day
		rows = append(rows, row)
	}
	err := tx.Transaction(func(sp *gorm.DB) error {
		return sp.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "traffic_id"}, {Name: "day"}},
			DoUpdates: clause.Assignments(map[string]any{
				"up":   gorm.Expr("daily_usages.up + excluded.up"),
				"down": gorm.Expr("daily_usages.down + excluded.down"),
			}),
		}).CreateInBatches(rows, 200).Error
	})
	if err != nil {
		logger.Warning("daily traffic history write failed: ", err)
	}
}

func PruneDailyUsage() {
	cutoff := usageTime(time.Now()).AddDate(0, 0, 1-usageDays).Format(time.DateOnly)
	if err := database.GetDB().Where("day < ?", cutoff).Delete(&model.DailyUsage{}).Error; err != nil {
		logger.Warning("daily traffic history cleanup failed: ", err)
	}
}

// SubscriptionDailyUsage receives the same authorized identities as the usage card.
// Return a calendar series without exposing client IDs or creating data on page views.
func SubscriptionDailyUsage(emails []string, now time.Time) []model.DailyUsage {
	if len(emails) == 0 {
		return nil
	}
	end := usageTime(now)
	start := end.AddDate(0, 0, 1-usageDays)
	db := database.GetDB()
	ids := db.Model(&xray.ClientTraffic{}).Select("id").Where("email IN ?", emails)
	var rows []model.DailyUsage
	if err := db.Model(&model.DailyUsage{}).Select("day, SUM(up) AS up, SUM(down) AS down").
		Where("traffic_id IN (?) AND day BETWEEN ? AND ?", ids, start.Format(time.DateOnly), end.Format(time.DateOnly)).
		Group("day").Scan(&rows).Error; err != nil {
		logger.Warning("daily traffic history unavailable: ", err)
		return nil
	}
	byDay := make(map[string]model.DailyUsage, len(rows))
	for _, r := range rows {
		byDay[r.Day] = r
	}
	result := make([]model.DailyUsage, usageDays)
	for i := range result {
		day := start.AddDate(0, 0, i).Format(time.DateOnly)
		result[i] = byDay[day]
		result[i].Day = day
	}
	return result
}
