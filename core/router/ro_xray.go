package router

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/custom/xray"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/init/session/psession"
	"github.com/1Panel-dev/1Panel/core/middleware"
	"github.com/gin-gonic/gin"
)

type XrayRouter struct{}

func (*XrayRouter) InitRouter(parent *gin.RouterGroup) {
	g := parent.Group("xray").Use(middleware.SessionAuth(), middleware.PasswordExpired(), xrayAdmin)
	g.GET("", xrayAction("overview"))
	g.GET("/files", xrayAction("files"))
	for _, op := range []string{"inspect", "bind", "unbind", "read", "save", "restore", "restart", "generate", "check", "saveFragment", "inventory", "preview", "prepare", "apply", "verify", "reviewRemoval", "recover", "handoff", "remove"} {
		g.POST("/"+op, xrayAction(op))
	}
}

func xrayAdmin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, err := global.SESSION.Get(c)
	node := c.GetHeader("CurrentNode")
	if err != nil || user.ID != psession.SuperAdminSessionUserID || user.Role != "ADMIN" || c.GetBool("API_AUTH") ||
		(node != "" && node != "local") || global.CONF.Base.IsDemo ||
		(c.Request.Method != "GET" && !global.SESSION.CheckCSRFToken(c, c.GetHeader(constant.CSRFHeaderName))) {
		c.AbortWithStatusJSON(http.StatusForbidden, dto.Response{Code: 403, Message: "请使用本机管理员会话访问 Xray。"})
		return
	}
	c.Next()
}

func xrayService(port int) xray.Service {
	return xray.Service{Dir: filepath.Join(global.CONF.Base.InstallDir, "1panel", "xray"), PanelPort: port,
		Certificate: xrayCert, Inventory: xrayInventory}
}

func MaintainXraySites() {
	if global.CONF.Base.IsDemo || global.AgentDB == nil {
		return
	}
	port, err := strconv.Atoi(global.CONF.Conn.Port)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err = xrayService(port).Maintain(ctx); err != nil {
		global.LOG.Warnf("Xray 联动检查失败: %v", err)
	}
}

func xrayAction(op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		fail := func(msg string) { c.AbortWithStatusJSON(http.StatusOK, dto.Response{Code: 422, Message: msg}) }
		var req xray.Request
		if c.Request.Method == "POST" {
			d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20))
			d.DisallowUnknownFields()
			if d.Decode(&req) != nil || d.Decode(&struct{}{}) != io.EOF {
				if op == "generate" {
					fail("生成参数无效。旧版双入站请求已停用，请刷新页面后选择一个节点。")
				} else {
					fail("请求格式无效或配置文件过大。")
				}
				return
			}
		}
		port, err := strconv.Atoi(global.CONF.Conn.Port)
		if err != nil {
			fail("无法读取面板端口。")
			return
		}
		s := xrayService(port)
		data, err := s.Handle(c.Request.Context(), op, req)
		if err != nil {
			fail(err.Error())
			return
		}
		helper.SuccessWithData(c, data)
	}
}

func xrayCert(id uint) ([]byte, []byte, error) {
	if global.AgentDB == nil || id == 0 {
		return nil, nil, errors.New("请检查本机 Agent 并选择已签发的证书。")
	}
	ssl, err := repo.NewIAgentRepo().GetWebsiteSSL(repo.WithByID(id))
	if err != nil || ssl.ID != id {
		return nil, nil, errors.New("请选择面板内已签发的证书。")
	}
	return []byte(ssl.Pem), []byte(ssl.PrivateKey), nil
}

func xrayInventory() (xray.Inventory, error) {
	inv := xray.Inventory{HTTPPort: 80, HTTPSPort: 443, Websites: []xray.Website{}, Sites: []xray.Site{}, Certificates: []xray.Certificate{}}
	db := global.AgentDB
	if db == nil {
		return inv, errors.New("请先启动 Agent。")
	}
	var certs []model.WebsiteSSL
	if err := db.Select("id, primary_domain, domains, expire_date, pem").Where("pem <> '' AND private_key <> ''").Order("id DESC").Find(&certs).Error; err != nil {
		return inv, err
	}
	for _, cert := range certs {
		block, _ := pem.Decode([]byte(cert.Pem))
		if block == nil {
			continue
		}
		leaf, e := x509.ParseCertificate(block.Bytes)
		if e != nil {
			continue
		}
		digest := sha256.Sum256([]byte(cert.Pem))
		inv.Certificates = append(inv.Certificates, xray.Certificate{ID: cert.ID, Domain: cert.PrimaryDomain, Names: leaf.DNSNames, Start: leaf.NotBefore.UnixMilli(), Until: leaf.NotAfter.UnixMilli(), Fingerprint: hex.EncodeToString(digest[:])})
	}
	if err := db.Table("websites").Select("id, primary_domain, type, status, protocol, http_config, website_ssl_id").Order("id").Scan(&inv.Websites).Error; err != nil {
		return inv, err
	}
	if err := db.Table("website_domains").Select("id, website_id, domain, port, ssl").Order("website_id, domain, id").Scan(&inv.Sites).Error; err != nil {
		return inv, err
	}
	var ports struct{ HttpPort, HttpsPort int }
	if err := db.Table("app_installs AS i").Select("i.http_port,i.https_port").Joins("JOIN apps AS a ON a.id=i.app_id").Where("a.key = ?", "openresty").Limit(1).Scan(&ports).Error; err != nil {
		return inv, err
	}
	if ports.HttpPort > 0 {
		inv.HTTPPort = ports.HttpPort
	}
	if ports.HttpsPort > 0 {
		inv.HTTPSPort = ports.HttpsPort
	}
	return inv, nil
}
