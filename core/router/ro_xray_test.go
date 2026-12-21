package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/init/session/psession"
	"github.com/gin-gonic/gin"
)

func TestXrayAdmin(t *testing.T) {
	old := global.SESSION
	defer func() { global.SESSION = old }()
	global.SESSION = psession.NewPSession("")
	rr := httptest.NewRecorder()
	login, _ := gin.CreateTestContext(rr)
	login.Request = httptest.NewRequest(http.MethodPost, "/login", nil)
	user := psession.SessionUser{ID: psession.SuperAdminSessionUserID, Role: "ADMIN", Name: "local"}
	if err := global.SESSION.Set(login, user, false, 120); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"local-http", "local-https", "remote", "api-key", "missing-session", "csrf"} {
		t.Run(scenario, func(t *testing.T) {
			request := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(request)
			scheme := "http"
			if scenario == "local-https" {
				scheme = "https"
			}
			c.Request = httptest.NewRequest(http.MethodPost, scheme+"://localhost/api/v2/core/xray/save", nil)
			if scenario != "missing-session" {
				for _, cookie := range rr.Result().Cookies() {
					c.Request.AddCookie(cookie)
					if scenario != "csrf" && cookie.Name == constant.CSRFTokenName {
						c.Request.Header.Set(constant.CSRFHeaderName, cookie.Value)
					}
				}
			}
			if scenario == "remote" {
				c.Request.Header.Set("CurrentNode", "other")
			}
			if scenario == "api-key" {
				c.Set("API_AUTH", true)
			}
			xrayAdmin(c)
			if c.IsAborted() == (scenario == "local-http" || scenario == "local-https") || request.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("authorization/cache mismatch")
			}
		})
	}
}
