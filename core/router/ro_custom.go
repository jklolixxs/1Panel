package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/custom/edge"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/init/session/psession"
	"github.com/1Panel-dev/1Panel/core/middleware"
	"github.com/gin-gonic/gin"
)

type CustomRouter struct{ confirm edge.Confirmations }

func (r *CustomRouter) InitRouter(parent *gin.RouterGroup) {
	g := parent.Group("custom").Use(middleware.SessionAuth(), middleware.PasswordExpired(), customAdmin)
	personalRoutes(g)
	g.GET("/edge", r.overview)
	g.POST("/edge/preview", r.action)
	g.POST("/edge/apply", r.action)
}
func customAdmin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// SessionAuth also supports external API keys. These operations deliberately
	// require an interactive session on the local community panel.
	user, err := global.SESSION.Get(c)
	node := c.GetHeader("CurrentNode")
	if err != nil || user.ID != psession.SuperAdminSessionUserID || user.Role != "ADMIN" || c.GetBool("API_AUTH") ||
		(node != "" && node != "local") || c.Request.TLS == nil || (c.Request.Method != "GET" &&
		!global.SESSION.CheckCSRFToken(c, c.GetHeader(constant.CSRFHeaderName))) {
		c.AbortWithStatusJSON(http.StatusForbidden, dto.Response{Code: 403, Message: "请使用本机管理员登录。"})
		return
	}
	c.Next()
}
func failCustom(c *gin.Context, err error) {
	c.AbortWithStatusJSON(http.StatusOK, dto.Response{Code: 422, Message: err.Error()})
}
func decodeCustom(c *gin.Context, value any) error {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10))
	d.DisallowUnknownFields()
	if e := d.Decode(value); e != nil || d.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求格式或大小不符合要求。")
	}
	return nil
}
func inventory() (edge.Inventory, error) {
	inv := edge.Inventory{Reserved: make(map[int]string), Websites: []edge.Website{}, Certificates: []edge.Certificate{}}
	port, err := strconv.Atoi(global.CONF.Conn.Port)
	if err != nil {
		return inv, errors.New("无法确定当前管理端口。")
	}
	inv.Reserved[port] = "面板"
	inv.Domain, err = repo.NewISettingRepo().GetValueByKey("BindDomain")
	if err != nil {
		return inv, errors.New("无法检查管理域名。")
	}
	db := global.AgentDB
	var certs []model.WebsiteSSL
	if db.Select("id, primary_domain, domains, expire_date").Where("pem <> '' AND private_key <> ''").Order("id DESC").Find(&certs).Error != nil {
		return inv, errors.New("无法读取本机证书列表，请检查 Agent。")
	}
	for _, c := range certs {
		inv.Certificates = append(inv.Certificates, edge.Certificate{ID: edge.ID(c.ID), Name: strings.Trim(c.PrimaryDomain+","+c.Domains, ","), Until: c.ExpireDate.UnixMilli()})
	}
	var rows []struct {
		ID       uint
		Domain   string
		Port     int
		Protocol string
		Status   string
		Type     string
		SSL      bool
	}
	if db.Table("website_domains AS d").Select("w.id, d.domain, d.port, w.protocol, w.status, w.type, d.ssl").Joins("JOIN websites AS w ON w.id=d.website_id").Order("w.id,d.id").Scan(&rows).Error != nil {
		return inv, errors.New("无法读取本机网站列表，请检查 Agent。")
	}
	for _, row := range rows {
		inv.Reserved[row.Port] = "网站 " + row.Domain
		if row.Protocol == "HTTPS" && !row.SSL && row.Port == 80 {
			inv.Reserved[443] = "HTTPS 网站 " + row.Domain
		}
		if row.Protocol == "HTTP" && !row.SSL && row.Status == "Running" && (row.Type == "static" || row.Type == "proxy") && (row.Port == 80 || row.Port >= 1024) {
			inv.Websites = append(inv.Websites, edge.Website{ID: edge.ID(row.ID), Domain: row.Domain, Port: row.Port})
		}
	}
	return inv, nil
}
func edgeCert(id string) (*edge.Pair, error) {
	n, err := strconv.ParseUint(id, 16, 32)
	if err != nil || n == 0 || id != edge.ID(uint(n)) {
		return nil, errors.New("请选择面板内的业务证书。")
	}
	row, err := repo.NewIAgentRepo().GetWebsiteSSL(repo.WithByID(uint(n)))
	if err != nil || row.Pem == "" || row.PrivateKey == "" {
		return nil, errors.New("证书不存在或尚未签发。")
	}
	return &edge.Pair{Chain: row.Pem, Key: row.PrivateKey}, nil
}

