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

func TestSubscriptionReminderHasRenewalActionAndEscapesClient(test *testing.T) {
	for _, lang := range []string{langFA, langEN} {
		test.Run(lang, func(test *testing.T) {
			type sentMessage struct {
				Text        string          `json:"text"`
				ReplyMarkup json.RawMessage `json:"reply_markup"`
				ChatId      int64           `json:"chat_id"`
			}
			sentMessages := make(chan sentMessage, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var sent sentMessage
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
					test.Error(err)
				}
				sentMessages <- sent
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":123,"type":"private"}}}`))
			}))
			defer server.Close()
			bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
			if err != nil {
				test.Fatal(err)
			}
			inst := botInstance{bot: bot}
			err = inst.sendReminder(panel.BotReminder{Subscription: model.BotSubscription{Id: 9, ClientEmail: "<client>"}, BuyerId: 123, Language: lang, Flags: panel.ReminderExpiry | panel.ReminderQuota, Remaining: 1024})
			if err != nil {
				test.Fatal(err)
			}
			sent := <-sentMessages
			if sent.ChatId != 123 || !strings.Contains(sent.Text, "&lt;client&gt;") || strings.Contains(sent.Text, "<client>") || !strings.Contains(string(sent.ReplyMarkup), "sub:renew:9") || !strings.Contains(sent.Text, t(lang, "expiryReminder")) {
				test.Fatalf("bad reminder: %+v", sent)
			}
		})
	}
}
