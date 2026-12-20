// SPDX-License-Identifier: GPL-3.0-only
package router

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/api/v2/helper"
	"github.com/1Panel-dev/1Panel/core/custom/ops"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/gin-gonic/gin"
)

func localOps() ops.Local {
	return ops.Local{Root: filepath.Join(global.CONF.Base.InstallDir, "1panel"), Core: global.DB, Agent: global.AgentDB, Tasks: global.TaskDB}
}
func personalRoutes(g gin.IRoutes) {
	localOps().StartChecks()
	g.GET("/report", personalReport)
	g.GET("/services", personalServices)
	g.GET("/peers", personalPeers)
	g.GET("/look", func(c *gin.Context) { helper.SuccessWithData(c, ops.LoadLook(global.CONF.Base.InstallDir)) })
	g.POST("/look", func(c *gin.Context) {
		var value ops.Appearance
		if err := decodeCustom(c, &value); err != nil {
			failCustom(c, err)
			return
		}
		if err := value.Save(global.CONF.Base.InstallDir); err != nil {
			failCustom(c, err)
			return
		}
		helper.SuccessWithData(c, value)
	})
	g.POST("/probe", func(c *gin.Context) {
		var p struct {
			Site uint `json:"site"`
		}
		if err := decodeCustom(c, &p); err != nil {
			failCustom(c, err)
			return
		}
		ctx := c.Request.Context()
		_, site, err := localOps().Site(ctx, p.Site)
		if err != nil {
			failCustom(c, err)
			return
		}
		port, e := strconv.Atoi(global.CONF.Conn.Port)
		if e != nil {
			failCustom(c, errors.New("无法确认面板端口"))
			return
		}
		result, err := ops.ProbeSite(ctx, site, port)
		if err != nil {
			failCustom(c, err)
			return
		}
		helper.SuccessWithData(c, result)
	})
	g.POST("/services", func(c *gin.Context) {
		var req ops.Request
		if err := decodeCustom(c, &req); err != nil {
			failCustom(c, err)
			return
		}
		result, err := ops.Service(c.Request.Context(), req)
		if err != nil {
			failCustom(c, err)
			return
		}
		helper.SuccessWithData(c, result)
	})
	g.POST("/guard", func(c *gin.Context) {
		var req ops.GuardRequest
		if err := decodeCustom(c, &req); err != nil {
			failCustom(c, err)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
		defer cancel()
		result, err := localOps().Guard(ctx, req)
		if err != nil {
			failCustom(c, err)
			return
		}
		helper.SuccessWithData(c, result)
	})
}
func personalReport(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "1"))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	result, err := localOps().Report(ctx, days, global.CONF.Base.Version)
	if err != nil {
		failCustom(c, err)
		return
	}
	helper.SuccessWithData(c, result)
}
func personalServices(c *gin.Context) {
	result := gin.H{"enabled": false}
	if _, err := os.Stat(ops.Socket); err == nil {
		x, err := ops.Service(c.Request.Context(), ops.Request{Op: "status"})
		if err != nil {
			failCustom(c, err)
			return
		}
		result["enabled"] = true
		result["data"] = x
	}
	helper.SuccessWithData(c, result)
}
func personalPeers(c *gin.Context) {
	x, err := ops.Service(c.Request.Context(), ops.Request{Op: "peers"})
	if err != nil {
		failCustom(c, err)
		return
	}
	helper.SuccessWithData(c, x)
}
