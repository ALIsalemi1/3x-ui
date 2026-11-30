package panel

import (
	"errors"
	"slices"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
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
	// BulkAdjust adds bytes; zero cannot convert a bounded client to unlimited.
	if current.TrafficGB == 0 || target.TrafficGB == 0 {
		return false
	}
	return target.TrafficGB > current.TrafficGB && target.DurationDays >= current.DurationDays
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

func (s *BotService) CreateRenewalPlanOrder(ownerId, subscriptionId, planId int, buyerId int64, username string) (*model.BotOrder, error) {
	plans, err := s.RenewalPlans(ownerId, subscriptionId, buyerId)
	if err != nil {
		return nil, err
	}
	for _, plan := range plans {
		if plan.Id != planId {
			continue
		}
		order := s.newOrder(ownerId, model.BotOrderKindRenewal, plan.Id, subscriptionId, buyerId, username, 0, plan.PriceToman)
		if err := database.GetDB().Create(order).Error; err != nil {
			return nil, err
		}
		return order, nil
	}
	return nil, errors.New("renewal plan unavailable")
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
