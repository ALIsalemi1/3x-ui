package resellerbot

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/panel"
	"github.com/mymmrac/telego"
)

func TestSubscriptionReminderHasRenewalActionAndEscapesClient(t *testing.T) {
	for _, lang := range []string{langFA, langEN} {
		t.Run(lang, func(t *testing.T) {
			var sent struct {
				Text        string          `json:"text"`
				ReplyMarkup json.RawMessage `json:"reply_markup"`
				ChatId      int64           `json:"chat_id"`
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":123,"type":"private"}}}`))
			}))
			defer server.Close()
			bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
			if err != nil {
				t.Fatal(err)
			}
			inst := botInstance{bot: bot}
			err = inst.sendReminder(panel.BotReminder{Subscription: model.BotSubscription{Id: 9, ClientEmail: "<client>"}, BuyerId: 123, Language: lang, Flags: panel.ReminderExpiry | panel.ReminderQuota, Remaining: 1024})
			if err != nil {
				t.Fatal(err)
			}
			if sent.ChatId != 123 || !strings.Contains(sent.Text, "&lt;client&gt;") || strings.Contains(sent.Text, "<client>") || !strings.Contains(string(sent.ReplyMarkup), "sub:renew:9") || !strings.Contains(sent.Text, t(lang, "expiryReminder")) {
				t.Fatalf("bad reminder: %+v", sent)
			}
		})
	}
}
