package xray

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

type Site struct {
	WebsiteID uint   `json:"websiteID"`
	SSL       bool   `json:"ssl"`
	ID        uint   `json:"id"`
	Domain    string `json:"domain"`
	Port      int    `json:"port"`
}
type Website struct {
	ID            uint   `json:"id"`
	PrimaryDomain string `json:"primaryDomain"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	Protocol      string `json:"protocol"`
	HttpConfig    string `json:"httpConfig"`
	WebsiteSSLID  uint   `json:"certID"`
}
type Certificate struct {
	Names       []string `json:"names"`
	Fingerprint string   `json:"fingerprint"`
	Start       int64    `json:"start"`
	ID          uint     `json:"id"`
	Domain      string   `json:"domain"`
	Until       int64    `json:"until"`
}
type Inventory struct {
	Websites     []Website     `json:"websites"`
	HTTPPort     int           `json:"httpPort"`
	HTTPSPort    int           `json:"httpsPort"`
	Sites        []Site        `json:"sites"`
	Certificates []Certificate `json:"certificates"`
}
type Service struct {
	Dir         string
	PanelPort   int
	Inventory   func() (Inventory, error)
	Certificate func(uint) ([]byte, []byte, error)
	run         command
	testInput   func(context.Context, []byte, ...string) ([]byte, error)
}
type Request struct {
	Kind     string          `json:"kind,omitempty"`
	Snapshot string          `json:"snapshot"`
	Draft    string          `json:"draft"`
	Binding  Binding         `json:"binding"`
	Edit     Edit            `json:"edit"`
	Generate GenerateRequest `json:"generate"`
	Link     Link            `json:"link"`
	Revision string          `json:"revision"`
}
type page struct {
	NewEntry       string       `json:"newEntry,omitempty"`
	Recovery       bool         `json:"recovery"`
	Report         *report      `json:"report,omitempty"`
	Protocols      []Protocol   `json:"protocols"`
	Defaults       nodeDefaults `json:"defaults"`
	InventoryError bool         `json:"inventoryError"`
	Containers     []Container  `json:"containers"`
	Warning        string       `json:"warning"`
	LinkWarning    string       `json:"linkWarning"`
	Binding        Binding      `json:"binding"`
	Workspace      *Workspace   `json:"workspace,omitempty"`
	Active         *Active      `json:"active,omitempty"`
	Inventory      Inventory    `json:"inventory"`
}
type settings struct {
	Binding Binding
	Active  *Active
}

var mutation sync.Mutex

func settingsFile(folder string) (*os.Root, settings, error) {
	var cfg settings
	if err := os.Mkdir(folder, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, cfg, errFile
	}
	state, err := directory(folder)
	if err != nil {
		return nil, cfg, err
	}
	st, err := state.Stat(".")
	if err != nil || st.Mode().Perm()&0077 != 0 {
		state.Close()
		return nil, cfg, errors.New("请将面板的 xray 数据目录权限设为 0700。")
	}
	raw, _, err := read(state, "binding.json")
	if errors.Is(err, fs.ErrNotExist) {
		return state, cfg, nil
	}
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		state.Close()
		return nil, cfg, errors.New("无法读取 Xray 关联记录，请检查面板数据目录。")
	}
	return state, cfg, nil
}
func persist(state *os.Root, cfg settings) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return errFile
	}
	return write(state, "binding.json", b, private, false)
}
func (s Service) overview(ctx context.Context, state *os.Root, cfg settings) page {
	p := page{Recovery: pendingWeb(state), Protocols: protocols, Defaults: defaults, Binding: cfg.Binding, Active: cfg.Active, Containers: []Container{}}
	var err error
	p.Inventory, err = s.Inventory()
	if err != nil {
		p.InventoryError = true
		p.Warning = "暂时无法读取网站及证书，请检查本机 Agent。"
	}
	list, err := s.containers(ctx, "")
	if err != nil {
		p.Warning = err.Error()
		return p
	}
	p.Containers = list
	if cfg.Binding.ID == "" {
		return p
	}
	for _, c := range list {
		if c.ID != cfg.Binding.ID || c.Kind != "xray" {
			continue
		}
		w, err := workspace(c, cfg.Binding, state)
		if err != nil {
			p.Warning = err.Error()
		} else {
			p.Workspace = &w
			status := s.diagnose(ctx, w)
			p.Report = &status
			if entry := pendingEntry(state, w, status); entry != nil {
				p.NewEntry = entry.File
			}
			p.LinkWarning = p.linkWarning()
		}
		return p
	}
	p.Warning = "已关联的容器不存在或已重建，请重新选择容器和挂载路径。"
	return p
}

func (p page) linkWarning() string {
	a := p.Active
	if a == nil || p.Workspace == nil || a.Token != p.Workspace.Token {
		return ""
	}
	if a.Handoff {
		return "已交还 443 预留，原有回落仍保留。请确认原站恢复，再解除联动。"
	}
	if a.Prepared {
		return "已验证本机回落。请完成 443 交接，保存同一份入口文件并重新预览。"
	}
	if p.Workspace.container.State != "running" {
		return "已关联的 Xray 容器未运行。"
	}
	if !slices.ContainsFunc(p.Containers, func(c Container) bool {
		return c.Kind == "openresty" && c.ID == a.WebID && c.State == "running"
	}) {
		return "原 OpenResty 容器已停止或重建，请核对挂载并重新预览。"
	}
	if len(a.Hosts) > 0 || len(a.Suspended) > 0 {
		return p.hostWarning()
	}
	if a.SiteID != 0 && !slices.ContainsFunc(p.Inventory.Sites, func(site Site) bool {
		return site.ID == a.SiteID && site.Port == a.Origin && strings.EqualFold(site.Domain, a.Domain)
	}) {
		return "原 HTTP 网站已停止或绑定发生变化，请核对网站来源。"
	}
	if a.Until <= time.Now().UnixMilli() {
		return "已应用的业务证书已过期，请选择有效证书并重新应用。"
	}
	index := slices.IndexFunc(p.Inventory.Certificates, func(c Certificate) bool { return c.ID == a.CertID })
	if index == -1 {
		return "无法找到原业务证书，请检查证书列表。"
	}
	if delta := p.Inventory.Certificates[index].Until - a.Until; delta > 60000 || delta < -60000 {
		return "面板内的证书有效期已有变化，请重新预览并应用证书副本。"
	}
	v, x, err := p.Workspace.sources(a.Link)
	if err != nil || a.SourceHash != sourceHash(v, x) {
		return "联动使用的文件已变更或无法读取，请核对入站并重新预览。"
	}
	return ""
}

// A Compose recreation changes only the container ID. Validate both ends
// of the old mount from the persisted token before accepting a replacement.
// The current web revision still identifies files on disk and must not change.
func (s Service) reassociate(ctx context.Context, cfg settings, w Workspace, revision string) error {
	a := cfg.Active
	if a == nil || a.Revision == "" || revision != a.Revision || cfg.Binding.ID == w.ID ||
		cfg.Binding.Path != w.Path || a.Token != mountToken(cfg.Binding.ID, w.Path, w.HostPath) || w.container.Network != "host" {
		return errors.New("已有联动。仅可重新关联使用原宿主机路径、容器路径和 host 网络的重建容器。")
	}
	all, err := s.containers(ctx, "")
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(c Container) bool { return c.ID == cfg.Binding.ID }) ||
		!slices.ContainsFunc(all, func(c Container) bool { return c.ID == w.ID && c.Kind == "xray" }) {
		return errors.New("原容器仍存在或新容器已变化，请核对关联。")
	}
	if !a.Prepared && !a.Handoff {
		if a.Vision != "" {
			link := a.Link
			link.Token = w.Token
			v, x, err := w.sources(link)
			if err != nil || sourceHash(v, x) != a.SourceHash {
				return errChanged
			}
		} else {
			r := w.scan()
			if _, err := r.find(a.Entry, "entry"); err != nil || len(r.Errors) != 0 || a.EntryHash != r.files[a.Entry.File] || a.SourceHash != selectedHash(a.Link, r) {
				return errors.New("联动入站已改变，无法直接沿用原关联。请恢复原文件或先完成联动交接。")
			}
		}
	}
	a.Token = w.Token
	a.Verified, a.Checks = 0, nil
	return nil
}

func (s Service) Handle(ctx context.Context, op string, r Request) (any, error) {
	if op == "inventory" {
		return s.Inventory()
	}
	if op == "keygen" || op == "generate" && r.Kind != "" && r.Generate.Protocol == "" {
		return keygen(r.Kind)
	}
	if op == "generate" {
		return Generate(r.Generate, s.PanelPort)
	}
	if s.run == nil {
		s.run = docker
	}
	mutation.Lock()
	defer mutation.Unlock()
	state, cfg, err := settingsFile(path.Clean(s.Dir))
	if err != nil {
		return nil, err
	}
	defer state.Close()
	if op == "recover" {
		return nil, s.recoverWeb(ctx, state, cfg)
	}
	if pendingWeb(state) && op != "overview" && op != "read" && op != "inspect" && op != "files" {
		return nil, errors.New("上次联动操作中断，请先在联动页恢复。")
	}
	switch op {
	case "overview":
		return s.overview(ctx, state, cfg), nil
	case "unbind":
		if cfg.Active != nil {
			return nil, errors.New("请先解除 OpenResty 联动，再解除容器关联。")
		}
		if cfg.Binding.ID == "" || r.Binding != cfg.Binding {
			return nil, errChanged
		}
		return nil, persist(state, settings{})
	case "reviewRemoval", "handoff", "remove":
		return s.removal(ctx, state, cfg, r, op)
	case "bind", "inspect":
		c, err := s.container(ctx, r.Binding.ID, "xray")
		if err != nil {
			return nil, err
		}
		w, err := workspace(c, r.Binding, state)
		if err != nil {
			return nil, err
		}
		if op == "bind" {
			if r.Revision != w.Token {
				return nil, errChanged
			}
			if cfg.Active != nil && cfg.Active.Token != w.Token {
				if err := s.reassociate(ctx, cfg, w, r.Snapshot); err != nil {
					return nil, err
				}
			}
			cfg.Binding = w.Binding
			if err = persist(state, cfg); err != nil {
				return nil, err
			}
		}
		return w, nil
	}
	c, err := s.container(ctx, cfg.Binding.ID, "xray")
	if err != nil {
		return nil, err
	}
	w, err := workspace(c, cfg.Binding, state)
	if err != nil {
		return nil, err
	}
	switch op {
	case "files":
		return w, nil
	case "check", "saveFragment":
		return s.fragment(ctx, state, w, r.Edit, op == "saveFragment")
	case "read", "restore", "save":
		return w.file(state, op, r.Edit)
	case "restart":
		return nil, s.restart(ctx, state, cfg, w, r)
	case "verify":
		if cfg.Active == nil || cfg.Active.Revision != r.Revision {
			return nil, errChanged
		}
		if err := s.verifyEntry(ctx, w, cfg.Active); err != nil {
			return nil, err
		}
		return cfg.Active.Checks, persist(state, cfg)
	case "preview", "prepare", "apply":
		return s.gateway(ctx, state, cfg, w, r, op)
	default:
		return nil, errors.New("未知操作。")
	}
}
