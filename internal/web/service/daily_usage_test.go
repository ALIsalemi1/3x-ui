package service

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
	"gorm.io/gorm"
)

func TestDailyUsageSubscriptionScope(t *testing.T) {
	db := initTrafficTestDB(t)
	svc := &InboundService{}
	createNodeInbound(t, db, 1, "node-one", 30001)
	for _, n := range []int64{100, 145, 145} {
		syncNode(t, svc, 1, "node-one", xray.ClientTraffic{Email: "alice", Enable: true, Up: n, Down: n * 2}, xray.ClientTraffic{Email: "bob", Enable: true, Up: n * 3})
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return svc.addClientTraffic(tx, []*xray.ClientTraffic{{Email: "alice", Up: 5, Down: 4}})
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	series := SubscriptionDailyUsage([]string{"alice", "alice"}, now)
	if len(series) != 30 || series[29].Up != 50 || series[29].Down != 94 {
		t.Fatalf("unexpected client history: %+v", series)
	}
	combined := SubscriptionDailyUsage([]string{"alice", "bob"}, now)
	if combined[29].Up != 185 {
		t.Fatal(combined[29])
	}
	if SubscriptionDailyUsage(nil, now) != nil {
		t.Fatal("empty scope")
	}
}

func TestDailyUsageWindow(t *testing.T) {
	db := initTrafficTestDB(t)
	row := xray.ClientTraffic{Email: "calendar"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 2, 0, 0, time.Local)
	var d dailyDeltas
	d.add(row.Id, 1, 2)
	d.add(row.Id, 2, 3)
	d.record(db, now.Add(-3*time.Minute))
	d.record(db, now.AddDate(0, 0, -30))
	d.record(db, now)
	series := SubscriptionDailyUsage([]string{row.Email}, now)
	if len(series) != 30 || series[0].Up != 0 || series[28].Day != "2025-12-31" || series[28].Down != 5 || series[29].Up != 3 {
		t.Fatal(series)
	}
}
