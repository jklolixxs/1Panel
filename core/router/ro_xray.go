package router

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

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
	for _, op := range []string{"inspect", "bind", "unbind", "read", "save", "restore", "restart", "generate", "preview", "apply", "remove"} {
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

func xrayAction(op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		fail := func(msg string) { c.AbortWithStatusJSON(http.StatusOK, dto.Response{Code: 422, Message: msg}) }
		var req xray.Request
		if c.Request.Method == "POST" {
			d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20))
			d.DisallowUnknownFields()
			if d.Decode(&req) != nil || d.Decode(&struct{}{}) != io.EOF {
				fail("请求格式无效或配置文件过大。")
				return
			}
		}
		port, err := strconv.Atoi(global.CONF.Conn.Port)
		if err != nil {
			fail("无法读取面板端口。")
			return
		}
		s := xray.Service{Dir: filepath.Join(global.CONF.Base.InstallDir, "1panel", "xray"), PanelPort: port,
			Certificate: xrayCert, Inventory: xrayInventory}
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
	inv := xray.Inventory{Sites: []xray.Site{}, Certificates: []xray.Certificate{}}
	db := global.AgentDB
	if db == nil {
		return inv, errors.New("请先启动 Agent。")
	}
	var certs []model.WebsiteSSL
	if err := db.Select("id, primary_domain, domains, expire_date").Where("pem <> '' AND private_key <> ''").Order("id DESC").Find(&certs).Error; err != nil {
		return inv, err
	}
	for _, cert := range certs {
		inv.Certificates = append(inv.Certificates, xray.Certificate{ID: cert.ID, Domain: strings.Trim(cert.PrimaryDomain+","+cert.Domains, ","), Until: cert.ExpireDate.UnixMilli()})
	}
	err := db.Table("website_domains AS d").Select("d.id,d.domain,d.port").Joins("JOIN websites AS w ON w.id=d.website_id").
		Where("w.protocol='HTTP' AND w.status='Running' AND w.type IN ('static','proxy') AND (d.ssl=0 OR d.ssl IS NULL) AND (d.port=80 OR d.port>=1024)").
		Order("d.domain,d.port").Scan(&inv.Sites).Error
	return inv, err
}
