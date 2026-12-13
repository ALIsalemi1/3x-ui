package resellerbot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"github.com/mymmrac/telego"
)

func TestShopProofNavigationAndValidReceipts(test *testing.T) {
	cases := []struct {
		name, lang, text, caption, callback string
		photo, navigate, submit             bool
	}{
		{name: "Persian menu", lang: langFA, text: t(langFA, "menuInvoices"), navigate: true},
		{name: "English menu", lang: langEN, text: t(langEN, "menuInvoices"), navigate: true},
		{name: "custom menu", lang: langFA, text: "Custom invoices", navigate: true},
		{name: "stale translated menu", lang: langFA, text: t(langEN, "menuInvoices"), navigate: true},
		{name: "cancel", lang: langFA, text: "/cancel", navigate: true},
		{name: "view invoice button leaves receipt entry", lang: langFA, callback: "inv:view:", text: "An unrelated message", navigate: true},
		{name: "unknown command", lang: langFA, text: "/help"},
		{name: "unsupported message", lang: langFA},
		{name: "text receipt", lang: langFA, text: "Transaction 123456", submit: true},
		{name: "photo receipt", lang: langFA, photo: true, caption: "Receipt caption", submit: true},
	}
	for _, tc := range cases {
		test.Run(tc.name, func(test *testing.T) {
			dbtest.InitDB(test, filepath.Join(test.TempDir(), "proof.db"))
			db := database.GetDB()
			owner := model.User{Username: "proof-owner", Role: "admin"}
			if err := db.Create(&owner).Error; err != nil {
				test.Fatal(err)
			}
			cfg := model.BotConfig{OwnerId: owner.Id, Presentation: model.BotPresentation{Labels: map[string]string{"fa:invoices": "Custom invoices"}}}
			if err := db.Create(&cfg).Error; err != nil {
				test.Fatal(err)
			}
			const buyer int64 = 4242
			customer, err := botSvc.GetOrCreateCustomer(owner.Id, buyer, "buyer")
			if err != nil {
				test.Fatal(err)
			}
			if err := botSvc.SetLanguage(customer.Id, tc.lang); err != nil {
				test.Fatal(err)
			}
			order := model.BotOrder{OwnerId: owner.Id, BuyerTgId: buyer, Kind: model.BotOrderKindPurchase, Status: model.BotOrderPendingPayment, PublicToken: "proof-test"}
			if err := db.Create(&order).Error; err != nil {
				test.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":4242,"type":"private"}}}`))
			}))
			defer server.Close()
			bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
			if err != nil {
				test.Fatal(err)
			}
			inst := botInstance{ownerId: owner.Id, bot: bot, states: newChatStateStore()}
			inst.states.set(buyer, "awaiting_proof:"+strconv.Itoa(order.Id))
			if tc.callback != "" {
				query := telego.CallbackQuery{
					ID: "test-callback", From: telego.User{ID: buyer, Username: "buyer"},
					Message: &telego.Message{Chat: telego.Chat{ID: buyer, Type: "private"}},
					Data:    tc.callback + strconv.Itoa(order.Id),
				}
				if err := inst.handleCallback(nil, query); err != nil {
					test.Fatal(err)
				}
			}
			message := telego.Message{Chat: telego.Chat{ID: buyer}, From: &telego.User{ID: buyer, Username: "buyer"}, Text: tc.text, Caption: tc.caption}
			if tc.photo {
				message.Photo = []telego.PhotoSize{{FileID: "photo-small"}, {FileID: "photo-large"}}
			}
			if err := inst.handleMessage(nil, message); err != nil {
				test.Fatal(err)
			}
			var reloaded model.BotOrder
			if err := db.First(&reloaded, order.Id).Error; err != nil {
				test.Fatal(err)
			}
			_, waiting := inst.states.get(buyer)
			if tc.submit {
				if reloaded.Status != model.BotOrderPendingReview || waiting {
					test.Fatalf("valid receipt not submitted: %+v waiting=%v", reloaded, waiting)
				}
				if tc.photo && (reloaded.ProofTgFileId != "photo-large" || reloaded.ProofText != tc.caption) {
					test.Fatalf("photo receipt corrupted: %+v", reloaded)
				}
				if !tc.photo && reloaded.ProofText != tc.text {
					test.Fatalf("text receipt corrupted: %+v", reloaded)
				}
			} else {
				if reloaded.Status != model.BotOrderPendingPayment || reloaded.ProofText != "" || reloaded.ProofTgFileId != "" {
					test.Fatalf("navigation became payment proof: %+v", reloaded)
				}
				if waiting == tc.navigate {
					test.Fatalf("wrong navigation state: waiting=%v navigate=%v", waiting, tc.navigate)
				}
			}
		})
	}
}
