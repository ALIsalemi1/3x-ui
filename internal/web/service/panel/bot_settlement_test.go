package panel

import (
	"errors"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
)

func settlementFixture(t *testing.T) (*BotService, *model.BotPlan) {
	t.Helper()
	setupBotTestDB(t)
	db := database.GetDB()
	u := model.User{Username: "store", Role: "reseller", AllowedInboundsMode: "all"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	ib := createTestInbound(t, "store")
	plan := model.BotPlan{OwnerId: u.Id, Name: "30 days", TrafficGB: 10, DurationDays: 30, PriceToman: 100, InboundIds: []int{ib.Id}, Enabled: true}
	s := &BotService{}
	if err := s.SavePlan(&plan); err != nil {
		t.Fatal(err)
	}
	return s, &plan
}

func TestShopInvoiceTermsAndTrialCleanup(t *testing.T) {
	s, p := settlementFixture(t)
	db := database.GetDB()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	o, e := s.CreatePurchaseOrder(p.OwnerId, p.Id, 2, "customer", 0, "", "")
	must(e)
	must(s.SubmitProof(o.Id, "receipt", "", ""))
	p.TrafficGB = 5
	p.DurationDays = 15
	must(s.SavePlan(p))
	_, email, e := s.ApproveOrder(o.Id, p.OwnerId)
	must(e)
	var client model.ClientRecord
	must(db.Where("email = ?", email).First(&client).Error)
	if client.TotalGB != 10*bytesPerGB || client.ExpiryTime != -30*msPerDay {
		t.Fatal("changed catalog affected an open order")
	}
	if _, _, e = s.ApproveOrder(o.Id, p.OwnerId); e == nil {
		t.Fatal("approved twice")
	}
	trial := *p
	trial.Id = 0
	trial.IsTrial = true
	trial.DurationDays = 1
	trial.Name = "trial"
	must(s.SavePlan(&trial))
	trialEmail, e := s.ClaimTrial(p.OwnerId, 3, "trialUser")
	must(e)
	p.IsTrial = true
	must(s.SavePlan(p))
	must(db.Model(&client).Update("expiry_time", time.Now().Add(-time.Hour).UnixMilli()).Error)
	must(s.CleanupExpiredTrials(time.Now().Add(48 * time.Hour)))
	var n int64
	must(db.Model(&model.ClientRecord{}).Where("email = ?", trialEmail).Count(&n).Error)
	if n != 0 {
		t.Fatal("old test plan was demoted but genuine expired trial remained")
	}
	must(db.First(&client, client.Id).Error)
	sub, e := s.GetSubscriptionByEmail(p.OwnerId, email)
	must(e)
	shown, e := s.SubscriptionPlan(*sub)
	must(e)
	if shown.IsTrial {
		t.Fatal("paid subscription became a trial")
	}
}

func TestShopDeliveryRecovery(t *testing.T) {
	s, p := settlementFixture(t)
	db := database.GetDB()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	c, e := s.GetOrCreateCustomer(p.OwnerId, 10, "member")
	must(e)
	must(s.CreditWallet(p.OwnerId, c.Id, model.BotWalletTxTopup, 200, 0, "fixture"))
	o, e := s.CreatePurchaseOrder(p.OwnerId, p.Id, 10, "member", 0, "", "")
	must(e)
	fail := errors.New("final write interrupted")
	once := true
	must(db.Callback().Update().Before("gorm:update").Register("review:final_write", func(tx *gorm.DB) {
		attrs, ok := tx.Statement.Dest.(map[string]any)
		if once && ok && tx.Statement.Table == "bot_orders" && attrs["status"] == model.BotOrderApproved {
			once = false
			tx.AddError(fail)
		}
	}))
	_, _, e = s.PayOrderFromWallet(o.Id)
	if !errors.Is(e, fail) {
		t.Fatalf("expected simulated write failure, got %v", e)
	}
	pending, e := s.GetOrder(p.OwnerId, o.Id)
	must(e)
	if pending.Status != model.BotOrderDelivered {
		t.Fatal(pending.Status)
	}
	if _, _, e = s.PayOrderFromWallet(o.Id); e == nil {
		t.Fatal("second payment accepted")
	}
	must(s.FinishDeliveredOrders())
	must(s.FinishDeliveredOrders())
	var n int64
	must(db.Model(&model.BotSubscription{}).Where("customer_id=?", c.Id).Count(&n).Error)
	past, e := s.GetOrder(p.OwnerId, o.Id)
	must(e)
	must(db.First(c, c.Id).Error)
	if past.Status != model.BotOrderApproved || c.WalletBalanceToman != 100 || n != 1 || past.ClientEmail == "" {
		t.Fatalf("status=%s balance=%d subs=%d", past.Status, c.WalletBalanceToman, n)
	}
}

func TestShopRenewalSnapshotAndWalletRefund(t *testing.T) {
	s, p := settlementFixture(t)
	db := database.GetDB()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	c, e := s.GetOrCreateCustomer(p.OwnerId, 7, "buyer")
	must(e)
	must(s.CreditWallet(p.OwnerId, c.Id, model.BotWalletTxTopup, 300, 0, "fixture"))
	o, e := s.CreatePurchaseOrder(p.OwnerId, p.Id, 7, "buyer", 0, "", "")
	must(e)
	_, email, e := s.PayOrderFromWallet(o.Id)
	must(e)
	sub, e := s.GetSubscriptionByEmail(p.OwnerId, email)
	must(e)
	renew, e := s.CreateRenewalPlanOrder(p.OwnerId, sub.Id, p.Id, 7, "buyer")
	must(e)
	p.TrafficGB = 1
	p.DurationDays = 5
	must(s.SavePlan(p))
	_, _, e = s.PayOrderFromWallet(renew.Id)
	must(e)
	var client model.ClientRecord
	must(db.Where("email = ?", email).First(&client).Error)
	if client.TotalGB != 20*bytesPerGB || client.ExpiryTime != -60*msPerDay {
		t.Fatal("renewal lost saved terms")
	}
	duplicate, e := s.CreatePurchaseOrder(p.OwnerId, p.Id, 7, "buyer", 0, "", email)
	must(e)
	if _, _, e = s.PayOrderFromWallet(duplicate.Id); e == nil {
		t.Fatal("duplicate client accepted")
	}
	must(db.First(c, c.Id).Error)
	pending, e := s.GetOrder(p.OwnerId, duplicate.Id)
	must(e)
	if c.WalletBalanceToman != 100 || pending.Status != model.BotOrderPendingPayment || pending.PayFromWallet {
		t.Fatal("failed order was not refunded and restored")
	}
}

func TestShopLegacyPendingInvoice(t *testing.T) {
	s, p := settlementFixture(t)
	o := s.newOrder(p.OwnerId, model.BotOrderKindPurchase, p.Id, 0, 9, "old", 0, 100)
	if err := database.GetDB().Create(o).Error; err != nil {
		t.Fatal(err)
	}
	p.DurationDays = 2
	if s.SavePlan(p) == nil || s.DeletePlan(p.OwnerId, p.Id) == nil {
		t.Fatal("legacy open order lost its plan")
	}
	if err := s.SubmitProof(o.Id, "receipt", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ApproveOrder(o.Id, p.OwnerId); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlan(p); err != nil {
		t.Fatal(err)
	}
}

func TestShopSimultaneousPayment(t *testing.T) {
	s, p := settlementFixture(t)
	c, err := s.GetOrCreateCustomer(p.OwnerId, 55, "buyer")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CreditWallet(p.OwnerId, c.Id, model.BotWalletTxTopup, 300, 0, "fixture"); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreatePurchaseOrder(p.OwnerId, p.Id, 55, "buyer", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	result := make(chan error, 2)
	for range 2 {
		go func() { <-start; _, _, err := s.PayOrderFromWallet(o.Id); result <- err }()
	}
	close(start)
	a, b := <-result, <-result
	if (a == nil) == (b == nil) {
		t.Fatalf("expected just one success: %v / %v", a, b)
	}
	if err = database.GetDB().First(c, c.Id).Error; err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSubscriptions(p.OwnerId, c.Id)
	if err != nil || len(list) != 1 || c.WalletBalanceToman != 200 {
		t.Fatalf("subscriptions=%d balance=%d err=%v", len(list), c.WalletBalanceToman, err)
	}
}
