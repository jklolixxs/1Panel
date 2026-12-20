// SPDX-License-Identifier: GPL-3.0-only
package ops

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"gorm.io/gorm"
)

type Local struct {
	Root               string
	Core, Agent, Tasks *gorm.DB
}

func (local Local) Store() string { return filepath.Join(local.Root, "personal") }
func (local Local) Websites(ctx context.Context) (string, []Site, error) {
	db := local.Agent.WithContext(ctx)
	sites := []Site{}
	var dir string
	if db.Table("settings").Where("key = ?", "WEBSITE_DIR").Pluck("value", &dir).Error != nil {
		return "", nil, errors.New("无法获取网站目录")
	}
	if dir == "" {
		dir = filepath.Join(local.Root, "www")
	}
	err := db.Table("websites AS w").Select(`w.id, w.primary_domain AS domain, w.alias, w.status, w.type, w.protocol, w.access_log,
 coalesce((select d.port from website_domains d where d.website_id=w.id and d.domain=w.primary_domain
 and coalesce(d.ssl,0)=0 order by d.port limit 1),0) AS port`).Where("w.type not in ?", []string{"stream", "tcp", "udp"}).Order("w.id").Limit(501).Scan(&sites).Error
	if err != nil {
		return "", nil, errors.New("无法读取 Agent 网站清单")
	}
	if len(sites) > 500 {
		return "", nil, errors.New("单机版暂支持最多 500 个站点")
	}
	return dir, sites, nil
}
func (local Local) Site(ctx context.Context, id uint) (string, Site, error) {
	root, sites, err := local.Websites(ctx)
	if err != nil {
		return "", Site{}, err
	}
	for _, s := range sites {
		if s.ID == id {
			return root, s, nil
		}
	}
	return "", Site{}, errors.New("找不到对应站点")
}

type Probe struct {
	Code int   `json:"code"`
	MS   int64 `json:"ms"`
	At   int64 `json:"at"`
}

func ProbeSite(ctx context.Context, s Site, management int) (Probe, error) {
	if s.Status != "Running" || s.Protocol != "HTTP" || (s.Type != "static" && s.Type != "proxy") || s.Port == management ||
		(s.Port != 80 && (s.Port < 1024 || s.Port > 65535)) || !aliasPattern.MatchString(s.Domain) {
		return Probe{}, errors.New("仅支持已运行且有独立 HTTP 虚拟主机的静态站或反向代理站")
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "HEAD", "http://127.0.0.1:"+strconv.Itoa(s.Port)+"/", nil)
	if err != nil {
		return Probe{}, err
	}
	req.Host = s.Domain
	req.Header.Set("User-Agent", "Personal-1Panel-Health")
	started := time.Now()
	resp, err := client.Do(req)
	p := Probe{At: started.UnixMilli(), MS: time.Since(started).Milliseconds()}
	if err == nil {
		resp.Body.Close()
		p.Code = resp.StatusCode
	}
	return p, nil
}

type Metrics struct {
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Disk   float64 `json:"disk"`
	Uptime uint64  `json:"uptime"`
	Free   uint64  `json:"free"`
}

func Current(ctx context.Context) Metrics {
	m := Metrics{CPU: -1, Memory: -1, Disk: -1}
	if value, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		m.Memory = value.UsedPercent
	}
	if value, err := disk.UsageWithContext(ctx, "/"); err == nil {
		m.Disk = value.UsedPercent
		m.Free = value.Free
	}
	m.Uptime, _ = host.UptimeWithContext(ctx)
	if values, err := cpu.PercentWithContext(ctx, 180*time.Millisecond, false); err == nil && len(values) > 0 {
		m.CPU = values[0]
	}
	return m
}

