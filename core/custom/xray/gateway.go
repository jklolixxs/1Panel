package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const gatewayFile = "1panel-xray-link.conf"

type Mapping struct {
	FrontPort    int `json:"frontPort"`
	WebPort      int `json:"webPort"`
	ProxyVersion int `json:"proxyVersion"`
	// Version one persisted a single domain and one XHTTP port.
	Domain    string `json:"domain,omitempty"`
	XHTTPPort int    `json:"xhttpPort,omitempty"`
}
type HostBinding struct {
	Domain    string    `json:"domain"`
	WebsiteID uint      `json:"websiteID"`
	SiteID    uint      `json:"siteID"`
	CertID    uint      `json:"certID"`
	Routes    []nodeRef `json:"routes"`
}
type virtualHost struct {
	Domain      string `json:"domain"`
	Origin      int    `json:"origin"`
	HTTPS       bool   `json:"https"`
	Fingerprint string `json:"fingerprint"`
	ChainHash   string `json:"chainHash"`
	Until       int64  `json:"until"`
	Routes      []node `json:"routes"`
}
type Link struct {
	Entry   nodeRef       `json:"entry"`
	Domains []HostBinding `json:"domains"`
	// Kept for reading existing binding.json files only.
	Token   string `json:"token"`
	Vision  string `json:"vision"`
	XHTTP   string `json:"xhttp"`
	Domain  string `json:"domain"`
	WebID   string `json:"webID"`
	ConfDir string `json:"confDir"`
	CertID  uint   `json:"certID"`
	SiteID  uint   `json:"siteID"`
}
type Active struct {
	Link
	Probe       bool              `json:"probe,omitempty"`
	Hosts       []virtualHost     `json:"hosts,omitempty"`
	Listen      string            `json:"listen"`
	Names       []string          `json:"names"`
	Applied     int64             `json:"applied"`
	Suspended   []string          `json:"suspended,omitempty"`
	WebVersion  string            `json:"webVersion"`
	Upstream    string            `json:"upstream"`
	Mapping     Mapping           `json:"mapping"`
	Origin      int               `json:"origin"`
	HostDir     string            `json:"hostDir"`
	Fingerprint string            `json:"fingerprint"`
	Until       int64             `json:"until"`
	Revision    string            `json:"revision"`
	Handoff     bool              `json:"handoff,omitempty"`
	Prepared    bool              `json:"prepared,omitempty"`
	EntryHash   string            `json:"entryHash,omitempty"`
	Verified    int64             `json:"verified,omitempty"`
	Checks      []HostCheck       `json:"checks,omitempty"`
	ConfigHash  string            `json:"configHash"`
	SourceHash  string            `json:"sourceHash"`
	SourceFiles map[string]string `json:"sourceFiles,omitempty"`
}
type Preview struct {
	CanPrepare bool     `json:"canPrepare"`
	Affected   []string `json:"affected"`
	Warnings   []string `json:"warnings"`
	Active
	Config   string `json:"config"`
	Conflict string `json:"conflict,omitempty"`
}
type plan struct {
	Preview
	pairs []certPair
}

var (
	nginxPath  = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)
	webRelease = regexp.MustCompile(`(?:openresty|nginx)/((\d+)\.(\d+)\.(\d+)(?:\.\d+)?)`)
	errWeb     = errors.New("请选择运行中、使用 host 网络的 OpenResty 容器和已挂载的 conf.d 目录。")
	errOwner   = errors.New("联动文件已被外部修改或属于其他站点，请先核对文件。本次未覆盖。")
)

// Read the binary version, since a Docker tag can be local or unversioned.
func (s Service) version(ctx context.Context, web Container) (string, error) {
	for _, bin := range []string{"nginx", "openresty"} {
		data, err := s.run(ctx, "exec", web.ID, bin, "-v")
		if err == nil {
			if m := webRelease.FindSubmatch(data); len(m) > 1 {
				return string(m[1]), nil
			}
		}
	}
	return "", errors.New("无法识别 OpenResty 版本，请检查容器中的 nginx 或 openresty 命令。")
}

func atLeast(version string, minor, patch int) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 3 {
		return false
	}
	major, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	p, _ := strconv.Atoi(parts[2])
	return major > 1 || major == 1 && (m > minor || m == minor && p >= patch)
}

func webDirectory(web Container, p string) (*os.Root, string, error) {
	if web.Network != "host" || web.State != "running" || !nginxPath.MatchString(p) || path.Base(p) != "conf.d" {
		return nil, "", errWeb
	}
	_, _, host, err := web.resolve(p, false)
	if err != nil {
		return nil, "", errWeb
	}
	dir, err := directory(host)
	if err != nil {
		return nil, "", errWeb
	}
	return dir, host, nil
}

