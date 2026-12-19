package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// seedMultiplierClient creates a client owned by ownerId (0 = unowned/admin),
// attached to inboundId, with a pre-existing zeroed traffic row — the shape
// addClientTraffic and billResellerTraffic expect to find.
func seedMultiplierClient(t *testing.T, db *gorm.DB, inboundId int, email string, ownerId int) int {
	t.Helper()
	rec := &model.ClientRecord{Email: email, Enable: true, OwnerId: ownerId}
	if err := db.Create(rec).Error; err != nil {
		t.Fatalf("seed client record %q: %v", email, err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: inboundId}).Error; err != nil {
		t.Fatalf("seed client-inbound link %q: %v", email, err)
	}
	if err := db.Create(&xray.ClientTraffic{InboundId: inboundId, Email: email, Enable: true}).Error; err != nil {
		t.Fatalf("seed traffic row %q: %v", email, err)
	}
	return rec.Id
}

func assertDailyTraffic(t *testing.T, email string, up, down int64) {
	t.Helper()
	series := SubscriptionDailyUsage([]string{email}, time.Now())
	if len(series) != 30 || series[29].Up != up || series[29].Down != down {
		t.Fatalf("daily usage for %s: %+v, want %d/%d today", email, series, up, down)
	}
}

func TestAddTraffic_MultiplierOnlyBillsReseller(t *testing.T) {
	db := initTrafficTestDB(t)
	svc := &InboundService{}

	inbound := &model.Inbound{UserId: 1, Tag: "mult-in", Enable: true, Port: 44001, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := db.Create(&model.InboundMultiplier{InboundId: inbound.Id, Rate: 3}).Error; err != nil {
		t.Fatalf("seed inbound multiplier: %v", err)
	}

	reseller := &model.User{Username: "reseller-mult", Password: "x", Role: "reseller", Multiplier: 2}
	if err := db.Create(reseller).Error; err != nil {
		t.Fatalf("seed reseller: %v", err)
	}

	clientID := seedMultiplierClient(t, db, inbound.Id, "resold@x", reseller.Id)
	seedMultiplierClient(t, db, inbound.Id, "admin-owned@x", 0)

	// A second attachment must neither double bill nor replace the higher rate.
	second := &model.Inbound{UserId: 1, Tag: "mult-second", Enable: true, Port: 44002, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(second).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.InboundMultiplier{InboundId: second.Id, Rate: 1.5}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: clientID, InboundId: second.Id}).Error; err != nil {
		t.Fatal(err)
	}

	if _, _, err := svc.AddTraffic(nil, []*xray.ClientTraffic{
		{Email: "resold@x", Up: 75, Down: 45},
		{Email: "resold@x", Up: 25, Down: 5},
		{Email: "admin-owned@x", Up: 100, Down: 50},
	}); err != nil {
		t.Fatalf("AddTraffic: %v", err)
	}

	resold := readTraffic(t, db, "resold@x")
	assertUpDown(t, resold, 100, 50, "reseller-owned client's own traffic")
	assertDailyTraffic(t, resold.Email, 100, 50)

	adminOwned := readTraffic(t, db, "admin-owned@x")
	assertUpDown(t, adminOwned, 100, 50, "unowned client's own traffic")
	assertDailyTraffic(t, adminOwned.Email, 100, 50)

	// Only the reseller pays the inbound rate (3) times their own rate (2).
	var reloadedReseller model.User
	if err := db.First(&reloadedReseller, reseller.Id).Error; err != nil {
		t.Fatalf("reload reseller: %v", err)
	}
	if reloadedReseller.UsageUp != 600 || reloadedReseller.UsageDown != 300 {
		t.Fatalf("reseller aggregate = up=%d down=%d, want 600/300",
			reloadedReseller.UsageUp, reloadedReseller.UsageDown)
	}
}

