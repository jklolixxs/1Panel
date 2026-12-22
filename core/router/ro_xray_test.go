package router

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
func TestXrayInventory(t *testing.T) {
	old := global.AgentDB
	t.Cleanup(func() { global.AgentDB = old })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	handle.SetMaxOpenConns(1)
	global.AgentDB = db
	for _, stmt := range []string{
		"CREATE TABLE websites(id INTEGER PRIMARY KEY,primary_domain TEXT,type TEXT,status TEXT,protocol TEXT,http_config TEXT,website_ssl_id INTEGER)",
		"CREATE TABLE website_domains(id INTEGER PRIMARY KEY,website_id INTEGER, domain TEXT, port INTEGER, ssl BOOLEAN)",
		"CREATE TABLE website_ssls(id INTEGER PRIMARY KEY,primary_domain TEXT, domains TEXT,expire_date DATETIME,pem TEXT,private_key TEXT)",
		"CREATE TABLE apps(id INTEGER PRIMARY KEY,key TEXT)",
		"CREATE TABLE app_installs(id INTEGER PRIMARY KEY,app_id INTEGER,http_port INTEGER,https_port INTEGER)",
		"INSERT INTO websites VALUES(8,'site.test','runtime','Running','HTTPS','HTTPAlso',54),(9,'stopped.test','deployment','Stopped','HTTP','',0),(10,'proxy.test','proxy','Running','HTTP','',0)",
		"INSERT INTO website_domains VALUES(108,8,'site.test',8080,0),(109,8,'site.test',8443,1),(110,8,'alias.test',8080,0),(120,9,'stopped.test',8080,0)",
		"INSERT INTO apps VALUES(1,'openresty')",
		"INSERT INTO app_installs VALUES(1,1,8080,8443)",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"site.test", "alias.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	chain := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := db.Exec("INSERT INTO website_ssls VALUES(54,'site.test','',null,?,?)", string(chain), "never-expose-key").Error; err != nil {
		t.Fatal(err)
	}
	inv, err := xrayInventory()
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Websites) != 3 || len(inv.Sites) != 4 || len(inv.Certificates) != 1 || inv.HTTPPort != 8080 || inv.HTTPSPort != 8443 {
		t.Fatalf("inventory counts or ports: %+v", inv)
	}
	a := inv.Websites[0]
	if a.WebsiteSSLID != 54 || a.ID != 8 || a.HttpConfig != "HTTPAlso" || inv.Websites[1].Status != "Stopped" || inv.Sites[2].WebsiteID != 8 || !inv.Sites[2].SSL || inv.Sites[2].ID != 109 || len(inv.Certificates[0].Names) != 2 {
		t.Fatalf("IDs and aliases: %+v", inv)
	}
	data, _ := json.Marshal(inv)
	if strings.Contains(string(data), "never-expose-key") || strings.Contains(string(data), "CERTIFICATE") {
		t.Fatal("sensitive data exposed")
	}
	if err := db.Exec("DROP TABLE website_domains").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := xrayInventory(); err == nil {
		t.Fatal("partial inventory treated as removal")
	}
	global.AgentDB = nil
	if _, err := xrayInventory(); err == nil {
		t.Fatal("lost Agent not reported")
	}
}