func (w Workspace) sources(l Link) ([]byte, []byte, error) {
	if l.Token != w.Token || !w.allowed(l.Vision) || !w.allowed(l.XHTTP) {
		return nil, nil, errChanged
	}
	dir, err := directory(w.folder())
	if err != nil {
		return nil, nil, err
	}
	defer dir.Close()
	v, _, err := read(dir, l.Vision)
	if err != nil {
		return nil, nil, errFile
	}
	x := v
	if l.XHTTP != l.Vision {
		x, _, err = read(dir, l.XHTTP)
		if err != nil {
			return nil, nil, errFile
		}
	}
	return v, x, nil
}

func sourceHash(v, x []byte) string { return hash([]byte(hash(v) + hash(x))) }

func (a Active) prefix() string { return ".1panel-xray-" + a.Revision[:24] }

func (s Service) gateway(ctx context.Context, state *os.Root, cfg settings, w Workspace, r Request, op string) (any, error) {
	apply := op == "apply"
	prepare := op == "prepare"
	web, err := s.container(ctx, r.Link.WebID, "openresty")
	if err != nil {
		return nil, err
	}
	dir, host, err := webDirectory(web, r.Link.ConfDir)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	old := cfg.Active
	if old != nil && (old.HostDir != host || old.ConfDir != r.Link.ConfDir) {
		return nil, errors.New("请先解除现有联动，再更换 OpenResty 挂载目录。")
	}
	version, err := s.version(ctx, web)
	if err != nil {
		return nil, err
	}
	inv, err := s.Inventory()
	if err != nil {
		return nil, errors.New("无法核实本机网站和证书。")
	}
	snapshot := w.scan()
	if r.Draft != "" {
		if apply {
			return nil, errors.New("草稿仅供预览。请先完成端口迁移并保存入口文件。")
		}
		nodes, e := parseNodes(draftName, []byte(r.Draft))
		if e != nil || len(nodes) != 1 || nodes[0].Role != "entry" || r.Link.Entry.File != draftName {
			return nil, errors.New("无效的 REALITY 草稿。")
		}
		if err := snapshot.add(nodes[0]); err != nil {
			return nil, err
		}
		snapshot.Nodes = append(snapshot.Nodes, nodes[0])
		snapshot.files[draftName] = hash([]byte(r.Draft))
	}
	p, err := s.plan(w, r.Link, host, version, inv, snapshot)
	if err != nil {
		return nil, err
	}
	if r.Draft != "" {
		p.Prepared = true
		p.finish()
	}
	if old != nil && old.Prepared && apply && old.EntryHash != p.EntryHash {
		return nil, errors.New("入口文件与准备回落时的草稿不一致，请核对文件或先取消准备。")
	}
	if _, err = owned(dir, old); err != nil {
		return nil, err
	}
	// Include the old generation in the confirmation, so a stale tab cannot
	// replace a different binding with a previously previewed configuration.
	check := p.Revision
	if old != nil {
		check = hash([]byte(check + old.Revision + strconv.FormatBool(old.Handoff)))
	}
	if old == nil || old.Mapping.WebPort != p.Mapping.WebPort {
		addr := fmt.Sprintf("127.0.0.1:%d", p.Mapping.WebPort)
		l, err := net.Listen("tcp4", addr)
		if err != nil {
			p.Conflict = addr + " 无法绑定，请检查端口占用。可先将 REALITY 目标改为空闲回环端口，保存后重新预览。确认 OpenResty 就绪后再重启 Xray。"
		} else {
			l.Close()
		}
	}
	p.CanPrepare = r.Draft != "" && old == nil
	snapshotHash, err := s.preflight(ctx, web, w, &p, inv)
	if err != nil {
		return nil, err
	}
	info, _ := json.Marshal([]any{p.CanPrepare, p.Affected, p.Warnings, p.Conflict, snapshot.Revision, inv.Websites, inv.Sites})
	check = hash([]byte(check + snapshotHash + hash(info)))
	if r.Draft != "" {
		p.Conflict += " 当前使用草稿，请先保存入口文件。"
	}
	if !apply && !prepare {
		return map[string]any{"preview": p.Preview, "confirmation": check}, nil
	}
	if check != r.Revision {
		return nil, errChanged
	}
	if old != nil && old.Revision == p.Revision && old.ConfigHash == p.ConfigHash {
		if old.Handoff && p.Conflict == "" && apply {
			old.Handoff = false
			return nil, persist(state, cfg)
		}
		return nil, errors.New("联动配置没有变化。")
	}
	if prepare && !p.CanPrepare {
		return nil, errors.New("仅首次迁移可使用已预览的 REALITY 草稿准备本机回落。")
	}
	if p.Conflict != "" && !prepare {
		return nil, errors.New(p.Conflict)
	}
	return nil, s.switchWeb(ctx, state, dir, web, cfg, &p)
}