func edgeRead(ctx context.Context, op string, value any) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return edge.Call(ctx, op, struct{}{}, value)
}
func (r *CustomRouter) overview(c *gin.Context) {
	checks := []gin.H{}
	for _, dep := range [][2]string{
		{"OpenResty", "/usr/local/openresty/nginx/sbin/nginx"},
		{"Xray", "/usr/local/bin/xray"},
		{"Node.js", "/usr/local/lib/1panel-edge-runtime/bin/node"},
		{"联动管理器", "/usr/local/lib/1panel-custom/edge/serve.mjs"},
	} {
		info, err := os.Stat(dep[1])
		checks = append(checks, gin.H{"name": dep[0], "path": dep[1], "ready": err == nil && info.Mode().IsRegular() && (strings.HasSuffix(dep[1], ".mjs") || info.Mode()&0111 != 0)})
	}
	enabled := edge.Enabled()
	result := gin.H{"enabled": enabled, "checks": checks}
	if !enabled {
		helper.SuccessWithData(c, result)
		return
	}
	var config edge.History
	var status, logs gin.H
	for _, step := range []struct {
		op string
		v  any
	}{{"status", &status}, {"config", &config}, {"logs", &logs}} {
		if err := edgeRead(c.Request.Context(), step.op, step.v); err != nil {
			result["error"] = err.Error()
			helper.SuccessWithData(c, result)
			return
		}
	}
	result["status"] = status
	result["history"] = config
	result["events"] = logs["rows"]
	inv, err := inventory()
	result["inventory"] = inv
	if err != nil {
		result["warning"] = err.Error()
	}
	if config.Active != nil && err == nil {
		if _, err := inv.Bind(config.Active.Config.Public); err != nil {
			result["warning"] = err.Error()
		}
	}
	helper.SuccessWithData(c, result)
}
func (r *CustomRouter) action(c *gin.Context) {
	var req edge.Request
	if err := decodeCustom(c, &req); err != nil {
		failCustom(c, err)
		return
	}
	preview := strings.HasSuffix(c.FullPath(), "/preview")
	if !edge.Enabled() || preview != (req.Ticket == "") {
		failCustom(c, errors.New("请先授权并校验操作。"))
		return
	}
	var h edge.History
	if err := edgeRead(c.Request.Context(), "config", &h); err != nil {
		failCustom(c, err)
		return
	}
	var inv edge.Inventory
	var err error
	if req.Action != "stop" {
		inv, err = inventory()
		if err != nil {
			failCustom(c, err)
			return
		}
	}
	plan, err := edge.Prepare(req, h, inv, edgeCert)
	if err != nil {
		failCustom(c, err)
		return
	}
	if preview && req.Action == "apply" {
		var valid struct{ Valid bool }
		if err = edge.Call(c.Request.Context(), "validate", plan.Input, &valid); err != nil {
			failCustom(c, err)
			return
		}
		if !valid.Valid {
			failCustom(c, fmt.Errorf("配置校验未通过。"))
			return
		}
	}
	sid, _ := c.Cookie(constant.SessionName)
	if err = r.confirm.Check(sid, req, &plan, time.Now()); err != nil {
		failCustom(c, err)
		return
	}
	if preview {
		helper.SuccessWithData(c, plan)
		return
	}
	var result struct {
		Revision string `json:"revision"`
	}
	if err = edge.Call(c.Request.Context(), plan.Action, plan.Input, &result); err != nil {
		failCustom(c, err)
		return
	}
	helper.SuccessWithData(c, result)
}