type Counters struct {
	Total  int64 `json:"total"`
	Failed int64 `json:"failed"`
}
type Certificate struct {
	Domain  string `json:"domain"`
	Expires int64  `json:"expires"`
}
type Usage struct {
	Samples    int     `json:"samples"`
	AvgCPU     float64 `json:"avgCpu"`
	PeakCPU    float64 `json:"peakCpu"`
	AvgMemory  float64 `json:"avgMemory"`
	PeakMemory float64 `json:"peakMemory"`
}
type Report struct {
	Traffic      LogSummary    `json:"traffic"`
	Current      Metrics       `json:"current"`
	Usage        Usage         `json:"usage"`
	Accounts     Counters      `json:"accounts"`
	Operations   Counters      `json:"operations"`
	Backups      Counters      `json:"backups"`
	Tasks        Counters      `json:"tasks"`
	Certificates []Certificate `json:"certificates"`
	Apps         int64         `json:"apps"`
	Running      int64         `json:"running"`
	PanelExpiry  int64         `json:"panelExpiry"`
	Version      string        `json:"version"`
	Warnings     []string      `json:"warnings"`
	Integrity    []GuardNotice `json:"integrity"`
}

func (local Local) history(ctx context.Context, start time.Time) (Usage, error) {
	var u Usage
	file := filepath.Join(local.Root, "db", "monitor.db")
	if _, err := os.Stat(file); err != nil {
		return u, err
	}
	path := url.URL{Scheme: "file", Path: filepath.ToSlash(file), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", path.String())
	if err != nil {
		return u, err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, `SELECT COUNT(*),coalesce(avg(cpu),0),coalesce(max(cpu),0),coalesce(avg(memory),0),coalesce(max(memory),0)
 FROM monitor_bases WHERE created_at>=?`, start).Scan(&u.Samples, &u.AvgCPU, &u.PeakCPU, &u.AvgMemory, &u.PeakMemory)
	return u, err
}

var reportLock sync.Mutex

func (local Local) Report(ctx context.Context, days int, version string) (Report, error) {
	var result Report
	if !reportLock.TryLock() {
		return result, errors.New("正在生成其他报表，请稍后刷新")
	}
	defer reportLock.Unlock()
	end := time.Now()
	dir, sites, e := local.Websites(ctx)
	if e != nil {
		return result, e
	}
	result.Traffic, e = Analyze(ctx, dir, sites, days, end)
	if e != nil {
		return result, e
	}
	start := time.UnixMilli(result.Traffic.Start)
	result.Warnings = []string{}
	result.Certificates = []Certificate{}
	result.Version = version
	result.Current = Current(ctx)
	result.Integrity = local.Notices(sites)
	warn := func(msg string) { result.Warnings = append(result.Warnings, msg) }
	if result.Usage, e = local.history(ctx, start); e != nil {
		warn("无法读取主机监控样本")
	}
	count := func(db *gorm.DB, table, title string, out *Counters) {
		if db.WithContext(ctx).Table(table).Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN lower(status) IN ('failed','error','fail') THEN 1 ELSE 0 END),0) AS failed").Where("created_at>=? AND created_at<?", start, end).Scan(out).Error != nil {
			out.Total = -1
			out.Failed = -1
			warn(title + "未能读取")
		}
	}
	count(local.Core, "login_logs", "登录记录", &result.Accounts)
	count(local.Core, "operation_logs", "操作记录", &result.Operations)
	count(local.Tasks, "tasks", "任务记录", &result.Tasks)
	count(local.Agent, "backup_records", "备份记录", &result.Backups)
	db := local.Agent.WithContext(ctx)
	if db.Table("app_installs").Count(&result.Apps).Error != nil || db.Table("app_installs").Where("status = ?", "Running").Count(&result.Running).Error != nil {
		warn("无法读取应用状态")
		result.Apps = -1
	}
	var certs []struct {
		PrimaryDomain string
		ExpireDate    time.Time
	}
	if db.Table("website_ssls").Select("primary_domain,expire_date").Where("pem <> ''").Order("expire_date").Scan(&certs).Error != nil {
		warn("无法读取业务证书")
	}
	for _, c := range certs {
		if !c.ExpireDate.IsZero() {
			result.Certificates = append(result.Certificates, Certificate{strings.Split(c.PrimaryDomain, ",")[0], c.ExpireDate.UnixMilli()})
		}
	}
	if b, e := os.ReadFile(filepath.Join(local.Root, "secret", "server.crt")); e == nil {
		if block, _ := pem.Decode(b); block != nil {
			if c, err := x509.ParseCertificate(block.Bytes); err == nil {
				result.PanelExpiry = c.NotAfter.UnixMilli()
			}
		}
	}
	return result, ctx.Err()
}
