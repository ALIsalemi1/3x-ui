package resellerbot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestQualityMenu(tst *testing.T) {
	for _, lang := range []string{langFA, langEN} {
		for _, layout := range []string{"compact", "spacious"} {
			cfg := &model.BotConfig{Presentation: model.BotPresentation{MenuLayout: layout, Labels: map[string]string{lang + ":quality": "Radar"}}}
			found := false
			for _, row := range shopMenuKeyboard(lang, cfg).Keyboard {
				for _, button := range row {
					if button.Text == "Radar" {
						found = true
					}
				}
			}
			for _, label := range []string{"Radar", t(lang, "menuQuality")} {
				if !found || !isShopMenuText(label, cfg) || shopMenuAction(lang, label, cfg) != "quality" {
					tst.Fatal(lang, layout, label)
				}
			}
		}
	}
}

func TestQualityReport(tst *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"ts":1700000000,"rows":{"151":{"state":"ok","ms":21,"minutes":[null,[1,1],[1,2],[5,1]]},"136":{"state":"fail","ms":999},"171":{"state":"disabled"},"direct-4":{"state":"ok","ms":150}}}`)
	}))
	defer server.Close()
	cache := new(radarCache)
	report := cache.get(server.Client(), server.URL)
	cache.get(server.Client(), server.URL)
	if calls != 1 {
		tst.Fatal(calls)
	}
	now := time.Unix(1700000000, 0)
	msg := report.message(langFA, now)
	for _, want := range []string{"2 برقرار", "1 خطای اتصال", "1 غیرفعال", "8 نامشخص", "21 ms", "66.67%", "مستقیم 3", "150 ms", "اوتباند", "01:43"} {
		if !strings.Contains(msg, want) {
			tst.Fatalf("missing %s in %s", want, msg)
		}
	}
	if strings.Contains(msg, "999") || !strings.Contains(report.message(langEN, now), "Direct 3") {
		tst.Fatal(msg)
	}
	for _, at := range []time.Time{now.Add(156 * time.Second), now.Add(-time.Minute)} {
		if report.message(langFA, at) != t(langFA, "radarUnavailable") {
			tst.Fatal("unexpected live status")
		}
	}
}

func TestQualityUnavailable(tst *testing.T) {
	for _, code := range []int{200, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			fmt.Fprint(w, "<html>error</html>")
		}))
		report := fetchRadar(server.Client(), server.URL)
		server.Close()
		if report.message(langEN, time.Now()) != t(langEN, "radarUnavailable") {
			tst.Fatal("unexpected live status")
		}
	}
}