func owned(dir *os.Root, active *Active) ([]byte, error) {
	data, _, err := read(dir, gatewayFile)
	if active == nil && errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if active == nil || len(active.Revision) != 64 || err != nil || hash(data) != active.ConfigHash {
		return nil, errOwner
	}
	return data, nil
}

func (s Service) switchWeb(ctx context.Context, state, dir *os.Root, web Container, cfg settings, next *plan) error {
	old := cfg.Active
	previous, err := owned(dir, old)
	if err != nil {
		return err
	}
	if old != nil && next != nil && sameRevision(old, &next.Active) {
		return errChanged
	}
	if err = journal(state, old, next, previous); err != nil {
		return err
	}
	retain := false
	defer func() {
		if !retain {
			state.Remove(recoveryFile)
		}
	}()
	if next == nil {
		if err = dir.Remove(gatewayFile); err != nil {
			return errFile
		}
		cfg.Active = nil
	} else {
		for i, pair := range next.pairs {
			base := next.certBase(i)
			if err = write(dir, base+".crt", pair.chain, private, true); err != nil {
				discardCertificates(dir, next.Active, i)
				return err
			}
			if err = write(dir, base+".key", pair.key, private, true); err != nil {
				dir.Remove(base + ".crt")
				discardCertificates(dir, next.Active, i)
				return err
			}
		}
		if err = write(dir, gatewayFile, []byte(next.Config), private, old == nil); err != nil {
			discardPair(dir, next.Active)
			return err
		}
		next.Applied = time.Now().UnixMilli()
		cfg.Active = &next.Active
	}
	// A client disconnect must not interrupt recovery after files are installed.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 55*time.Second)
	defer cancel()
	reloaded, err := s.reload(work, web, cfg.Active)
	if err == nil && next != nil {
		err = verifyLive(work, next.Active)
	}
	if err == nil {
		err = persist(state, cfg)
	}
	if err != nil {
		var rollback error
		if old == nil {
			rollback = dir.Remove(gatewayFile)
		} else {
			rollback = write(dir, gatewayFile, previous, private, false)
		}
		if rollback == nil && reloaded {
			undo, done := context.WithTimeout(context.Background(), 35*time.Second)
			defer done()
			_, rollback = s.reload(undo, web, old)
			if rollback == nil && old != nil && len(old.Hosts) > 0 {
				rollback = verifyLive(undo, *old)
			}
		}
		if rollback != nil {
			retain = true
			return errors.New("OpenResty 恢复未完成，请检查专用配置和服务日志，再从联动页继续恢复。")
		}
		if next != nil {
			discardPair(dir, next.Active)
		}
		return fmt.Errorf("%w 已恢复原配置。", err)
	}
	if old != nil {
		discardPair(dir, *old)
	}
	return nil
}

func (a Active) certBase(i int) string {
	if len(a.Hosts) == 0 && len(a.Domains) == 0 && len(a.Suspended) == 0 {
		return a.prefix()
	}
	return fmt.Sprintf("%s-%d", a.prefix(), i)
}
func discardCertificates(dir *os.Root, a Active, count int) {
	for i := 0; i < count; i++ {
		dir.Remove(a.certBase(i) + ".key")
		dir.Remove(a.certBase(i) + ".crt")
	}
}
func discardPair(dir *os.Root, a Active) {
	discardCertificates(dir, a, max(1, len(a.Hosts)))
}

func (s Service) reload(ctx context.Context, web Container, active *Active) (bool, error) {
	bin, dump, err := s.nginxDump(ctx, web)
	if err != nil {
		return false, err
	}
	if active != nil && !bytes.Contains(dump, []byte("# configuration file "+path.Join(active.ConfDir, gatewayFile)+":")) {
		return false, errors.New("OpenResty 未加载所选 conf.d 目录，请检查 include 和挂载。")
	}
	if _, err = s.run(ctx, "exec", web.ID, bin, "-s", "reload"); err != nil {
		return true, errors.New("OpenResty 重载失败。")
	}
	return true, nil
}
