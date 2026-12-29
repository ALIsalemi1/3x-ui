package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

func salesDigest(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

// Only the reseller's interactive session may issue a credential.
func salesStatus(c *gin.Context) {
	u := resellerUser(c)
	if u == nil || c.GetBool("api_authed") {
		denyPanelAccess(c)
		return
	}
	var row model.User
	if database.GetDB().Where("id = ? AND role = ? AND login_epoch >= 0", u.Id, "reseller").First(&row).Error != nil {
		denyPanelAccess(c)
		return
	}
	c.Header("Cache-Control", "no-store")
	jsonObj(c, gin.H{"active": row.SalesHash != "", "blocked": row.SalesBlocked}, nil)
}

func salesManage(c *gin.Context) {
	u := resellerUser(c)
	if u == nil || c.GetBool("api_authed") {
		denyPanelAccess(c)
		return
	}
	q := database.GetDB().Model(&model.User{}).Where("id = ? AND role = ? AND login_epoch >= 0 AND sales_blocked = ?", u.Id, "reseller", false)
	var token, hash string
	switch c.Param("action") {
	case "issue", "rotate":
		if c.Param("action") == "issue" {
			q = q.Where("sales_hash = ''")
		} else {
			q = q.Where("sales_hash <> ''")
		}
		token = "sale_" + rand.Text() + rand.Text()
		hash = salesDigest(token)
	case "revoke":
	default:
		c.AbortWithStatus(400)
		return
	}
	r := q.Update("sales_hash", hash)
	if r.Error != nil || r.RowsAffected != 1 {
		c.AbortWithStatus(409)
		return
	}
	c.Header("Cache-Control", "no-store")
	jsonObj(c, gin.H{"token": token, "active": hash != ""}, nil)
}

// The admin can revoke access but never retrieve or issue a reseller key.
func salesAccess(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	var body struct {
		Blocked *bool `json:"blocked"`
	}
	if err != nil || id <= 0 || c.ShouldBindJSON(&body) != nil || body.Blocked == nil {
		c.AbortWithStatus(400)
		return
	}
	changes := map[string]any{"sales_blocked": *body.Blocked}
	if *body.Blocked {
		changes["sales_hash"] = ""
	}
	r := database.GetDB().Model(&model.User{}).Where("id = ? AND role = ?", id, "reseller").Updates(changes)
	if r.Error != nil || r.RowsAffected != 1 {
		c.AbortWithStatus(409)
		return
	}
	jsonObj(c, gin.H{"blocked": *body.Blocked}, nil)
}

func salesAuth(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	tok, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	var user model.User
	if !ok || !strings.HasPrefix(tok, "sale_") || database.GetDB().Where("sales_hash = ? AND role = ? AND login_epoch >= 0 AND sales_blocked = ?", salesDigest(tok), "reseller", false).First(&user).Error != nil {
		c.AbortWithStatus(401)
		return
	}
	session.SetAPIAuthUser(c, &user)
	c.Next()
}

// Deliberately separate from panel auth, even when a session cookie is present.
func registerSales(g *gin.RouterGroup) {
	a := &ClientController{}
	g.Use(salesAuth)
	g.GET("/me", func(c *gin.Context) {
		u := resellerUser(c)
		jsonObj(c, gin.H{"username": u.Username, "limit": u.UsageLimit, "remaining": max(int64(0), u.UsageLimit-u.UsageUp-u.UsageDown), "unlimited": u.UsageLimit == 0, "used": u.UsageUp + u.UsageDown}, nil)
	})
	g.GET("/services", func(c *gin.Context) {
		u := resellerUser(c)
		var rows []struct {
			ID     int    `json:"id"`
			Remark string `json:"name"`
		}
		q := database.GetDB().Model(&model.Inbound{}).Select("id, remark").Where("enable = ?", true)
		if u.AllowedInboundsMode == "select" {
			q = q.Where("id IN ?", u.AllowedInboundIds)
		}
		err := q.Order("id").Find(&rows).Error
		jsonObj(c, rows, err)
	})
	g.GET("/clients", a.list)
	g.GET("/online", a.onlines)
	g.GET("/telegram/:tgId", a.getByTgId)
	g.GET("/subscriptions/:subId", a.getSubLinks)
	g.GET("/clients/:email", requireOwnedClientEmail, a.get)
	g.GET("/clients/:email/traffic", requireOwnedClientEmail, a.getTrafficByEmail)
	g.POST("/clients", a.salesWrite)
	g.PATCH("/clients/:email", a.salesWrite)
	g.DELETE("/clients/:email", a.salesWrite)
}

// Serialize competing bot and storefront writes for the same customer.
var salesLocks [64]sync.Mutex

func (a *ClientController) salesWrite(c *gin.Context) {
	u := resellerUser(c)
	var body struct {
		Email    string `json:"email"`
		Services []int  `json:"services"`
		Bytes    *int64 `json:"bytes"`
		Expires  *int64 `json:"expires"`
		Enabled  *bool  `json:"enabled"`
		Telegram *int64 `json:"telegram"`
	}
	create := c.Request.Method == "POST"
	remove := c.Request.Method == "DELETE"
	if !remove && (c.ShouldBindJSON(&body) != nil || body.Bytes != nil && *body.Bytes < 0 || body.Expires != nil && *body.Expires < 0) {
		c.AbortWithStatus(400)
		return
	}
	email := c.Param("email")
	if create {
		email = strings.TrimSpace(body.Email)
	}
	if email == "" || strings.ContainsAny(email, "/\\") {
		c.AbortWithStatus(400)
		return
	}
	key := sha256.Sum256([]byte(email))
	lock := &salesLocks[int(key[0])%len(salesLocks)]
	lock.Lock()
	defer lock.Unlock()
	db := database.GetDB()
	client := model.Client{Email: email, OwnerId: u.Id, Enable: true}
	hwid := 0
	if create {
		if len(body.Services) == 0 || !checkInboundIDs(c, body.Services) {
			if !c.IsAborted() {
				c.AbortWithStatus(400)
			}
			return
		}
		var n int64
		if db.Model(&model.Inbound{}).Where("id IN ? AND enable = ?", body.Services, true).Count(&n).Error != nil || int(n) != len(body.Services) {
			denyPanelAccess(c)
			return
		}
		if db.Model(&model.ClientRecord{}).Where("email = ?", email).Count(&n).Error != nil || n != 0 {
			c.AbortWithStatus(409)
			return
		}
	} else {
		rec, err := a.clientService.GetRecordByEmail(nil, email)
		if err != nil || rec.OwnerId != u.Id {
			denyPanelAccess(c)
			return
		}
		ids, err := a.clientService.GetInboundIdsForRecord(rec.Id)
		if err != nil || !allowsInboundIDs(u, ids) {
			denyPanelAccess(c)
			return
		}
		if remove {
			a.delete(c)
			return
		}
		if rec.Locked || body.Email != "" || body.Services != nil || body.Bytes == nil && body.Expires == nil && body.Enabled == nil && body.Telegram == nil {
			c.AbortWithStatus(400)
			return
		}
		client = *rec.ToClient()
		hwid = rec.LimitHwid
	}
	if u.UsageLimit > 0 && u.UsageUp >= u.UsageLimit-u.UsageDown {
		denyPanelAccess(c)
		return
	}
	if body.Bytes != nil {
		client.TotalGB = *body.Bytes
	}
	if body.Expires != nil {
		client.ExpiryTime = *body.Expires
	}
	if body.Enabled != nil {
		client.Enable = *body.Enabled
	}
	if body.Telegram != nil {
		client.TgID = *body.Telegram
	}
	var restart bool
	var err error
	if create {
		restart, err = a.clientService.Create(&a.inboundService, &service.ClientCreatePayload{Client: client, InboundIds: body.Services})
	} else {
		restart, err = a.clientService.UpdateByEmail(&a.inboundService, email, client, hwid)
	}
	if restart {
		a.xrayService.SetToNeedRestart()
	}
	if restart || err == nil {
		notifyClientsChanged()
	}
	if err != nil {
		c.JSON(409, gin.H{"success": false, "msg": "Check client state before retrying"})
		return
	}
	jsonObj(c, gin.H{"email": email}, nil)
}
