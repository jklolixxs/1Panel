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
	ID     uint   `json:"id"`
	Domain string `json:"domain"`
	Port   int    `json:"port"`
}
type Certificate struct {
	ID     uint   `json:"id"`
	Domain string `json:"domain"`
	Until  int64  `json:"until"`
}
type Inventory struct {
	Sites        []Site        `json:"sites"`
	Certificates []Certificate `json:"certificates"`
}
type Service struct {
	Dir         string
	PanelPort   int
	Inventory   func() (Inventory, error)
	Certificate func(uint) ([]byte, []byte, error)
	run         command
}
type Request struct {
	Binding  Binding         `json:"binding"`
	Edit     Edit            `json:"edit"`
	Generate GenerateRequest `json:"generate"`
	Link     Link            `json:"link"`
	Revision string          `json:"revision"`
}
type page struct {
	Containers  []Container `json:"containers"`
	Warning     string      `json:"warning"`
	LinkWarning string      `json:"linkWarning"`
	Binding     Binding     `json:"binding"`
	Workspace   *Workspace  `json:"workspace,omitempty"`
	Active      *Active     `json:"active,omitempty"`
	Inventory   Inventory   `json:"inventory"`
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
	p := page{Binding: cfg.Binding, Active: cfg.Active, Containers: []Container{}}
	var err error
	p.Inventory, err = s.Inventory()
	if err != nil {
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
	if p.Workspace.container.State != "running" {
		return "已关联的 Xray 容器未运行。"
	}
	if !slices.ContainsFunc(p.Containers, func(c Container) bool {
		return c.Kind == "openresty" && c.ID == a.WebID && c.State == "running"
	}) {
		return "原 OpenResty 容器已停止或重建，请核对挂载并重新预览。"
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

func (s Service) Handle(ctx context.Context, op string, r Request) (any, error) {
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
	case "remove":
		return nil, s.remove(ctx, state, cfg, r.Revision)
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
	case "read", "restore", "save":
		return w.file(state, op, r.Edit)
	case "restart":
		if r.Revision != w.Token {
			return nil, errChanged
		}
		if _, err = s.run(ctx, "restart", c.ID); err != nil {
			return nil, errors.New("容器重启失败，请检查 Docker 日志。")
		}
		for i := 0; i < 2; i++ {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second):
			}
			status, err := s.container(ctx, c.ID, "xray")
			if err != nil || status.State != "running" {
				return nil, errors.New("Xray 未保持运行，请检查容器日志，需要时恢复上一版文件。")
			}
		}
		return nil, nil
	case "preview", "apply":
		return s.gateway(ctx, state, cfg, w, r, op == "apply")
	default:
		return nil, errors.New("未知操作。")
	}
}
