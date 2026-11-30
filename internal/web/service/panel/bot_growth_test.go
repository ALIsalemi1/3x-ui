package panel

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestBotRemindersDeduplicateRetryAndRespectOptOut(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()
	svc := &BotService{}
	now := time.Now()
	owner := model.User{Username: "reminder-owner"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	cfg := model.BotConfig{OwnerId: owner.Id, Enabled: true}
	if err := db.Create(&cfg).Error; err != nil {
		t.Fatal(err)
	}
	customer := model.BotCustomer{OwnerId: owner.Id, BuyerTgId: 321, NotificationsEnabled: true}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	sub := model.BotSubscription{OwnerId: owner.Id, CustomerId: customer.Id, ClientEmail: "reminder-client"}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	traffic := xray.ClientTraffic{Email: sub.ClientEmail, Enable: true, Total: 1000, Up: 850, ExpiryTime: now.Add(12 * time.Hour).UnixMilli()}
	if err := db.Create(&traffic).Error; err != nil {
		t.Fatal(err)
	}
	due, err := svc.SubscriptionReminders(now)
	if err != nil || len(due) != 1 {
		t.Fatalf("due=%+v err=%v", due, err)
	}
	if due[0].Flags != ReminderExpiry|ReminderQuota || due[0].BuyerId != 321 {
		t.Fatalf("wrong reminder %+v", due[0])
	}
	claimed, err := svc.ClaimReminder(due[0])
	if err != nil || !claimed {
		t.Fatalf("claim %v %v", claimed, err)
	}
	if again, err := svc.ClaimReminder(due[0]); err != nil || again {
		t.Fatalf("duplicate claim %v %v", again, err)
	}
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 0 {
		t.Fatalf("duplicate reminder %+v %v", next, err)
	}
	if err := svc.ReleaseReminder(due[0]); err != nil {
		t.Fatal(err)
	}
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 1 {
		t.Fatalf("retry missing %+v %v", next, err)
	}
	if err := db.Model(&customer).Update("notifications_enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 0 {
		t.Fatalf("opt-out ignored %+v %v", next, err)
	}
	db.Model(&customer).Update("notifications_enabled", true)
	if err := db.Model(&cfg).Update("presentation", `{"disableReminders":true}`).Error; err != nil {
		t.Fatal(err)
	}
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 0 {
		t.Fatalf("owner opt-out ignored %+v %v", next, err)
	}
	db.Model(&cfg).Update("presentation", `{}`)
	db.Model(&traffic).Updates(map[string]any{"total": 2000, "expiry_time": now.Add(48 * time.Hour).UnixMilli()})
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 0 {
		t.Fatalf("healthy renewal warned %+v %v", next, err)
	}
	db.Model(&traffic).Update("up", 1700)
	if next, err := svc.SubscriptionReminders(now); err != nil || len(next) != 1 || next[0].Flags != ReminderQuota {
		t.Fatalf("new quota cycle not warned %+v %v", next, err)
	}
}

func TestBotReminderBoundaries(t *testing.T) {
	now := int64(1000000000)
	for _, tc := range []struct {
		total, used, expiry int64
		want                int
	}{
		{0, 999, 0, 0},
		{1000, 799, 0, 0},
		{1000, 800, 0, ReminderQuota},
		{1000, 1100, -1, ReminderQuota},
		{0, 0, now, 0},
		{0, 0, now + 24*60*60*1000, ReminderExpiry},
		{0, 0, now + 24*60*60*1000 + 1, 0},
	} {
		if got := reminderFlags(tc.total, tc.used, tc.expiry, now); got != tc.want {
			t.Fatalf("%+v got %d", tc, got)
		}
	}
}

func TestBotSalesReportPeriodsAndOwnerIsolation(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()
	svc := &BotService{}
	if err := db.Create(&model.Setting{Key: "timeLocation", Value: "Asia/Tehran"}).Error; err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Tehran")
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, loc)
	owner := model.User{Username: "report-owner"}
	db.Create(&owner)
	records := []struct {
		owner        int
		kind, status string
		amount       int64
		when         time.Time
	}{
		{owner.Id, model.BotOrderKindPurchase, model.BotOrderApproved, 100, now},
		{owner.Id, model.BotOrderKindRenewal, model.BotOrderApproved, 50, now.Add(-24 * time.Hour)},
		{owner.Id, model.BotOrderKindPurchase, model.BotOrderApproved, 70, time.Date(2026, 11, 18, 0, 10, 0, 0, loc)},
		{owner.Id, model.BotOrderKindPurchase, model.BotOrderApproved, 90, now.AddDate(0, -1, 0)},
		{owner.Id, model.BotOrderKindTopup, model.BotOrderApproved, 999, now},
		{owner.Id, model.BotOrderKindPurchase, model.BotOrderApproved, 0, now},
		{owner.Id, model.BotOrderKindPurchase, model.BotOrderPendingReview, 999, now},
		{owner.Id + 100, model.BotOrderKindPurchase, model.BotOrderApproved, 999, now},
	}
	for i, rec := range records {
		order := model.BotOrder{OwnerId: rec.owner, Kind: rec.kind, Status: rec.status, FinalAmountToman: rec.amount, ReviewedAt: rec.when.UnixMilli(), PublicToken: string(rune('a' + i))}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, email := range []string{"active-one", "active-two"} {
		db.Create(&model.BotSubscription{OwnerId: owner.Id, CustomerId: 7, ClientEmail: email})
		db.Create(&xray.ClientTraffic{Email: email, Enable: true, Total: 100, Up: int64(i), ExpiryTime: now.Add(time.Hour).UnixMilli()})
	}
	report, err := svc.SalesReport(owner.Id, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Today.RevenueToman != 170 || report.Today.Purchases != 2 || report.Today.Renewals != 0 || report.Month.RevenueToman != 220 || report.Month.Renewals != 1 || report.ActiveCustomers != 1 || report.Timezone != "Asia/Tehran" {
		t.Fatalf("incorrect sales report %+v", report)
	}
}

func TestBotRenewalPlansRejectOtherBuyersAndIncompatiblePlans(t *testing.T) {
	setupBotTestDB(t)
	db := database.GetDB()
	svc := &BotService{}
	owner := model.User{Username: "renew-owner"}
	db.Create(&owner)
	customer := model.BotCustomer{OwnerId: owner.Id, BuyerTgId: 123}
	db.Create(&customer)
	current := model.BotPlan{OwnerId: owner.Id, Name: "base", Enabled: true, TrafficGB: 10, DurationDays: 30, InboundIds: []int{1, 2}}
	db.Create(&current)
	bigger := model.BotPlan{OwnerId: owner.Id, Name: "bigger", Enabled: true, TrafficGB: 30, DurationDays: 30, InboundIds: []int{2, 1}}
	db.Create(&bigger)
	wrong := model.BotPlan{OwnerId: owner.Id, Name: "other route", Enabled: true, TrafficGB: 50, DurationDays: 30, InboundIds: []int{3}}
	db.Create(&wrong)
	sub := model.BotSubscription{OwnerId: owner.Id, CustomerId: customer.Id, ClientEmail: "renew-client", PlanId: current.Id}
	db.Create(&sub)
	plans, err := svc.RenewalPlans(owner.Id, sub.Id, 123)
	if err != nil || len(plans) != 2 {
		t.Fatalf("plans=%+v err=%v", plans, err)
	}
	if _, err := svc.CreateRenewalPlanOrder(owner.Id, sub.Id, bigger.Id, 999, "attacker"); err == nil {
		t.Fatal("another buyer renewed subscription")
	}
	if _, err := svc.CreateRenewalPlanOrder(owner.Id+1, sub.Id, bigger.Id, 123, ""); err == nil {
		t.Fatal("cross-owner renewal allowed")
	}
	if _, err := svc.CreateRenewalPlanOrder(owner.Id, sub.Id, wrong.Id, 123, ""); err == nil {
		t.Fatal("changed-route plan allowed")
	}
	order, err := svc.CreateRenewalPlanOrder(owner.Id, sub.Id, bigger.Id, 123, "")
	if err != nil || order.PlanId != bigger.Id || order.SubscriptionId != sub.Id || order.Kind != model.BotOrderKindRenewal {
		t.Fatalf("upgrade order=%+v err=%v", order, err)
	}
	db.Model(&bigger).Update("enabled", false)
	if _, err := svc.CreateRenewalPlanOrder(owner.Id, sub.Id, bigger.Id, 123, ""); err == nil {
		t.Fatal("disabled plan selectable")
	}
}

func TestBotRenewalAllowanceKeepsUnusedTrafficAndRestartsExpiredTime(t *testing.T) {
	now := int64(1800000000000)
	plan := model.BotPlan{TrafficGB: 1, DurationDays: 30}
	for _, tc := range []struct{ total, expiry, wantTotal, wantExpiry int64 }{
		{1000, now - 100*msPerDay, 1000 + bytesPerGB, now + 30*msPerDay},
		{1000, now + 5*msPerDay, 1000 + bytesPerGB, now + 35*msPerDay},
		{1000, -msPerDay, 1000 + bytesPerGB, -31 * msPerDay},
		{0, 0, 0, 0},
	} {
		total, expiry, err := renewalAllowance(tc.total, tc.expiry, plan, now)
		if err != nil || total != tc.wantTotal || expiry != tc.wantExpiry {
			t.Fatalf("%+v got %d/%d err=%v", tc, total, expiry, err)
		}
	}
	plan.TrafficGB = 0
	total, _, err := renewalAllowance(1000, now, plan, now)
	if err != nil || total != 0 {
		t.Fatalf("unlimited upgrade failed %d %v", total, err)
	}
}
