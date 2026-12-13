package panel

import (
	"errors"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"gorm.io/gorm"
)

// SubscriptionStats is the live traffic/expiry snapshot for a subscription's
// underlying client, read from xray.ClientTraffic (not the Bot* tables).
type SubscriptionStats struct {
	Up, Down, Total, ExpiryTime int64
	Enable                      bool
}

func (s *BotService) GetSubscriptionStats(clientEmail string) (*SubscriptionStats, error) {
	var tr xray.ClientTraffic
	if err := database.GetDB().Where("email = ?", clientEmail).First(&tr).Error; err != nil {
		return nil, err
	}
	return &SubscriptionStats{Up: tr.Up, Down: tr.Down, Total: tr.Total, ExpiryTime: tr.ExpiryTime, Enable: tr.Enable}, nil
}

// An explicit issuance record takes precedence over changes to the catalog.
func (s *BotService) SubscriptionPlan(sub model.BotSubscription) (*model.BotPlan, error) {
	plan, err := s.GetPlan(sub.OwnerId, sub.PlanId)
	if sub.IssuedClientId > 0 && sub.TrialExpiry > 0 {
		if err != nil {
			return &model.BotPlan{IsTrial: true, Name: sub.ClientEmail}, nil
		}
		plan.IsTrial = true
	} else if sub.IssuedClientId > 0 && err == nil {
		plan.IsTrial = false
	}
	return plan, err
}

func (s *BotService) ListSubscriptions(ownerId, customerId int) ([]model.BotSubscription, error) {
	var subs []model.BotSubscription
	err := database.GetDB().Where("owner_id = ? AND customer_id = ?", ownerId, customerId).
		Order("id DESC").Find(&subs).Error
	return subs, err
}

func (s *BotService) GetSubscription(ownerId, id int) (*model.BotSubscription, error) {
	sub := &model.BotSubscription{}
	err := database.GetDB().Where("id = ? AND owner_id = ?", id, ownerId).First(sub).Error
	return sub, err
}

// GetSubscriptionByEmail looks up a subscription by its client's email —
// used right after a purchase/renewal settles, when the caller only has the
// provisioned/renewed client's email, not the BotSubscription id.
func (s *BotService) GetSubscriptionByEmail(ownerId int, email string) (*model.BotSubscription, error) {
	sub := &model.BotSubscription{}
	err := database.GetDB().Where("owner_id = ? AND client_email = ?", ownerId, email).First(sub).Error
	return sub, err
}

// GetSubscriptionConfigs builds the subscription URL for a client, reusing
// the same host/path/TLS resolution the admin Telegram bot and web panel
// already use (service.BuildSubscriptionURLs) rather than re-deriving it.
func (s *BotService) GetSubscriptionConfigs(clientEmail string) (subURL string, err error) {
	inboundSvc := &service.InboundService{}
	settingSvc := &service.SettingService{}
	subURL, _, err = service.BuildSubscriptionURLs(inboundSvc, settingSvc, clientEmail, "")
	return subURL, err
}

// GetClientConfigLinks returns the client's individual per-protocol share
// links (vless://, vmess://, trojan://, ...), one per attached inbound —
// what "Get configs" actually hands the buyer, as opposed to the aggregate
// /sub/<subId> URL from GetSubscriptionConfigs.
func (s *BotService) GetClientConfigLinks(clientEmail string) ([]string, error) {
	inboundSvc := &service.InboundService{}
	settingSvc := &service.SettingService{}
	host, _ := service.ResolveFallbackHost(settingSvc, "")
	return inboundSvc.GetAllClientLinks(host, clientEmail)
}

// RevokeLink issues fresh credentials for the subscription's client —
// invalidating every previously shared link/config — without touching
// traffic, quota, or expiry. See ClientService.RegenerateCredentialsByEmail.
func (s *BotService) RevokeLink(ownerId, subscriptionId int) (newSubID string, err error) {
	sub, err := s.GetSubscription(ownerId, subscriptionId)
	if err != nil {
		return "", err
	}
	inboundSvc := &service.InboundService{}
	clientSvc := &service.ClientService{}
	_, newSubID, err = clientSvc.RegenerateCredentialsByEmail(inboundSvc, sub.ClientEmail)
	return newSubID, err
}

func (s *BotService) SetAutoRenew(ownerId, subscriptionId int, enabled bool) error {
	result := database.GetDB().Model(&model.BotSubscription{}).
		Where("id = ? AND owner_id = ?", subscriptionId, ownerId).
		Update("auto_renew_enabled", enabled)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CleanupExpiredTrials removes the underlying expired clients while retaining
// the bot's order history and the one-trial-per-customer flag.
func (s *BotService) CleanupExpiredTrials(now time.Time) error {
	db := database.GetDB()
	var subs []model.BotSubscription
	if err := db.Model(&model.BotSubscription{}).
		Joins("JOIN clients tr ON tr.email = bot_subscriptions.client_email AND tr.owner_id = bot_subscriptions.owner_id").
		Where("bot_subscriptions.issued_client_id = tr.id AND bot_subscriptions.trial_expiry = tr.expiry_time AND tr.expiry_time > 0 AND tr.expiry_time <= ?", now.UnixMilli()).
		Find(&subs).Error; err != nil {
		return err
	}

	clients := &service.ClientService{}
	var failures error
	for _, sub := range subs {
		var renewals int64
		if err := db.Model(&model.BotOrder{}).
			Where("owner_id = ? AND subscription_id = ? AND kind = ?", sub.OwnerId, sub.Id, model.BotOrderKindRenewal).
			Where("status IN ?", []string{model.BotOrderPendingPayment, model.BotOrderPendingReview, model.BotOrderProcessing, model.BotOrderDelivered, model.BotOrderApproved}).
			Count(&renewals).Error; err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if renewals > 0 {
			continue
		}
		record, err := clients.GetRecordByEmail(nil, sub.ClientEmail)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if record.Id != sub.IssuedClientId || record.ExpiryTime != sub.TrialExpiry || record.OwnerId != sub.OwnerId || record.ExpiryTime <= 0 || record.ExpiryTime > now.UnixMilli() {
			continue
		}
		restart, err := clients.Delete(&service.InboundService{}, record.Id, false)
		if restart {
			(&service.XrayService{}).SetToNeedRestart()
		}
		failures = errors.Join(failures, err)
	}
	return failures
}
