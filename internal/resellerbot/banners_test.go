package resellerbot

import (
	"bytes"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func TestBannerAssetsFitTelegramPhotos(test *testing.T) {
	for name, data := range map[string][]byte{"welcome.png": welcomeBanner, "germany.png": germanyBanner} {
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || len(data) > 10*1024*1024 || config.Width+config.Height > 10000 || config.Width == 0 || config.Height == 0 {
			test.Fatalf("invalid embedded photo %s: %+v, %v", name, config, err)
		}
		if config.Width < config.Height || config.Width > 20*config.Height {
			test.Fatalf("invalid banner aspect ratio: %s", name)
		}
	}
}

func TestBannerCaptionKeepsLongWelcomeIntact(test *testing.T) {
	markup := shopMenuKeyboard(langFA, nil)
	short := "<b>VPN شاپ</b>"
	params, separate := bannerPhotoParams(42, "welcome.png", welcomeBanner, short, markup)
	if separate || params.Caption != short || params.ParseMode != "HTML" || params.ReplyMarkup != markup {
		test.Fatal("short welcome must attach its text and keyboard to the photo")
	}
	long := "<b>" + strings.Repeat("سلام", 400) + "</b>"
	params, separate = bannerPhotoParams(42, "welcome.png", welcomeBanner, long, markup)
	if !separate || params.Caption != "" || params.ReplyMarkup != nil {
		test.Fatal("long HTML welcomes must be sent separately without truncation")
	}
}

func TestBannerCacheRetryAndTextFallback(test *testing.T) {
	type request struct {
		photo, cached, welcome, keyboard bool
	}
	requests := make(chan request, 8)
	var photos atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		isPhoto := strings.HasSuffix(r.URL.Path, "/sendPhoto")
		requests <- request{photo: isPhoto, cached: bytes.Contains(body, []byte("cached-banner")), welcome: bytes.Contains(body, []byte("Welcome")), keyboard: bytes.Contains(body, []byte("keyboard"))}
		w.Header().Set("Content-Type", "application/json")
		if isPhoto {
			n := photos.Add(1)
			if n == 2 || n >= 4 {
				_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Photo unavailable"}`)
				return
			}
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":42,"type":"private"},"photo":[{"file_id":"cached-banner","file_unique_id":"banner","width":100,"height":60}]}}`)
	}))
	defer server.Close()
	bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
	if err != nil {
		test.Fatal(err)
	}
	inst := &botInstance{bot: bot}
	markup := tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton("Buy").WithCallbackData("buy:1")))
	for i := 0; i < 3; i++ {
		inst.sendBanner(42, "test.png", []byte("test banner"), "Welcome", markup)
	}
	// First upload succeeds. A stale Telegram file ID is reuploaded. If both
	// attempts fail, the original text and buttons must still be sent.
	for i, wantCached := range []bool{false, true, false, true, false, false} {
		select {
		case got := <-requests:
			if got.photo != (i < 5) || got.cached != wantCached || !got.welcome || !got.keyboard {
				test.Fatalf("request %d lost photo/cache/text/keyboard: %+v", i, got)
			}
		default:
			test.Fatalf("missing request %d", i)
		}
	}
}

func TestBannerAnimationCacheRetryAndPhotoFallback(test *testing.T) {
	type request struct {
		photo, cached, welcome, keyboard bool
	}
	requests := make(chan request, 8)
	var photos atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		isPhoto := strings.HasSuffix(r.URL.Path, "/sendAnimation")
		requests <- request{photo: isPhoto, cached: bytes.Contains(body, []byte("cached-banner")), welcome: bytes.Contains(body, []byte("Welcome")), keyboard: bytes.Contains(body, []byte("keyboard"))}
		w.Header().Set("Content-Type", "application/json")
		if isPhoto {
			n := photos.Add(1)
			if n == 2 || n >= 4 {
				_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Photo unavailable"}`)
				return
			}
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1,"date":1,"chat":{"id":42,"type":"private"},"animation":{"file_id":"cached-banner","file_unique_id":"banner","width":1280,"height":720,"duration":5}}}`)
	}))
	defer server.Close()
	bot, err := telego.NewBot("123456:"+strings.Repeat("a", 35), telego.WithAPIServer(server.URL))
	if err != nil {
		test.Fatal(err)
	}
	inst := &botInstance{bot: bot}
	markup := tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton("Buy").WithCallbackData("buy:1")))
	for i := 0; i < 3; i++ {
		inst.sendWelcome(42, "Welcome", markup)
	}
	// First upload succeeds. A stale Telegram file ID is reuploaded. If both
	// attempts fail, the original text and buttons must still be sent.
	for i, wantCached := range []bool{false, true, false, true, false, false} {
		select {
		case got := <-requests:
			if got.photo != (i < 5) || got.cached != wantCached || !got.welcome || !got.keyboard {
				test.Fatalf("request %d lost photo/cache/text/keyboard: %+v", i, got)
			}
		default:
			test.Fatalf("missing request %d", i)
		}
	}
}
