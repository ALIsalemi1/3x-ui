package controller

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

func TestSalesIsolation(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "sales.db"))
	db := database.GetDB()
	u := model.User{Username: "store", Role: "reseller", AllowedInboundsMode: "select", AllowedInboundIds: []int{501}}
	ib := model.Inbound{Id: 501, Enable: true, Remark: "Germany", Port: 20345, Tag: "sales-1", Protocol: model.VLESS, Settings: `{"clients":[],"decryption":"none"}`, StreamSettings: "{}", Sniffing: "{}"}
	for _, v := range []any{&u, &ib, &model.ClientRecord{Email: "other", OwnerId: 999, SubID: "other-sub"}} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := gin.New()
	registerSales(r.Group("/sales"))
	r.POST("/issue/:action", func(c *gin.Context) { session.SetAPIAuthUser(c, &u); salesManage(c) })
	r.POST("/access/:id", salesAccess)
	r.POST("/panel/api/inbounds/update/1", (&APIController{}).checkAPIAuth, func(c *gin.Context) { t.Error("panel auth accepted sales token") })
	request := func(method, path, token, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	issue := func(action string) string {
		var result struct{ Obj struct{ Token string } }
		if json.Unmarshal([]byte(request("POST", "/issue/"+action, "", "", 200)), &result) != nil || result.Obj.Token == "" {
			t.Fatal("missing token")
		}
		return result.Obj.Token
	}
	first := issue("issue")
	request("POST", "/issue/issue", "", "", 409)
	request("GET", "/sales/me", first, "", 200)
	tok := issue("rotate")
	request("GET", "/sales/me", first, "", 401)
	request("POST", "/panel/api/inbounds/update/1", tok, "", 401)
	request("POST", "/sales/inbounds/update/1", tok, "", 404)
	request("GET", "/sales/clients/other", tok, "", 403)
	request("GET", "/sales/subscriptions/other-sub", tok, "", 403)
	request("PATCH", "/sales/clients/other", tok, `{"enabled":false}`, 403)
	request("DELETE", "/sales/clients/other", tok, "", 403)
	request("POST", "/sales/clients", tok, `{"email":"new","services":[502]}`, 403)
	if !strings.Contains(request("GET", "/sales/services", tok, "", 200), "Germany") {
		t.Fatal("missing service")
	}
	body := `{"email":"order1","services":[501],"bytes":123456789,"ownerId":999}`
	request("POST", "/sales/clients", tok, body, 200)
	request("POST", "/sales/clients", tok, body, 409)
	request("PATCH", "/sales/clients/order1", tok, `{"bytes":234567890}`, 200)
	var rec model.ClientRecord
	if db.Where("email = ?", "order1").First(&rec).Error != nil || rec.OwnerId != u.Id || rec.TotalGB != 234567890 || rec.SubID == "" {
		t.Fatal("incorrect customer state")
	}
	request("GET", "/sales/clients/order1", tok, "", 200)
	request("DELETE", "/sales/clients/order1", tok, "", 200)
	request("POST", "/access/"+strconv.Itoa(u.Id), "", `{"blocked":true}`, 200)
	request("GET", "/sales/me", tok, "", 401)
	request("POST", "/issue/issue", "", "", 409)
	request("POST", "/access/"+strconv.Itoa(u.Id), "", `{"blocked":false}`, 200)
	request("GET", "/sales/me", tok, "", 401)
	tok = issue("issue")
	request("POST", "/issue/revoke", "", "", 200)
	request("GET", "/sales/me", tok, "", 401)
	tok = issue("issue")
	db.Model(&u).Update("login_epoch", -1)
	request("GET", "/sales/me", tok, "", 401)
}
