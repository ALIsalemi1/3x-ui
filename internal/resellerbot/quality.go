package resellerbot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	tu "github.com/mymmrac/telego/telegoutil"
)

const radarURL = "https://radar.salemiservice.tr/"

// Public status.json contains IDs only. Keep the labels in sync with the radar.
var radarRoutes = []struct{ country, id, label, number string }{
	{"radarDE", "151", "radarTunnel", " 1"},
	{"radarDE", "121", "radarTunnel", " 2"},
	{"radarDE", "134", "radarOutbound", ""},
	{"radarDE", "direct-1", "radarDirect", " 1"},
	{"radarDE", "direct-2", "radarDirect", " 2"},
	{"radarDE", "direct-4", "radarDirect", " 3"},
	{"radarAL", "136", "radarTunnel", " 1"},
	{"radarAL", "137", "radarTunnel", " 2"},
	{"radarAL", "160", "radarOutbound", ""},
	{"radarFI", "125", "radarTunnel", " 1"},
	{"radarFI", "126", "radarTunnel", " 2"},
	{"radarFI", "171", "radarOutbound", ""},
}

type radarRow struct {
	State   string
	MS      *float64
	Minutes [][]int
}
type radarReport struct {
	TS   int64
	Rows map[string]radarRow
}

type radarCache struct {
	mu     sync.Mutex
	next   time.Time
	report radarReport
}

var shopRadar radarCache
var radarClient = &http.Client{
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func fetchRadar(client *http.Client, url string) radarReport {
	resp, err := client.Get(url)
	if err != nil {
		return radarReport{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return radarReport{}
	}
	const limit = 512 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var report radarReport
	if err != nil || len(body) > limit || json.Unmarshal(body, &report) != nil {
		return radarReport{}
	}
	return report
}

// Share a single public snapshot across buyers, including a short failure cooldown.
func (c *radarCache) get(client *http.Client, url string) radarReport {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !time.Now().Before(c.next) {
		c.report = fetchRadar(client, url)
		c.next = time.Now().Add(10 * time.Second)
	}
	return c.report
}

func (r radarRow) quality(lang string) string {
	var status string
	switch r.State {
	case "ok":
		status = "🟢 " + t(lang, "radarOK")
		if r.MS != nil && *r.MS >= 0 {
			status += fmt.Sprintf(" · %.0f ms", *r.MS)
		}
	case "fail":
		status = "🔴 " + t(lang, "radarFail")
	case "disabled":
		return "⚪ " + t(lang, "radarDisabled")
	default:
		return "⚪ " + t(lang, "radarUnknown")
	}
	if pct, ok := r.uptime(); ok {
		status += fmt.Sprintf(" · %.2f%%", pct)
	}
	return status
}

func radarCounts(pair []int) (float64, float64) {
	if len(pair) != 2 || pair[0] < 0 || pair[1] < pair[0] {
		return 0, 0
	}
	return float64(pair[0]), float64(pair[1])
}

func (r radarRow) uptime() (float64, bool) {
	var passed, total float64
	for _, pair := range r.Minutes[max(0, len(r.Minutes)-60):] {
		p, n := radarCounts(pair)
		passed += p
		total += n
	}
	if total == 0 {
		return 0, false
	}
	return 100 * passed / total, true
}

func (r radarReport) clock() string {
	return time.Unix(r.TS, 0).In(time.FixedZone("Tehran", 3*3600+1800)).Format("15:04")
}

func (r radarReport) messages(lang string, now time.Time) (string, string) {
	checked := time.Unix(r.TS, 0)
	if age := now.Sub(checked); age > 155*time.Second || age < -30*time.Second {
		return t(lang, "radarUnavailable"), ""
	}
	var lines strings.Builder
	country := ""
	online, active, disabled := 0, 0, 0
	for _, route := range radarRoutes {
		row := r.Rows[route.id]
		switch row.State {
		case "ok":
			online++
			active++
		case "fail":
			active++
		case "disabled":
			disabled++
		}
		if country != route.country {
			country = route.country
			fmt.Fprintf(&lines, "\n\n<b>%s</b>", t(lang, country))
		}
		fmt.Fprintf(&lines, "\n%s%s · %s", t(lang, route.label), route.number, row.quality(lang))
	}
	if active+disabled == 0 {
		return t(lang, "radarUnavailable"), ""
	}
	head := "<b>" + t(lang, "menuQuality") + "</b>\n" + t(lang, "radarChecked", r.clock()) + "\n" + t(lang, "radarSummary", online, active-online, disabled, len(radarRoutes)-active-disabled)
	legend := "\n\n" + t(lang, "radarLegend")
	return head + lines.String() + legend, head + legend
}

func (inst *botInstance) sendQuality(chatID int64, lang string) {
	report := shopRadar.get(radarClient, radarURL+"status.json")
	link := tu.InlineKeyboardButton(t(lang, "radarLink")).WithURL(radarURL)
	markup := tu.InlineKeyboard(tu.InlineKeyboardRow(link))
	text, caption := report.messages(lang, time.Now())
	if caption != "" {
		if data := report.card(lang); len(data) > 0 {
			params, _ := bannerPhotoParams(chatID, "radar.png", data, caption, markup)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if _, err := inst.bot.SendPhoto(ctx, params); err == nil {
				return
			}
		}
	}
	inst.send(chatID, text, markup)
}
