package panel

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func setupBotTestDB(t *testing.T) {
	t.Helper()
	if err := database.InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
}

func createTestInbound(t *testing.T, tag string) *model.Inbound {
	t.Helper()
	ib := &model.Inbound{
		Tag:            tag,
		Enable:         true,
		Listen:         "0.0.0.0",
		Port:           0,
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"tcp"}`,
		Settings:       `{"clients":[]}`,
	}
	if err := database.GetDB().Create(ib).Error; err != nil {
		t.Fatalf("create inbound %s: %v", tag, err)
	}
	return ib
}

func TestApproveOrder_RejectsDisallowedInbound(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()

	allowed := createTestInbound(t, "allowed")
	disallowed := createTestInbound(t, "disallowed")

	reseller := &model.User{
		Username:            "reseller1",
		Role:                "reseller",
		AllowedInboundsMode: "select",
		AllowedInboundIds:   []int{allowed.Id},
	}
	if err := db.Create(reseller).Error; err != nil {
		t.Fatalf("create reseller: %v", err)
	}

	plan := &model.BotPlan{
		OwnerId:      reseller.Id,
		Name:         "test plan",
		TrafficGB:    10,
		DurationDays: 30,
		PriceToman:   100000,
		InboundIds:   []int{disallowed.Id},
		Enabled:      true,
	}
	if err := db.Create(plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	order := &model.BotOrder{
		OwnerId: reseller.Id,
		PlanId:  plan.Id,
		Status:  model.BotOrderPendingReview,
	}
	if err := db.Create(order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}

	svc := &BotService{}
	if _, _, err := svc.ApproveOrder(order.Id, reseller.Id); err == nil {
		t.Fatal("ApproveOrder succeeded for a plan referencing an inbound outside the reseller's allowed set, want error")
	}

	var reloaded model.BotOrder
	if err := db.First(&reloaded, order.Id).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if reloaded.Status != model.BotOrderPendingReview {
		t.Fatalf("order status = %q after rejected approval, want unchanged %q", reloaded.Status, model.BotOrderPendingReview)
	}

	var clientCount int64
	db.Model(&model.ClientRecord{}).Where("owner_id = ?", reseller.Id).Count(&clientCount)
	if clientCount != 0 {
		t.Fatalf("client count = %d after rejected approval, want 0 — no client should be provisioned", clientCount)
	}
}

func TestApproveOrder_Success(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()

	ib := createTestInbound(t, "allowed")

	reseller := &model.User{
		Username:            "reseller1",
		Role:                "reseller",
		AllowedInboundsMode: "select",
		AllowedInboundIds:   []int{ib.Id},
	}
	if err := db.Create(reseller).Error; err != nil {
		t.Fatalf("create reseller: %v", err)
	}

	plan := &model.BotPlan{
		OwnerId:      reseller.Id,
		Name:         "test plan",
		TrafficGB:    0.1,
		DurationDays: 30,
		PriceToman:   100000,
		InboundIds:   []int{ib.Id},
		Enabled:      true,
	}
	if err := db.Create(plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	svc := &BotService{}
	method := &model.BotPaymentMethod{
		OwnerId: reseller.Id,
		Type:    "card",
		Label:   "Test payment",
		Value:   "fixture only",
		Enabled: true,
	}
	if err := svc.SavePaymentMethod(method); err != nil {
		t.Fatal(err)
	}
	order, err := svc.CreatePurchaseOrder(reseller.Id, plan.Id, 4242, "buyer", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOrderPaymentMethod(order.Id, method.Id); err != nil {
		t.Fatal(err)
	}
	if err := svc.SubmitProof(order.Id, "test receipt", "test-photo", "test-reference"); err != nil {
		t.Fatal(err)
	}
	queue, err := svc.ListOrders(reseller.Id, model.BotOrderPendingReview)
	if err != nil || len(queue) != 1 || queue[0].Id != order.Id || queue[0].PaymentMethodId != method.Id || queue[0].ProofTgFileId != "test-photo" {
		t.Fatalf("purchase proof not in review queue: orders=%v, error=%v", queue, err)
	}
	updated, email, err := svc.ApproveOrder(order.Id, reseller.Id)
	if err != nil {
		t.Fatalf("ApproveOrder: %v", err)
	}
	if updated.Status != model.BotOrderApproved {
		t.Fatalf("order status = %q, want %q", updated.Status, model.BotOrderApproved)
	}
	if email == "" {
		t.Fatal("ApproveOrder returned an empty client email")
	}

	client := &model.ClientRecord{}
	if err := db.Where("email = ?", email).First(client).Error; err != nil {
		t.Fatalf("provisioned client not found: %v", err)
	}
	if client.OwnerId != reseller.Id {
		t.Fatalf("client.OwnerId = %d, want %d", client.OwnerId, reseller.Id)
	}
	wantBytes := int64(107374182) // 0.1 GiB, truncated to whole bytes
	if client.TotalGB != wantBytes {
		t.Fatalf("client.TotalGB = %d, want %d", client.TotalGB, wantBytes)
	}
	wantExpiry := -(int64(plan.DurationDays) * msPerDay)
	if client.ExpiryTime != wantExpiry {
		t.Fatalf("client.ExpiryTime = %d, want %d (negative = start-after-first-use duration)", client.ExpiryTime, wantExpiry)
	}
	// Upgrade the existing service, preserving its link and client identity.
	originalSubID := client.SubID
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", email).Update("up", 50).Error; err != nil {
		t.Fatal(err)
	}
	sub, err := svc.GetSubscriptionByEmail(reseller.Id, email)
	if err != nil {
		t.Fatal(err)
	}
	larger := model.BotPlan{OwnerId: reseller.Id, Name: "larger", TrafficGB: 0.2, DurationDays: 60, PriceToman: 200000, InboundIds: []int{ib.Id}, Enabled: true}
	if err := db.Create(&larger).Error; err != nil {
		t.Fatal(err)
	}
	renewal, err := svc.CreateRenewalPlanOrder(reseller.Id, sub.Id, larger.Id, order.BuyerTgId, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOrderPaymentMethod(renewal.Id, method.Id); err != nil {
		t.Fatal(err)
	}
	if err := svc.SubmitProof(renewal.Id, "renewal receipt", "", "renewal-reference"); err != nil {
		t.Fatal(err)
	}
	if _, renewedEmail, err := svc.ApproveOrder(renewal.Id, reseller.Id); err != nil || renewedEmail != email {
		t.Fatalf("upgrade email=%q err=%v", renewedEmail, err)
	}
	if err := db.Where("email = ?", email).First(client).Error; err != nil {
		t.Fatal(err)
	}
	if client.SubID != originalSubID || client.TotalGB != 322122546 || client.ExpiryTime != -90*msPerDay {
		t.Fatalf("upgrade changed identity or allowance: %+v", client)
	}
	if err := db.First(sub, sub.Id).Error; err != nil {
		t.Fatal(err)
	}
	var usage xray.ClientTraffic
	if err := db.Where("email = ?", email).First(&usage).Error; err != nil {
		t.Fatal(err)
	}
	if usage.Up != 50 {
		t.Fatalf("upgrade reset usage: %+v", usage)
	}
	if sub.PlanId != larger.Id {
		t.Fatalf("renewal did not adopt selected plan: %+v", sub)
	}
}

func TestWalletTopupRequiresExternalPayment(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()
	svc := &BotService{}
	const ownerID, buyerID = 42, 4242
	customer, err := svc.GetOrCreateCustomer(ownerID, buyerID, "buyer")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CreditWallet(ownerID, customer.Id, model.BotWalletTxTopup, 100, 0, "test balance"); err != nil {
		t.Fatal(err)
	}
	order, err := svc.CreateTopupOrder(ownerID, buyerID, "buyer", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.PayOrderFromWallet(order.Id); err == nil {
		t.Fatal("wallet was accepted for its own top-up")
	}
	reloaded, err := svc.GetOrder(ownerID, order.Id)
	if err != nil || reloaded.Status != model.BotOrderPendingPayment {
		t.Fatalf("top-up should still await payment: order=%v, error=%v", reloaded, err)
	}
	if err := db.First(customer, customer.Id).Error; err != nil || customer.WalletBalanceToman != 100 {
		t.Fatalf("rejected payment changed the wallet balance: %d, error=%v", customer.WalletBalanceToman, err)
	}
	var entries int64
	if err := db.Model(&model.BotWalletTransaction{}).Where("related_order_id = ?", order.Id).Count(&entries).Error; err != nil || entries != 0 {
		t.Fatalf("rejected payment changed the wallet ledger: entries=%d, error=%v", entries, err)
	}

	method := &model.BotPaymentMethod{OwnerId: ownerID, Type: "card", Label: "Test card", Value: "fixture only", Enabled: true}
	if err := svc.SavePaymentMethod(method); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOrderPaymentMethod(order.Id, method.Id); err != nil {
		t.Fatal(err)
	}
	if err := svc.SubmitProof(order.Id, "top-up receipt", "", "top-up-reference"); err != nil {
		t.Fatal(err)
	}
	approved, _, err := svc.ApproveOrder(order.Id, ownerID)
	if err != nil || approved.Status != model.BotOrderApproved {
		t.Fatalf("externally funded top-up was not approved: order=%v, error=%v", approved, err)
	}
	if err := db.First(customer, customer.Id).Error; err != nil || customer.WalletBalanceToman != 150 {
		t.Fatalf("approved top-up did not credit the wallet: %d, error=%v", customer.WalletBalanceToman, err)
	}
}

func TestSavePlanRejectsInvalidTraffic(t *testing.T) {
	for _, traffic := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1), float64(math.MaxInt64) / bytesPerGB, 1e-12} {
		plan := &model.BotPlan{Name: "test", TrafficGB: traffic, DurationDays: 1, InboundIds: []int{1}}
		if err := (&BotService{}).SavePlan(plan); err == nil {
			t.Fatalf("accepted invalid quota %g", traffic)
		}
	}
}
