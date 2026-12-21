package controller

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type monitorTransport func(*http.Request) (*http.Response, error)

func (f monitorTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMonitorSnapshot(t *testing.T) {
	c := &http.Client{Transport: monitorTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "radar.salemiservice.tr" || r.URL.Scheme != "https" || r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("wrong radar request")
		}
		s := "{}"
		switch r.URL.Path {
		case "/status.json":
			s = `{"ts":6000,"rows":{"151":{"state":"ok","ms":99}}}`
		case "/quality.json":
			s = `{"rows":{"151":{"minute":99,"samples":[99,null,108]}}}`
		case "/datacenters/mci.json":
			s = `{"at":6000,"values":[` + strings.Repeat("0,", 359) + `1]}`
		case "/datacenters/tci.json":
			s = `{"at":6000,"events":[` + strings.Repeat("0,", 71) + `1]}`
		default:
			s = "broken"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(s))}, nil
	})}
	d := collectMonitor(c)
	v := d.Rows["151"].Samples
	if len(v) != 60 || v[59] != nil || v[58] == nil || *v[58] != 108 || v[57] != nil {
		t.Fatal("minute alignment")
	}
	if len(d.Nets["mci"].Values) != 60 || len(d.Nets["tci"].Events) != 12 || d.Nets["rightel"].At != 0 {
		t.Fatal("operator windows")
	}
}
