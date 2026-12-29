package middleware

import (
	"net/http"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/web/session"

	"github.com/gin-gonic/gin"
)

// Routes which operate on an individual client also verify its ownership in
// the handler. Keep global export, import, reset and deletion owner-only.
var resellerAllowedRoutes = map[string]bool{
	"GET user/sales": true, "POST user/sales/:action": true,
	"GET user/info": true, "GET user/overview": true, "GET user/monitor": true,
	"POST setting/all": true, "POST setting/defaultSettings": true,
	"GET server/status": true, "GET server/getPanelUpdateInfo": true,
	"GET inbounds/list/slim": true, "GET inbounds/options": true,
	"GET hosts/list": true, "GET nodes/list": true,
	"GET clients/list": true, "GET clients/list/paged": true,
	"GET clients/get/:email": true, "GET clients/get/tgId/:tgId": true,
	"GET clients/traffic/:email": true, "GET clients/subLinks/:subId": true,
	"GET clients/links/:email": true, "POST clients/happLink/:id": true,
	"POST clients/add": true, "POST clients/renewalPreview": true,
	"POST clients/update/:email": true, "POST clients/del/:email": true,
	"POST clients/:email/attach": true, "POST clients/:email/detach": true,
	"POST clients/:email/externalLinks": true,
	"POST clients/bulkAdjust":           true, "POST clients/bulkEnable": true,
	"POST clients/bulkDisable": true, "POST clients/bulkDel": true,
	"POST clients/bulkCreate": true, "POST clients/bulkAttach": true,
	"POST clients/bulkDetach": true, "POST clients/bulkResetTraffic": true,
	"POST clients/resetTraffic/:email": true, "POST clients/updateTraffic/:email": true,
	"POST clients/ips/:email": true, "POST clients/clearIps/:email": true,
	"POST clients/hwids/:email": true, "DELETE clients/hwids/:email": true,
	"DELETE clients/hwids/:email/:id": true,
	"POST clients/onlines":            true, "POST clients/onlinesByGuid": true,
	"POST clients/activeInbounds": true, "POST clients/lastOnline": true,
	"POST clients/groups/bulkAdd": true, "POST clients/groups/bulkRemove": true,
}

func RBACMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := session.GetLoginUser(c)
		if user == nil {
			c.Next()
			return
		}
		if user.Role != "reseller" {
			c.Next()
			return
		}

		basePath := strings.TrimRight(c.GetString("base_path"), "/")
		path, matched := strings.CutPrefix(c.FullPath(), basePath+"/panel/api/")
		if matched && (resellerAllowedRoutes[c.Request.Method+" "+path] || strings.HasPrefix(path, "bot/")) {
			c.Next()
			return
		}

		c.AbortWithStatus(http.StatusForbidden)
	}
}
