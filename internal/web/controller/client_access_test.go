package controller

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestResellerClientOwnership(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "ownership.db"))
	records := []model.ClientRecord{
		{Email: "own@example.test", OwnerId: 2},
		{Email: "other@example.test", OwnerId: 3},
	}
	if err := database.GetDB().Create(&records).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		role   string
		emails []string
		want   int
	}{
		{"own client", "reseller", []string{records[0].Email}, http.StatusNoContent},
		{"duplicate own client", "reseller", []string{records[0].Email, records[0].Email}, http.StatusNoContent},
		{"mixed ownership", "reseller", []string{records[0].Email, records[1].Email}, http.StatusForbidden},
		{"unknown client", "reseller", []string{"unknown@example.test"}, http.StatusForbidden},
		{"owner sees both", "admin", []string{records[0].Email, records[1].Email}, http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			session.SetAPIAuthUser(c, &model.User{Id: 2, Role: tt.role})
			if checkClientEmails(c, tt.emails...) {
				c.Status(http.StatusNoContent)
				c.Writer.WriteHeaderNow()
			}
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestResellerInboundDisplayRedaction(t *testing.T) {
	inbound := &model.Inbound{
		Settings:       `{"password":"server-secret","clients":[{"email":"own","enable":true},{"email":"other"}]}`,
		StreamSettings: `{"network":"tcp","security":"tls","tlsSettings":{"keys":["internal-key"]}}`,
		Sniffing:       `{"enabled":true}`,
		Up:             60,
		Down:           50,
		ClientStats:    []xray.ClientTraffic{{Email: "own", Up: 5, Down: 4}, {Email: "other", Up: 55, Down: 46}},
	}
	redactResellerInbound(inbound, map[string]bool{"own": true})
	if len(inbound.ClientStats) != 1 || inbound.ClientStats[0].Email != "own" || inbound.Up != 5 || inbound.Down != 4 {
		t.Fatalf("expected the reseller's own traffic only: %+v", inbound)
	}
	if !strings.Contains(inbound.Settings, `"email":"own"`) ||
		strings.Contains(inbound.Settings, "other") || strings.Contains(inbound.Settings, "server-secret") ||
		inbound.StreamSettings != `{"network":"tcp","security":"tls"}` {
		t.Fatalf("unexpected display settings: %s %s", inbound.Settings, inbound.StreamSettings)
	}
}
