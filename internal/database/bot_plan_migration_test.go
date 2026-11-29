package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestLegacyBotPlanSupportsFractionalTraffic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x-ui.db")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE bot_plans (id INTEGER PRIMARY KEY, owner_id INTEGER, name TEXT, traffic_gb INTEGER); INSERT INTO bot_plans VALUES (1,77,'existing',30)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := InitDB(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = CloseDB() })
	var plan model.BotPlan
	if err := GetDB().First(&plan, 1).Error; err != nil {
		t.Fatal(err)
	}
	if plan.TrafficGB != 30 || plan.OwnerId != 77 || plan.Name != "existing" {
		t.Fatalf("legacy plan changed: %+v", plan)
	}
	if err := GetDB().Model(&plan).Update("traffic_gb", 0.1).Error; err != nil {
		t.Fatal(err)
	}
	if err := GetDB().First(&plan, 1).Error; err != nil {
		t.Fatal(err)
	}
	if plan.TrafficGB != 0.1 {
		t.Fatalf("fractional quota lost: %g", plan.TrafficGB)
	}
}