func TestGlobalTrafficDoesNotBillRepeatedMasterSnapshots(t *testing.T) {
	db := initTrafficTestDB(t)
	owner := &model.User{Username: "global-owner", Role: "reseller", UsageLimit: 3 * 1024 * 1024 * 1024 * 1024}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	seedMultiplierClient(t, db, 1, "master-client", owner.Id)
	svc := &InboundService{}
	for range 3 {
		if err := svc.AcceptGlobalTraffic("master", []*xray.ClientTraffic{{Email: "master-client", Up: 100, Down: 200}}); err != nil {
			t.Fatal(err)
		}
	}
	var got model.User
	if err := db.First(&got, owner.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.UsageUp != 0 || got.UsageDown != 0 {
		t.Fatalf("master display snapshot billed again: up=%d down=%d, want 0/0 (local traffic already accounted)", got.UsageUp, got.UsageDown)
	}
}

func TestAddTrafficMultiplierCannotOverflowQuotaCounters(t *testing.T) {
	db := initTrafficTestDB(t)
	inbound := &model.Inbound{UserId: 1, Tag: "overflow-mult", Enable: true, Port: 44032, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(inbound).Error; err != nil {
		t.Fatal(err)
	}
	owner := &model.User{Username: "overflow-owner", Role: "reseller", Multiplier: 4}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	seedMultiplierClient(t, db, inbound.Id, "overflow-client", owner.Id)
	if _, _, err := (&InboundService{}).AddTraffic(nil, []*xray.ClientTraffic{{Email: "overflow-client", Up: 4_000_000_000_000_000_000}}); err != nil {
		t.Fatal(err)
	}
	got := readTraffic(t, db, "overflow-client")
	if got.Up != 4_000_000_000_000_000_000 {
		t.Fatalf("client raw up=%d, want 4000000000000000000", got.Up)
	}
	var user model.User
	if err := db.First(&user, owner.Id).Error; err != nil {
		t.Fatal(err)
	}
	if user.UsageUp != 9_000_000_000_000_000_000 {
		t.Fatalf("owner up=%d, want saturated 9000000000000000000", user.UsageUp)
	}
}

func TestNodeMultiplierBillsOnlyResellerForNewTraffic(t *testing.T) {
	db := initTrafficTestDB(t)
	nodeID, _ := setupNodeRuntime(t)
	owner := &model.User{Username: "node-owner", Role: "reseller", Multiplier: 2}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	client := model.Client{Email: "node-mult-client", Enable: true, OwnerId: owner.Id}
	ib := nodeInbound(t, nodeID, 44033, []model.Client{client})
	if err := db.Create(&model.InboundMultiplier{InboundId: ib.Id, Rate: 3}).Error; err != nil {
		t.Fatal(err)
	}
	seedClientTraffic(t, ib.Id, client.Email, true)
	svc := &InboundService{}
	syncNode(t, svc, nodeID, ib.Tag, xray.ClientTraffic{Email: client.Email, Enable: true})
	for range 2 {
		syncNode(t, svc, nodeID, ib.Tag, xray.ClientTraffic{Email: client.Email, Enable: true, Up: 100, Down: 50})
	}
	got := readTraffic(t, db, client.Email)
	assertUpDown(t, got, 100, 50, "node raw traffic after repeated snapshot")
	assertDailyTraffic(t, client.Email, 100, 50)
	var user model.User
	if err := db.First(&user, owner.Id).Error; err != nil {
		t.Fatal(err)
	}
	if user.UsageUp != 600 || user.UsageDown != 300 {
		t.Fatalf("node owner up/down=%d/%d, want 600/300", user.UsageUp, user.UsageDown)
	}
}

func TestAddTrafficDoesNotCompoundReusedDelta(t *testing.T) {
	db := initTrafficTestDB(t)
	ib := &model.Inbound{UserId: 1, Tag: "reused-mult", Port: 44034, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(ib).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.InboundMultiplier{InboundId: ib.Id, Rate: 2}).Error; err != nil {
		t.Fatal(err)
	}
	seedMultiplierClient(t, db, ib.Id, "reused-client", 0)
	delta := []*xray.ClientTraffic{{Email: "reused-client", Up: 100}}
	for range 2 {
		if _, _, err := (&InboundService{}).AddTraffic(nil, delta); err != nil {
			t.Fatal(err)
		}
	}
	got := readTraffic(t, db, "reused-client")
	if got.Up != 200 || delta[0].Up != 100 {
		t.Fatalf("two 100-byte ticks recorded %d, input %d, want 200/100", got.Up, delta[0].Up)
	}
}

func TestMultiplierPreservesPastUsageAndRawClientQuota(t *testing.T) {
	db := initTrafficTestDB(t)
	owner := &model.User{Username: "quota-owner", Role: "reseller", Multiplier: 1.3, UsageDown: 700}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	ib := &model.Inbound{UserId: 1, Tag: "quota-mult", Enable: true, Port: 44035, Protocol: model.VLESS, Settings: `{"clients":[]}`}
	if err := db.Create(ib).Error; err != nil {
		t.Fatal(err)
	}
	seedMultiplierClient(t, db, ib.Id, "quota-client", owner.Id)
	if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", "quota-client").
		Updates(map[string]any{"down": 500, "total": 1600}).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := (&InboundService{}).AddTraffic(nil, []*xray.ClientTraffic{{Email: "quota-client", Down: 1000}}); err != nil {
		t.Fatal(err)
	}
	got := readTraffic(t, db, "quota-client")
	if !got.Enable || got.Down != 1500 {
		t.Fatalf("client enabled=%v down=%d, want true/1500", got.Enable, got.Down)
	}
	assertDailyTraffic(t, got.Email, 0, 1000)
	var user model.User
	if err := db.First(&user, owner.Id).Error; err != nil {
		t.Fatal(err)
	}
	if user.UsageDown != 2000 {
		t.Fatalf("owner down=%d, want 700 + 1300", user.UsageDown)
	}
}

func TestTuicMultiplierBillsResolvedOwnerOnce(t *testing.T) {
	db := initTrafficTestDB(t)
	owner := &model.User{Username: "tuic-owner", Role: "reseller", Multiplier: 2}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	seedMultiplierClient(t, db, 1, "tuic-client", owner.Id)
	client := readTraffic(t, db, "tuic-client")
	svc := &InboundService{}
	for range 2 {
		if err := svc.AddTuicTrafficBatch("batch-a", []*xray.ClientTraffic{{TuicTrafficID: client.Id, Email: "previous-name", Up: 40, Down: 60}}); err != nil {
			t.Fatal(err)
		}
	}
	assertUpDown(t, readTraffic(t, db, client.Email), 40, 60, "TUIC raw usage")
	assertDailyTraffic(t, client.Email, 40, 60)
	var user model.User
	if err := db.First(&user, owner.Id).Error; err != nil {
		t.Fatal(err)
	}
	if user.UsageUp != 80 || user.UsageDown != 120 {
		t.Fatalf("TUIC owner usage=%d/%d, want 80/120", user.UsageUp, user.UsageDown)
	}
}
