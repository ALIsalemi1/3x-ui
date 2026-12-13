package panel

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// Renewal adds the chosen package to the existing client. Never silently
// move credentials to another group of inbounds while changing package.
func compatibleRenewal(current, target model.BotPlan) bool {
	if current.OwnerId != target.OwnerId || !target.Enabled || target.IsTrial {
		return false
	}
	a, b := slices.Clone(current.InboundIds), slices.Clone(target.InboundIds)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		return false
	}
	if target.Id == current.Id {
		return true
	}
	if current.TrafficGB == 0 {
		return false
	}
	return (target.TrafficGB == 0 || target.TrafficGB > current.TrafficGB) && target.DurationDays >= current.DurationDays
}

// Keep unused traffic and active time. An expired service gets its full
// purchased duration from now, rather than losing days to its expired date.
func renewalAllowance(total, expiry int64, plan model.BotPlan, now int64) (int64, int64, error) {
	if plan.DurationDays <= 0 || int64(plan.DurationDays) > math.MaxInt64/msPerDay || plan.TrafficGB < 0 || math.IsNaN(plan.TrafficGB) || math.IsInf(plan.TrafficGB, 0) || plan.TrafficGB >= float64(math.MaxInt64)/bytesPerGB {
		return 0, 0, errors.New("invalid renewal allowance")
	}
	addTime := int64(plan.DurationDays) * msPerDay
	addBytes := int64(plan.TrafficGB * bytesPerGB)
	if total != 0 {
		if plan.TrafficGB == 0 {
			total = 0
		} else {
			if total > math.MaxInt64-addBytes {
				return 0, 0, errors.New("renewal traffic overflow")
			}
			total += addBytes
		}
	}
	if expiry < 0 {
		if expiry < math.MinInt64+addTime {
			return 0, 0, errors.New("renewal expiry overflow")
		}
		expiry -= addTime
	} else if expiry > 0 {
		expiry = max(expiry, now)
		if expiry > math.MaxInt64-addTime {
			return 0, 0, errors.New("renewal expiry overflow")
		}
		expiry += addTime
	}
	return total, expiry, nil
}

func (s *BotService) RenewalPlans(ownerId, subscriptionId int, buyerId int64) ([]model.BotPlan, error) {
	sub, err := s.GetSubscription(ownerId, subscriptionId)
	if err != nil {
		return nil, err
	}
	var customer model.BotCustomer
	if err := database.GetDB().Where("id = ? AND owner_id = ? AND buyer_tg_id = ?", sub.CustomerId, ownerId, buyerId).First(&customer).Error; err != nil {
		return nil, errors.New("subscription not found")
	}
	current, err := s.GetPlan(ownerId, sub.PlanId)
	if err != nil {
		return nil, err
	}
	plans, err := s.ListPlans(ownerId)
	if err != nil {
		return nil, err
	}
	result := make([]model.BotPlan, 0)
	for _, plan := range plans {
		if compatibleRenewal(*current, plan) && allowedRenewalInbounds(ownerId, plan.InboundIds) {
			result = append(result, plan)
		}
	}
	return result, nil
}

func (s *BotService) availableRenewalPlan(ownerId, subscriptionId, planId int, buyerId int64) (model.BotPlan, error) {
	plans, err := s.RenewalPlans(ownerId, subscriptionId, buyerId)
	if err != nil {
		return model.BotPlan{}, err
	}
	for _, plan := range plans {
		if plan.Id == planId {
			return plan, nil
		}
	}
	return model.BotPlan{}, errors.New("renewal plan unavailable")
}

func (s *BotService) PreviewRenewal(ownerId, subscriptionId, planId int, buyerId int64) (total, remaining, expiry, price int64, err error) {
	plan, err := s.availableRenewalPlan(ownerId, subscriptionId, planId, buyerId)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	sub, err := s.GetSubscription(ownerId, subscriptionId)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	record, err := (&service.ClientService{}).GetRecordByEmail(nil, sub.ClientEmail)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if record.OwnerId != ownerId {
		return 0, 0, 0, 0, errors.New("subscription owner has changed")
	}
	stats, err := s.GetSubscriptionStats(sub.ClientEmail)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	total, expiry, err = renewalAllowance(record.TotalGB, record.ExpiryTime, plan, time.Now().UnixMilli())
	return total, max(0, total-stats.Up-stats.Down), expiry, plan.PriceToman, err
}

func (s *BotService) CreateRenewalPlanOrder(ownerId, subscriptionId, planId int, buyerId int64, username string) (*model.BotOrder, error) {
	plan, err := s.availableRenewalPlan(ownerId, subscriptionId, planId, buyerId)
	if err != nil {
		return nil, err
	}
	order := s.newOrder(ownerId, model.BotOrderKindRenewal, plan.Id, subscriptionId, buyerId, username, 0, plan.PriceToman)
	order.PlanSnapshot = &plan
	if err := database.GetDB().Create(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}

func allowedRenewalInbounds(ownerId int, ids []int) bool {
	var owner model.User
	if database.GetDB().First(&owner, ownerId).Error != nil {
		return false
	}
	if owner.UsageLimit > 0 && owner.UsageUp+owner.UsageDown >= owner.UsageLimit {
		return false
	}
	if owner.Role == "reseller" && owner.AllowedInboundsMode == "select" {
		for _, id := range ids {
			if !slices.Contains(owner.AllowedInboundIds, id) {
				return false
			}
		}
	}
	return true
}
