package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestLegacyBotSubscriptionReminderMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x-ui.db")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE bot_subscriptions (id INTEGER PRIMARY KEY,owner_id INTEGER,customer_id INTEGER,client_email TEXT,plan_id INTEGER); INSERT INTO bot_subscriptions VALUES (1,7,8,'existing-client',9); CREATE TABLE bot_orders (id INTEGER PRIMARY KEY,owner_id INTEGER,plan_id INTEGER,public_token TEXT,status TEXT); INSERT INTO bot_orders VALUES (1,7,9,'legacy','pending_review')`)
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
	var order model.BotOrder
	if err := GetDB().First(&order, 1).Error; err != nil {
		t.Fatal(err)
	}
	if order.OwnerId != 7 || order.PlanId != 9 || order.PlanSnapshot != nil || order.Status != model.BotOrderPendingReview {
		t.Fatal("legacy order changed")
	}
	var sub model.BotSubscription
	if err := GetDB().First(&sub, 1).Error; err != nil {
		t.Fatal(err)
	}
	if sub.IssuedClientId != 0 || sub.TrialExpiry != 0 || sub.OwnerId != 7 || sub.CustomerId != 8 || sub.ClientEmail != "existing-client" || sub.PlanId != 9 || sub.ReminderFlags != 0 || sub.ReminderExpiry != 0 || sub.ReminderTotal != 0 {
		t.Fatalf("legacy subscription changed: %+v", sub)
	}
}
