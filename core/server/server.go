package server

import (
	"context"
	"crypto/tls"
	"encoding/gob"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/service"
	"github.com/1Panel-dev/1Panel/core/init/auth"
	"github.com/1Panel-dev/1Panel/core/init/db"
	"github.com/1Panel-dev/1Panel/core/init/geo"
	"github.com/1Panel-dev/1Panel/core/init/log"
	"github.com/1Panel-dev/1Panel/core/init/migration"
	"github.com/1Panel-dev/1Panel/core/init/proxy"
	"github.com/gin-gonic/gin"

	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/i18n"
	"github.com/1Panel-dev/1Panel/core/init/cron"
	"github.com/1Panel-dev/1Panel/core/init/hook"
	"github.com/1Panel-dev/1Panel/core/init/router"
	"github.com/1Panel-dev/1Panel/core/init/session"
	"github.com/1Panel-dev/1Panel/core/init/session/psession"
	"github.com/1Panel-dev/1Panel/core/init/validator"
	"github.com/1Panel-dev/1Panel/core/init/viper"
	"github.com/1Panel-dev/1Panel/core/utils/re"
)

func Start() {
	processStartedAt := time.Now()
	re.Init()
	viper.Init()
	log.Init()
	db.Init()
	migration.Init()
	i18n.Init()
	validator.Init()
	geo.Init()
	gob.Register(psession.SessionUser{})
	cron.Init()
	session.Init()
	InitOthersBeforeHook()
	hook.Init()
	InitOthersAfterHook()
	service.SyncScriptLibraryOnStartup()

	proxy.Init()
	service.CloseTerminalSessions("all", "", "")

	rootRouter := router.Routers()

	if global.CONF.Base.Mode != "stable" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	global.IPTracker = auth.NewIPTracker()

	tcpItem := "tcp4"
	if global.CONF.Conn.Ipv6 == constant.StatusEnable {
		tcpItem = "tcp"
		global.CONF.Conn.BindAddress = fmt.Sprintf("[%s]", global.CONF.Conn.BindAddress)
	}
	server := &http.Server{
		Addr:              global.CONF.Conn.BindAddress + ":" + global.CONF.Conn.Port,
		Handler:           rootRouter,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       600 * time.Second,
		WriteTimeout:      600 * time.Second,
		IdleTimeout:       240 * time.Second,
	}
	ln, err := net.Listen(tcpItem, server.Addr)
	if err != nil {
		panic(err)
	}
	InitOthersAfterListen(processStartedAt)
	if err := service.NewMCPService().RecoverInterruptedInvocations(processStartedAt); err != nil {
		global.LOG.Errorf("MCP invocation audit recovery failed; runtime bridge is unavailable: %v", err)
	} else if err := router.StartMCPBridge(); err != nil {
		global.LOG.Errorf("MCP runtime bridge is unavailable: %v", err)
	}
	if err := service.NewMCPRuntimeService().RecoverInstallationTasks(processStartedAt); err != nil {
		global.LOG.Errorf("MCP installation task recovery failed: %v", err)
	}
	if runtime.GOOS == "linux" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := service.NewMCPRuntimeService().PrepareOnStartup(ctx); err != nil {
				global.LOG.Warnf("MCP Docker runtime preparation failed: %v", err)
			}
			websiteCtx, websiteCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer websiteCancel()
			if err := service.NewMCPRuntimeService().SyncWebsite(websiteCtx); err != nil {
				global.LOG.Warnf("MCP website proxy synchronization failed: %v", err)
			}
		}()
	}
	type tcpKeepAliveListener struct {
		*net.TCPListener
	}
	// Fail closed. Never launch a plaintext or mixed-mode listener.
	server.TLSConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return constant.CertStore.Load().(*tls.Certificate), nil
		},
	}
	global.LOG.Infof("listen at https://%s [%s]", server.Addr, tcpItem)
	if err := server.ServeTLS(tcpKeepAliveListener{ln.(*net.TCPListener)}, "", ""); err != nil {
		panic(err)
	}
}
