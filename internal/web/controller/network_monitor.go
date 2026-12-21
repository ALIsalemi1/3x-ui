package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

// Only expose the public measurements used by the dashboard. No caller-supplied
// addresses, panel credentials or incoming headers go to the radar.
type monitorRoute struct {
	State   string     `json:"state"`
	MS      *float64   `json:"ms"`
	Up      *float64   `json:"up"`
	Down    *float64   `json:"down"`
	Rate    *float64   `json:"rate"`
	Minutes [][]int    `json:"minutes"`
	Samples []*float64 `json:"samples"`
}
type monitorNet struct {
	At     int64      `json:"at"`
	Last   int64      `json:"last"`
	Values []*float64 `json:"values,omitempty"`
	Events []*float64 `json:"events,omitempty"`
}
type monitorReport struct {
	TS     int64                   `json:"ts"`
	Method string                  `json:"method"`
	Rows   map[string]monitorRoute `json:"rows"`
	Nets   map[string]monitorNet   `json:"nets"`
}

var monitorCache struct {
	sync.Mutex
	until  time.Time
	report monitorReport
}
var monitorClient = &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func readMonitorFeed(client *http.Client, path string, dest any) bool {
	resp, err := client.Get("https://radar.salemiservice.tr/" + path)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	const limit = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	return err == nil && len(raw) <= limit && json.Unmarshal(raw, dest) == nil
}

func collectMonitor(client *http.Client) monitorReport {
	var report monitorReport
	var history struct {
		Rows map[string]struct {
			Minute  int64
			Samples []*float64
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		if !readMonitorFeed(client, "status.json", &report) {
			report = monitorReport{}
		}
	})
	wg.Go(func() {
		if !readMonitorFeed(client, "quality.json", &history) {
			history.Rows = nil
		}
	})
	var feeds [4]monitorNet
	keys := []string{"mci", "irancell", "tci", "rightel"}
	for i, key := range keys {
		wg.Go(func() {
			var net monitorNet
			if readMonitorFeed(client, "datacenters/"+key+".json", &net) {
				if i < 2 && len(net.Values) == 360 {
					net.Values = net.Values[300:]
					net.Events = nil
					feeds[i] = net
				}
				if i >= 2 && len(net.Events) == 72 {
					net.Events = net.Events[60:]
					net.Values = nil
					feeds[i] = net
				}
			}
		})
	}
	wg.Wait()
	report.Nets = make(map[string]monitorNet)
	for i, key := range keys {
		report.Nets[key] = feeds[i]
	}
	for id, row := range report.Rows {
		row.Samples = nil
		h := history.Rows[id]
		if h.Minute > 0 && h.Minute <= report.TS/60 && report.TS/60-h.Minute < 60 {
			row.Samples = make([]*float64, 60)
			end := 60 - int(report.TS/60-h.Minute)
			count := min(end, len(h.Samples))
			copy(row.Samples[end-count:end], h.Samples[len(h.Samples)-count:])
		}
		report.Rows[id] = row
	}
	return report
}

func (a *APIController) networkMonitor(c *gin.Context) {
	if session.GetLoginUser(c) == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	monitorCache.Lock()
	if !time.Now().Before(monitorCache.until) {
		monitorCache.report = collectMonitor(monitorClient)
		monitorCache.until = time.Now().Add(30 * time.Second)
	}
	snapshot := monitorCache.report
	monitorCache.Unlock()
	jsonObj(c, snapshot, nil)
}
