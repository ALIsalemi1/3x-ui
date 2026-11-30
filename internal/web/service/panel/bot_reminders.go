package panel

import (
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

const (
	ReminderExpiry = 1
	ReminderQuota  = 2
)

type BotReminder struct {
	Subscription  model.BotSubscription
	BuyerId       int64
	Language      string
	Expiry        int64
	Total         int64
	Remaining     int64
	Flags         int
	PreviousFlags int
}

func reminderFlags(total, used, expiry, now int64) int {
	flags := 0
	if expiry > now && expiry-now <= int64(24*time.Hour/time.Millisecond) {
		flags |= ReminderExpiry
	}
	// Divide using floating point to avoid overflowing the byte counters.
	if total > 0 && float64(total-used)/float64(total) <= 0.2 {
		flags |= ReminderQuota
	}
	return flags
}

// Candidates are scoped through both the owner and customer. No reminders
// are sent to opted-out customers or disabled shops/subscriptions.
func (s *BotService) SubscriptionReminders(now time.Time) ([]BotReminder, error) {
	var subs []model.BotSubscription
	db := database.GetDB()
	err := db.Table("bot_subscriptions AS s").Select("s.*").
		Joins("JOIN bot_customers AS c ON c.id = s.customer_id AND c.owner_id = s.owner_id").
		Joins("JOIN bot_configs AS b ON b.owner_id = s.owner_id").
		Joins("JOIN client_traffics AS t ON t.email = s.client_email").
		Where("b.enabled = ? AND c.notifications_enabled = ? AND t.enable = ?", true, true, true).
		Where("(t.expiry_time > ? AND t.expiry_time <= ?) OR (t.total > 0 AND (t.total - t.up - t.down) <= t.total * 0.2)", now.UnixMilli(), now.Add(24*time.Hour).UnixMilli()).
		Order("s.id").Find(&subs).Error
	if err != nil {
		return nil, err
	}
	result := make([]BotReminder, 0)
	for _, sub := range subs {
		cfg, err := s.GetConfig(sub.OwnerId)
		if err != nil {
			return nil, err
		}
		if cfg.Presentation.DisableReminders {
			continue
		}
		var customer model.BotCustomer
		if err := db.Where("id = ? AND owner_id = ?", sub.CustomerId, sub.OwnerId).First(&customer).Error; err != nil {
			return nil, err
		}
		var traffic xray.ClientTraffic
		if err := db.Where("email = ?", sub.ClientEmail).First(&traffic).Error; err != nil {
			return nil, err
		}
		previous := sub.ReminderFlags
		if sub.ReminderExpiry != traffic.ExpiryTime || sub.ReminderTotal != traffic.Total {
			previous = 0
		}
		flags := reminderFlags(traffic.Total, traffic.Up+traffic.Down, traffic.ExpiryTime, now.UnixMilli()) &^ previous
		if flags == 0 {
			continue
		}
		remaining := traffic.Total - traffic.Up - traffic.Down
		if remaining < 0 {
			remaining = 0
		}
		result = append(result, BotReminder{Subscription: sub, BuyerId: customer.BuyerTgId, Language: customer.Language, Expiry: traffic.ExpiryTime, Total: traffic.Total, Remaining: remaining, Flags: flags, PreviousFlags: previous})
	}
	return result, nil
}

// Compare-and-swap prevents simultaneous job executions from sending the
// same warning twice; a failed Telegram send releases the claim for retry.
func (s *BotService) ClaimReminder(r BotReminder) (bool, error) {
	sub := r.Subscription
	res := database.GetDB().Model(&model.BotSubscription{}).
		Where("id = ? AND reminder_flags = ? AND reminder_expiry = ? AND reminder_total = ?", sub.Id, sub.ReminderFlags, sub.ReminderExpiry, sub.ReminderTotal).
		Updates(map[string]any{"reminder_flags": r.PreviousFlags | r.Flags, "reminder_expiry": r.Expiry, "reminder_total": r.Total})
	return res.RowsAffected == 1, res.Error
}

func (s *BotService) ReleaseReminder(r BotReminder) error {
	sub := r.Subscription
	return database.GetDB().Model(&model.BotSubscription{}).
		Where("id = ? AND reminder_flags = ? AND reminder_expiry = ? AND reminder_total = ?", sub.Id, r.PreviousFlags|r.Flags, r.Expiry, r.Total).
		Updates(map[string]any{"reminder_flags": sub.ReminderFlags, "reminder_expiry": sub.ReminderExpiry, "reminder_total": sub.ReminderTotal}).Error
}
