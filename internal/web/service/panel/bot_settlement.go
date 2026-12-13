package panel

import (
	"errors"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
)

var errDeliveryUncertain = errors.New("delivery needs reconciliation")

func changedOrder(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("order or subscription state changed")
	}
	return nil
}

func (s *BotService) PayOrderFromWallet(id int) (*model.BotOrder, string, error) {
	return s.processOrder(id, 0, true)
}

func (s *BotService) ApproveOrder(id, reviewer int) (*model.BotOrder, string, error) {
	return s.processOrder(id, reviewer, false)
}

func (s *BotService) processOrder(id, reviewer int, wallet bool) (*model.BotOrder, string, error) {
	db := database.GetDB()
	o := &model.BotOrder{}
	if err := db.First(o, id).Error; err != nil {
		return nil, "", err
	}
	expected := model.BotOrderPendingReview
	if wallet {
		expected = model.BotOrderPendingPayment
		if o.Kind == model.BotOrderKindTopup {
			return nil, "", errors.New("a wallet top-up requires an external payment method")
		}
	}
	if o.Status != expected {
		return nil, "", errors.New("order is no longer pending")
	}
	customer, err := s.GetOrCreateCustomer(o.OwnerId, o.BuyerTgId, o.BuyerUsername)
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UnixMilli()
	// Claim and debit together. Client provisioning runs outside this transaction.
	err = db.Transaction(func(tx *gorm.DB) error {
		if o.Kind == model.BotOrderKindRenewal {
			var sub model.BotSubscription
			if err := database.LockForUpdate(tx).Where("owner_id = ? AND customer_id = ?", o.OwnerId, customer.Id).First(&sub, o.SubscriptionId).Error; err != nil {
				return err
			}
			var active int64
			if err := tx.Model(&model.BotOrder{}).Where("subscription_id = ? AND status IN ?", sub.Id, []string{model.BotOrderProcessing, model.BotOrderDelivered}).Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return errors.New("renewal already being processed")
			}
		}
		next := model.BotOrderProcessing
		if o.Kind == model.BotOrderKindTopup {
			next = model.BotOrderApproved
		}
		if err := changedOrder(tx.Model(&model.BotOrder{}).Where("id = ? AND status = ? AND final_amount_toman = ?", id, expected, o.FinalAmountToman).
			Updates(map[string]any{"status": next, "pay_from_wallet": wallet, "paid_at": now, "reviewed_at": now, "reviewed_by": reviewer})); err != nil {
			return err
		}
		if wallet {
			return debitWalletTx(tx, o.OwnerId, customer.Id, model.BotWalletTxPurchase, o.FinalAmountToman, id, "order "+o.PublicToken)
		}
		if o.Kind == model.BotOrderKindTopup {
			return creditWalletTx(tx, o.OwnerId, customer.Id, model.BotWalletTxTopup, o.FinalAmountToman, id, "wallet top-up")
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	o.PayFromWallet = wallet
	o.PaidAt = now
	o.ReviewedAt = now
	o.ReviewedBy = reviewer
	if o.Kind == model.BotOrderKindTopup {
		o.Status = model.BotOrderApproved
		s.afterSettled(o)
		return o, "", nil
	}
	email, err := s.settleOrder(o, customer, false)
	if err != nil {
		return nil, "", s.undoSettlement(o, customer, false, err)
	}
	if err = s.finishDelivery(o); err != nil {
		return nil, "", err
	}
	return o, email, nil
}

// Never reopen a payment when the external client operation may have committed.
func (s *BotService) undoSettlement(o *model.BotOrder, c *model.BotCustomer, trial bool, cause error) error {
	if errors.Is(cause, errDeliveryUncertain) {
		return cause
	}
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		status := o.Status
		if trial {
			status = model.BotOrderCanceled
		}
		if err := changedOrder(tx.Model(&model.BotOrder{}).Where("id = ? AND status = ?", o.Id, model.BotOrderProcessing).
			Updates(map[string]any{"status": status, "client_email": "", "pay_from_wallet": false, "paid_at": 0, "reviewed_at": 0, "reviewed_by": 0})); err != nil {
			return err
		}
		if trial {
			return tx.Model(c).Update("trial_used", false).Error
		}
		if o.PayFromWallet {
			return creditWalletTx(tx, o.OwnerId, c.Id, model.BotWalletTxRefund, o.FinalAmountToman, o.Id, "refund: settlement failed")
		}
		return nil
	})
	if err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

// Store the intended identity before any non-transactional inbound updates.
func rememberDeliveryTarget(o *model.BotOrder, email string) error {
	return changedOrder(database.GetDB().Model(&model.BotOrder{}).Where("id = ? AND status = ?", o.Id, model.BotOrderProcessing).Update("client_email", email))
}

func recordDelivery(o *model.BotOrder, email string, save func(*gorm.DB) error) error {
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := save(tx); err != nil {
			return err
		}
		return changedOrder(tx.Model(&model.BotOrder{}).Where("id = ? AND status = ?", o.Id, model.BotOrderProcessing).
			Updates(map[string]any{"status": model.BotOrderDelivered, "client_email": email}))
	})
	if err != nil {
		return errors.Join(errDeliveryUncertain, err)
	}
	o.ClientEmail = email
	return nil
}

func (s *BotService) finishDelivery(o *model.BotOrder) error {
	updates := map[string]any{"status": model.BotOrderApproved}
	if o.PaidAt == 0 {
		now := time.Now().UnixMilli()
		updates["paid_at"] = now
		updates["reviewed_at"] = now
	}
	result := database.GetDB().Model(&model.BotOrder{}).Where("id = ? AND status = ?", o.Id, model.BotOrderDelivered).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if err := database.GetDB().First(o, o.Id).Error; err != nil {
			return err
		}
		if o.Status != model.BotOrderApproved {
			return errDeliveryUncertain
		}
		return nil
	}
	o.Status = model.BotOrderApproved
	if o.PlanSnapshot == nil || !o.PlanSnapshot.IsTrial {
		s.afterSettled(o)
	}
	return nil
}

// Resume only confirmed deliveries. No second wallet charge or client mutation.
func (s *BotService) FinishDeliveredOrders() error {
	var orders []model.BotOrder
	if err := database.GetDB().Where("status = ?", model.BotOrderDelivered).Find(&orders).Error; err != nil {
		return err
	}
	var failures error
	for i := range orders {
		failures = errors.Join(failures, s.finishDelivery(&orders[i]))
	}
	return failures
}
