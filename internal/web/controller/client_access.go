package controller

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func resellerUser(c *gin.Context) *model.User {
	user := session.GetLoginUser(c)
	if user != nil && user.Role == "reseller" {
		return user
	}
	return nil
}

func denyPanelAccess(c *gin.Context) {
	c.AbortWithStatus(http.StatusForbidden)
}

func requireOwnedClientEmail(c *gin.Context) {
	if checkClientEmails(c, c.Param("email")) {
		c.Next()
	}
}

func checkClientEmails(c *gin.Context, emails ...string) bool {
	user := resellerUser(c)
	if user == nil || len(emails) == 0 {
		return true
	}
	unique := slices.Compact(slices.Sorted(slices.Values(emails)))
	for batch := range slices.Chunk(unique, 500) {
		var count int64
		err := database.GetDB().Model(&model.ClientRecord{}).
			Where("owner_id = ? AND email IN ?", user.Id, batch).Count(&count).Error
		if err != nil {
			_ = c.AbortWithError(http.StatusInternalServerError, err)
			return false
		}
		if count != int64(len(batch)) {
			denyPanelAccess(c)
			return false
		}
	}
	return true
}

func allowsInboundIDs(user *model.User, ids []int) bool {
	if user == nil || user.Role != "reseller" || user.AllowedInboundsMode != "select" {
		return true
	}
	for _, id := range ids {
		if !slices.Contains(user.AllowedInboundIds, id) {
			return false
		}
	}
	return true
}

func checkInboundIDs(c *gin.Context, ids []int) bool {
	if !allowsInboundIDs(resellerUser(c), ids) {
		denyPanelAccess(c)
		return false
	}
	return true
}

func checkClientCreate(c *gin.Context, user *model.User, payload *service.ClientCreatePayload) bool {
	if !allowsInboundIDs(user, payload.InboundIds) {
		denyPanelAccess(c)
		return false
	}
	var otherOwner int64
	err := database.GetDB().Model(&model.ClientRecord{}).
		Where("email IN ? AND owner_id <> ?", []string{payload.Client.Email, strings.TrimSpace(payload.Client.Email)}, user.Id).
		Count(&otherOwner).Error
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, err)
		return false
	}
	if otherOwner > 0 {
		denyPanelAccess(c)
		return false
	}
	payload.Client.OwnerId = user.Id
	return true
}

func ownedEmailSet(ownerID int) (map[string]bool, error) {
	var emails []string
	err := database.GetDB().Model(&model.ClientRecord{}).
		Where("owner_id = ?", ownerID).Pluck("email", &emails).Error
	owned := make(map[string]bool, len(emails))
	for _, email := range emails {
		owned[email] = true
	}
	return owned, err
}

func filterAllowedStrings(values []string, allowed map[string]bool) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if allowed[value] {
			out = append(out, value)
		}
	}
	return out
}

// The reseller's inbound list needs display metadata and their own client
// counts. Raw protocol and transport settings can contain server credentials.
func redactResellerInbound(inbound *model.Inbound, owned map[string]bool) {
	type displayClient struct {
		Email  string `json:"email"`
		Enable *bool  `json:"enable,omitempty"`
	}
	var settings struct {
		Clients []displayClient `json:"clients"`
	}
	if json.Unmarshal([]byte(inbound.Settings), &settings) == nil {
		settings.Clients = slices.DeleteFunc(settings.Clients, func(client displayClient) bool {
			return !owned[client.Email]
		})
		inbound.Settings = marshalInboundDisplay(settings)
	} else {
		inbound.Settings = "{}"
	}

	var transport struct {
		Network  string `json:"network,omitempty"`
		Security string `json:"security,omitempty"`
	}
	if json.Unmarshal([]byte(inbound.StreamSettings), &transport) == nil {
		inbound.StreamSettings = marshalInboundDisplay(transport)
	} else {
		inbound.StreamSettings = "{}"
	}
	inbound.Sniffing = "{}"
	inbound.FallbackParent = nil
	inbound.Up, inbound.Down = 0, 0
	inbound.ClientStats = slices.DeleteFunc(inbound.ClientStats, func(stats xray.ClientTraffic) bool {
		return !owned[stats.Email]
	})
	for _, stats := range inbound.ClientStats {
		inbound.Up += stats.Up
		inbound.Down += stats.Down
	}
}

func marshalInboundDisplay(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}
