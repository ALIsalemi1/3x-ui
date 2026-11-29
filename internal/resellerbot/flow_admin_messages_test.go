package resellerbot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/mymmrac/telego"
)

func TestAdminMessageRecipients(t *testing.T) {
	customers := []model.BotCustomer{
		{BuyerTgId: 10, NotificationsEnabled: true},
		{BuyerTgId: 20, BuyerUsername: "Alice", NotificationsEnabled: true},
		{BuyerTgId: 20, NotificationsEnabled: true},
		{BuyerTgId: 30, BuyerUsername: "Bob"},
		{BuyerTgId: -40, NotificationsEnabled: true},
	}
	ids, skipped := adminMessageRecipients(customers, "all", 10)
	if len(ids) != 1 || ids[0] != 20 || skipped != 1 {
		t.Fatalf("unexpected broadcast recipients: %v / %d", ids, skipped)
	}
	for _, target := range []string{"30", "@bob"} {
		ids, _ = adminMessageRecipients(customers, target, 10)
		if len(ids) != 1 || ids[0] != 30 {
			t.Fatalf("direct support lookup failed: %q / %v", target, ids)
		}
	}
}

func TestAdminMessagesPreviewConfirmationAndIsolation(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "messages.db"))
	db := database.GetDB()
	owner := model.User{Username: "message-owner", Role: "admin"}
	other := model.User{Username: "other-message-owner", Role: "admin"}
	for _, user := range []*model.User{&owner, &other} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	const adminID int64 = 1001
	if err := db.Create(&model.BotConfig{OwnerId: owner.Id, OwnerChatId: adminID}).Error; err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct {
		owner int
		id    int64
	}{{owner.Id, 2001}, {owner.Id, 2002}, {owner.Id, 2003}, {other.Id, 3001}} {
		if _, err := botSvc.GetOrCreateCustomer(pair.owner, pair.id, fmt.Sprintf("buyer%d", pair.id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.BotCustomer{}).Where("buyer_tg_id = ?", 2003).Update("notifications_enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	type request struct {
		ChatID    int64  `json:"chat_id"`
		MessageID int    `json:"message_id"`
		Text      string `json:"text"`
	}
	var mu sync.Mutex
	var copies []request
	var reports []string
	floodAttempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/copyMessage") {
			copies = append(copies, req)
			if req.ChatID == 2004 && floodAttempts == 0 {
				floodAttempts++
				_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"description":"wait","parameters":{"retry_after":1}}`))
				return
			}
			if req.ChatID == 2002 {
				_, _ = w.Write([]byte(`{"ok":false,"error_code":403,"description":"blocked"}`))
				return
			}
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":99}}`))
			return
		}
		reports = append(reports, req.Text)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":99,"date":1,"chat":{"id":1001,"type":"private"}}}`))
	}))
	defer server.Close()
	bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	inst := &botInstance{ownerId: owner.Id, bot: bot, states: newChatStateStore(), ctx: context.Background()}
	message := func(chat int64, text string, id int) telego.Message {
		return telego.Message{MessageID: id, Chat: telego.Chat{ID: chat, Type: "private"}, From: &telego.User{ID: chat}, Text: text}
	}
	if inst.handleAdminMessaging(message(3001, "📢 پیام همگانی", 1)) {
		t.Fatal("non-owner started composition")
	}
	inst.handleAdminMessaging(message(adminID, "📢 پیام همگانی", 2))
	inst.handleAdminMessaging(message(adminID, "Sample announcement", 3))
	if len(copies) != 1 || copies[0].ChatID != adminID || inst.mailDraft == nil {
		t.Fatal("preview must be copied only to the admin")
	}
	token := inst.mailDraft.token
	_ = inst.handleCallback(nil, telego.CallbackQuery{ID: "forged", From: telego.User{ID: 2001}, Message: &telego.Message{Chat: telego.Chat{ID: adminID, Type: "private"}}, Data: "mail:send:" + token})
	inst.handleAdminMessageCallback(3001, "mail:send:"+token)
	inst.handleAdminMessageCallback(adminID, "mail:send:wrong-token")
	if len(copies) != 1 {
		t.Fatal("forged callback delivered a message")
	}
	inst.handleAdminMessageCallback(adminID, "mail:send:"+token)
	inst.wg.Wait()
	if len(copies) != 3 {
		t.Fatalf("unexpected copies: %+v", copies)
	}
	for _, req := range copies[1:] {
		if req.ChatID != 2001 && req.ChatID != 2002 {
			t.Fatalf("cross-shop or opted-out delivery: %+v", req)
		}
	}
	if !strings.Contains(strings.Join(reports, "\n"), "✅ موفق: 1\n❌ ناموفق: 1\n⏳ ارسال\u200cنشده: 0\n🔕 اعلان خاموش: 1") {
		t.Fatalf("missing delivery report: %v", reports)
	}
	inst.handleAdminMessageCallback(adminID, "mail:send:"+token)
	if len(copies) != 3 {
		t.Fatal("double confirmation resent messages")
	}
	// Direct messages cannot select a customer in another owner's shop.
	inst.handleAdminMessaging(message(adminID, "✉️ پیام به کاربر", 4))
	inst.handleAdminMessaging(message(adminID, "3001", 5))
	state, _ := inst.states.get(adminID)
	if state != "admin:recipient" {
		t.Fatal("cross-owner direct recipient accepted")
	}
	inst.handleAdminMessaging(message(adminID, "@buyer2003", 6))
	inst.handleAdminMessaging(message(adminID, "Direct support", 7))
	token = inst.mailDraft.token
	inst.handleAdminMessageCallback(adminID, "mail:send:"+token)
	inst.wg.Wait()
	if len(copies) != 5 || copies[4].ChatID != 2003 {
		t.Fatalf("direct send failed: %+v", copies)
	}
	// Expired and canceled drafts never deliver to customers.
	inst.handleAdminMessaging(message(adminID, "📢 پیام همگانی", 8))
	inst.handleAdminMessaging(message(adminID, "Expired", 9))
	token = inst.mailDraft.token
	inst.mailDraft.expires = time.Now().Add(-time.Minute)
	inst.handleAdminMessageCallback(adminID, "mail:send:"+token)
	if len(copies) != 6 {
		t.Fatal("expired draft delivered")
	}
	inst.handleAdminMessageCallback(adminID, "mail:cancel:"+token)
	inst.handleAdminMessageCallback(adminID, "mail:send:"+token)
	if len(copies) != 6 || inst.mailDraft != nil {
		t.Fatal("canceled draft delivered")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := inst.copyAdminMessage(ctx, &adminMessageDraft{chatID: adminID, messageID: 3}, 2004); err != nil {
		t.Fatalf("rate-limit retry failed: %v", err)
	}
	if len(copies) != 8 || floodAttempts != 1 {
		t.Fatal("rate-limit response was not retried exactly once")
	}
}

func TestAdminMessageStopInterruptsRateWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if waitAdminMessage(ctx, time.Hour) {
		t.Fatal("stop did not interrupt wait")
	}
}
