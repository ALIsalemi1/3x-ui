package resellerbot

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/sub"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"

	"github.com/mymmrac/telego"
)

func TestTrialDeliveryAndRecovery(test *testing.T) {
	for _, lang := range []string{langFA, langEN} {
		test.Run(lang, func(test *testing.T) {
			dbtest.InitDB(test, filepath.Join(test.TempDir(), "x-ui.db"))
			service.RegisterSubLinkProvider(sub.NewLinkProvider())
			test.Cleanup(func() { service.RegisterSubLinkProvider(nil) })
			db := database.GetDB()
			owner := &model.User{Username: "trial-owner", Role: "admin"}
			if err := db.Create(owner).Error; err != nil {
				test.Fatal(err)
			}
			inbound := &model.Inbound{UserId: owner.Id, Tag: "trial-vless", Enable: true, Listen: "203.0.113.5", Port: 443, Protocol: model.VLESS, Settings: `{"clients":[],"decryption":"none"}`, StreamSettings: `{"network":"tcp","security":"none"}`}
			if err := db.Create(inbound).Error; err != nil {
				test.Fatal(err)
			}
			plan := &model.BotPlan{OwnerId: owner.Id, Name: "Free trial", TrafficGB: 0.1, DurationDays: 1, InboundIds: []int{inbound.Id}, Enabled: true, IsTrial: true}
			if err := db.Create(plan).Error; err != nil {
				test.Fatal(err)
			}
			if err := db.Where("key = ?", "subURI").Delete(&model.Setting{}).Error; err != nil {
				test.Fatal(err)
			}
			if err := db.Create(&model.Setting{Key: "subURI", Value: "https://sub.example/sub/"}).Error; err != nil {
				test.Fatal(err)
			}
			type sentMessage struct {
				Text        string          `json:"text"`
				ReplyMarkup json.RawMessage `json:"reply_markup"`
				Photo       []byte
			}
			messages := make(chan sentMessage, 16)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var message sentMessage
				if strings.HasSuffix(r.URL.Path, "/sendPhoto") {
					if err := r.ParseMultipartForm(2 << 20); err != nil {
						test.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					defer r.MultipartForm.RemoveAll()
					message.Text = r.FormValue("caption")
					message.ReplyMarkup = json.RawMessage(r.FormValue("reply_markup"))
					for _, files := range r.MultipartForm.File {
						for _, file := range files {
							reader, err := file.Open()
							if err != nil {
								test.Error(err)
								continue
							}
							message.Photo, _ = io.ReadAll(reader)
							reader.Close()
						}
					}
				} else if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				messages <- message
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":4242,"type":"private"}}}`))
			}))
			test.Cleanup(server.Close)
			bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
			if err != nil {
				test.Fatal(err)
			}
			inst := &botInstance{ownerId: owner.Id, bot: bot}
			const buyerID int64 = 4242
			claimedAt := time.Now().UnixMilli()
			inst.handleTrial(buyerID, buyerID, "buyer", lang)
			var client model.ClientRecord
			if err := db.Where("owner_id = ?", owner.Id).First(&client).Error; err != nil {
				test.Fatal(err)
			}
			if client.TotalGB != 107374182 {
				test.Fatalf("fractional trial quota = %d", client.TotalGB)
			}
			day := (24 * time.Hour).Milliseconds()
			if expiry := client.ExpiryTime; expiry < claimedAt+day || expiry > time.Now().UnixMilli()+day {
				test.Fatalf("trial expiry %d must be one day after claiming it", expiry)
			}
			subscription, err := botSvc.GetSubscriptionByEmail(owner.Id, client.Email)
			if err != nil {
				test.Fatal(err)
			}
			assertDelivery := func(activated bool) {
				test.Helper()
				select {
				case card := <-messages:
					if strings.Contains(card.Text, t(lang, "trialActivated")) != activated || strings.Contains(card.Text, client.SubID) || strings.Contains(card.Text, "https://") || strings.Contains(card.Text, "localhost") || !strings.Contains(string(card.ReplyMarkup), "sub:configs:"+strconv.Itoa(subscription.Id)) {
						test.Fatalf("trial delivery exposes a link or lacks buttons: %+v", card)
					}
					config, _, err := image.DecodeConfig(bytes.NewReader(card.Photo))
					if err != nil || config.Width != 512 || config.Height != 512 || strings.Contains(card.Text, "vless://") {
						test.Fatalf("delivery must contain a QR image without direct connection links: %+v, %v", config, err)
					}
				default:
					test.Fatal("trial created but subscription card was not sent")
				}
				select {
				case config := <-messages:
					test.Fatalf("unexpected extra/direct connection message: %q", config.Text)
				default:
				}
			}
			assertDelivery(true)
			// The explicit link/QR button still returns the current subscription URL.
			inst.handleGetConfigs(buyerID, strconv.Itoa(subscription.Id), lang)
			select {
			case message := <-messages:
				if !strings.Contains(message.Text, "https://sub.example/sub/"+client.SubID) || len(message.Photo) == 0 {
					test.Fatalf("link button must deliver the current URL and QR: %+v", message)
				}
			default:
				test.Fatal("link button did not respond")
			}
			// A newer trial owned by a different buyer must not be redelivered
			// to this buyer, and recovery must not create an additional client.
			if _, err := botSvc.ClaimTrial(owner.Id, 4343, "other-buyer"); err != nil {
				test.Fatal(err)
			}
			inst.handleTrial(buyerID, buyerID, "buyer", lang)
			select {
			case message := <-messages:
				if message.Text != t(lang, "trialAlreadyUsed") {
					test.Fatalf("trial one-use restriction was bypassed: %q", message.Text)
				}
			default:
				test.Fatal("repeat trial request did not respond")
			}
			assertDelivery(false)
			// Used trials must not be redelivered after expiry, depletion or disablement.
			for _, exhausted := range []struct {
				name         string
				expiry, used int64
				enabled      bool
			}{
				{"expired", time.Now().Add(-time.Minute).UnixMilli(), 0, true},
				{"quota exhausted", time.Now().Add(time.Hour).UnixMilli(), 1000, true},
				{"disabled", time.Now().Add(time.Hour).UnixMilli(), 0, false},
			} {
				test.Run(exhausted.name, func(test *testing.T) {
					if err := db.Model(&xray.ClientTraffic{}).Where("email = ?", client.Email).Updates(map[string]any{"expiry_time": exhausted.expiry, "total": 1000, "up": exhausted.used, "down": 0, "enable": exhausted.enabled}).Error; err != nil {
						test.Fatal(err)
					}
					inst.handleTrial(buyerID, buyerID, "buyer", lang)
					select {
					case message := <-messages:
						if message.Text != t(lang, "trialAlreadyUsed") || len(message.Photo) != 0 {
							test.Fatalf("wrong used-trial response: %+v", message)
						}
					default:
						test.Fatal("missing already-used response")
					}
					select {
					case extra := <-messages:
						test.Fatalf("unusable trial redelivered: %+v", extra)
					default:
					}
				})
			}
			// Withdrawing the current trial offer must not erase the used-trial response.
			if err := db.Model(plan).Update("enabled", false).Error; err != nil {
				test.Fatal(err)
			}
			inst.handleTrial(buyerID, buyerID, "buyer", lang)
			select {
			case message := <-messages:
				if message.Text != t(lang, "trialAlreadyUsed") {
					test.Fatalf("disabled offer hid trial history: %+v", message)
				}
			default:
				test.Fatal("missing already-used response after disabling offer")
			}
			select {
			case extra := <-messages:
				test.Fatalf("unexpected old trial or subscriptions: %+v", extra)
			default:
			}
			var count int64
			if err := db.Model(&model.ClientRecord{}).Where("owner_id = ?", owner.Id).Count(&count).Error; err != nil || count != 2 {
				test.Fatalf("retry created another client: count=%d, error=%v", count, err)
			}
			if err := botSvc.CleanupExpiredTrials(time.UnixMilli(client.ExpiryTime)); err != nil {
				test.Fatal(err)
			}
			if err := db.Model(&model.ClientRecord{}).Where("id = ?", client.Id).Count(&count).Error; err != nil || count != 0 {
				test.Fatalf("expired trial client still present: count=%d, error=%v", count, err)
			}
			orders, err := botSvc.ListOrdersForBuyer(owner.Id, buyerID)
			if err != nil || len(orders) != 1 || orders[0].Status != model.BotOrderApproved {
				test.Fatalf("trial cleanup lost its order history: orders=%v, error=%v", orders, err)
			}
			if _, err := botSvc.ClaimTrial(owner.Id, buyerID, "buyer"); err == nil || err.Error() != "trial already used" {
				test.Fatalf("trial cleanup changed eligibility: %v", err)
			}
		})
	}
}
