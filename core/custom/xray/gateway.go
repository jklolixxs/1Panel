package xray

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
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

type Link struct {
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
	WebVersion  string  `json:"webVersion"`
	Upstream    string  `json:"upstream"`
	Mapping     Mapping `json:"mapping"`
	Origin      int     `json:"origin"`
	HostDir     string  `json:"hostDir"`
	Fingerprint string  `json:"fingerprint"`
	Until       int64   `json:"until"`
	Revision    string  `json:"revision"`
	ConfigHash  string  `json:"configHash"`
	SourceHash  string  `json:"sourceHash"`
}
type Preview struct {
	Active
	Config   string `json:"config"`
	Conflict string `json:"conflict,omitempty"`
}
type plan struct {
	Preview
	chain, key []byte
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

func (s Service) plan(w Workspace, l Link, hostDir, version string) (plan, error) {
	var p plan
	if w.container.Network != "host" {
		return p, errors.New("回环联动要求 Xray 和 OpenResty 都使用 host 网络。")
	}
	v, x, err := w.sources(l)
	if err != nil {
		return p, err
	}
	m, err := mapping(v, x, l.Domain, s.PanelPort)
	if err != nil {
		return p, err
	}
	l.Domain = m.Domain
	p.Active = Active{Link: l, Mapping: m, HostDir: hostDir, WebVersion: version, Upstream: "2"}
	p.SourceHash = sourceHash(v, x)
	if !atLeast(version, 29, 4) {
		if m.Mode != "" && m.Mode != "auto" && m.Mode != "packet-up" {
			return p, errors.New("当前 OpenResty 不支持 HTTP/2 上游。此 XHTTP 模式请使用支持 HTTP/2 上游的版本。")
		}
		p.Upstream = "1.1"
	}
	if l.SiteID != 0 {
		inv, err := s.Inventory()
		if err != nil {
			return p, errors.New("读取网站失败。")
		}
		for _, site := range inv.Sites {
			if site.ID == l.SiteID && strings.EqualFold(site.Domain, m.Domain) {
				p.Origin = site.Port
				break
			}
		}
		if p.Origin != 80 && (p.Origin < 1024 || p.Origin > 65535) || p.Origin == s.PanelPort ||
			p.Origin == m.XHTTPPort || p.Origin == m.WebPort || p.Origin == m.FrontPort {
			return p, errors.New("来源应为相同域名、端口不冲突且运行中的 HTTP 站点。")
		}
	}
	p.chain, p.key, err = s.Certificate(l.CertID)
	if err != nil {
		return p, err
	}
	pair, err := tls.X509KeyPair(p.chain, p.key)
	if err != nil {
		return p, errors.New("网站证书与密钥不匹配。")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.VerifyHostname(m.Domain) != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return p, errors.New("证书已过期、尚未生效或未覆盖业务域名。")
	}
	p.Fingerprint = hash(leaf.Raw)
	p.Until = leaf.NotAfter.UnixMilli()
	// Include the rendered directives, even if only the template changed.
	p.Revision = strings.Repeat("0", 64)
	raw, _ := json.Marshal([]any{p.Active, hash(p.chain), hash(p.key), hash([]byte(render(p.Active)))})
	p.Revision = hash(raw)
	p.Config = render(p.Active)
	p.ConfigHash = hash([]byte(p.Config))
	return p, nil
}

func (a Active) prefix() string { return ".1panel-xray-" + a.Revision[:24] }

func render(a Active) string {
	m := a.Mapping
	proxy, real := "", ""
	h2 := "\n    http2 on;"
	if a.WebVersion != "" && !atLeast(a.WebVersion, 25, 1) {
		proxy, h2 = " http2", ""
	}
	upstream := "2"
	if a.Upstream == "1.1" {
		upstream = "1.1"
	}
	xff := `""`
	if m.ForwardIP {
		xff = "$remote_addr"
	}
	if m.ProxyVersion != 0 {
		proxy += " proxy_protocol"
		real = "    set_real_ip_from 127.0.0.1;\n    real_ip_header proxy_protocol;\n"
	}
	origin := fmt.Sprintf(`default_type text/html;
        return 200 "<!doctype html><title>%s</title><h1>%s</h1>";`, m.Domain, m.Domain)
	if a.Origin != 0 {
		origin = fmt.Sprintf(`proxy_pass http://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Forwarded "";
        proxy_redirect off;`, a.Origin)
	}
	stem := path.Join(a.ConfDir, a.prefix())
	return fmt.Sprintf(`# Managed by 1Panel Xray. Edit the binding in the Xray section.
server {
    listen 127.0.0.1:%d ssl%s;%s
    server_name %s;
    ssl_certificate %s.crt;
    ssl_certificate_key %s.key;
    ssl_protocols TLSv1.2 TLSv1.3;
%s    if ($ssl_server_name != $host) { return 421; }
    if ($host != %s) { return 421; }
    location ~ ^%s(/|$) {
        access_log off;
        proxy_pass http://127.0.0.1:%d;
        proxy_http_version %s;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For %s;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Forwarded "";
        proxy_set_header Accept-Encoding identity;
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
        client_max_body_size 0;
    }
    location / {
        %s
    }
}
`, m.WebPort, proxy, h2, m.Domain, stem, stem, real, m.Domain, strings.ReplaceAll(m.Path, ".", "[.]"), m.XHTTPPort, upstream, xff, origin)
}

func (s Service) gateway(ctx context.Context, state *os.Root, cfg settings, w Workspace, r Request, apply bool) (any, error) {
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
	p, err := s.plan(w, r.Link, host, version)
	if err != nil {
		return nil, err
	}
	if _, err = owned(dir, old); err != nil {
		return nil, err
	}
	// Include the old generation in the confirmation, so a stale tab cannot
	// replace a different binding with a previously previewed configuration.
	check := p.Revision
	if old != nil {
		check = hash([]byte(check + old.Revision))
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
	if !apply {
		return map[string]any{"preview": p.Preview, "confirmation": check}, nil
	}
	if check != r.Revision {
		return nil, errChanged
	}
	if old != nil && old.Revision == p.Revision && old.ConfigHash == p.ConfigHash {
		return nil, errors.New("联动配置没有变化。")
	}
	if p.Conflict != "" {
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

func (s Service) remove(ctx context.Context, state *os.Root, cfg settings, rev string) error {
	a := cfg.Active
	if a == nil || rev != a.Revision {
		return errChanged
	}
	web, err := s.container(ctx, a.WebID, "openresty")
	if err != nil {
		return err
	}
	dir, host, err := webDirectory(web, a.ConfDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if host != a.HostDir {
		return errChanged
	}
	return s.switchWeb(ctx, state, dir, web, cfg, nil)
}

func (s Service) switchWeb(ctx context.Context, state, dir *os.Root, web Container, cfg settings, next *plan) error {
	old := cfg.Active
	previous, err := owned(dir, old)
	if err != nil {
		return err
	}
	if next == nil {
		if err = dir.Remove(gatewayFile); err != nil {
			return errFile
		}
		cfg.Active = nil
	} else {
		base := next.prefix()
		if err = write(dir, base+".crt", next.chain, private, true); err != nil {
			return err
		}
		if err = write(dir, base+".key", next.key, private, true); err != nil {
			dir.Remove(base + ".crt")
			return err
		}
		if err = write(dir, gatewayFile, []byte(next.Config), private, old == nil); err != nil {
			discardPair(dir, next.Active)
			return err
		}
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
		}
		if rollback != nil {
			return errors.New("OpenResty 恢复未完成，请立即检查专用配置和服务日志。")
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

func discardPair(dir *os.Root, a Active) {
	dir.Remove(a.prefix() + ".key")
	dir.Remove(a.prefix() + ".crt")
}

func (s Service) reload(ctx context.Context, web Container, active *Active) (bool, error) {
	bin := "nginx"
	call := func(args ...string) ([]byte, error) {
		return s.run(ctx, append([]string{"exec", web.ID, bin}, args...)...)
	}
	dump, err := call("-T")
	if err != nil {
		bin = "openresty"
		dump, err = call("-T")
	}
	if err != nil {
		return false, errors.New("OpenResty 校验失败，请检查主配置、已有站点及 HTTP/2 模块。")
	}
	if active != nil && !bytes.Contains(dump, []byte("# configuration file "+path.Join(active.ConfDir, gatewayFile)+":")) {
		return false, errors.New("OpenResty 未加载所选 conf.d 目录，请检查 include 和挂载。")
	}
	if _, err = call("-s", "reload"); err != nil {
		return true, errors.New("OpenResty 重载失败。")
	}
	return true, nil
}

// Check only the local OpenResty TLS socket, never a proxy client, remote
// hostname, Xray listener, or any other configuration in the directory.
func verifyLive(ctx context.Context, a Active) error {
	addr := fmt.Sprintf("127.0.0.1:%d", a.Mapping.WebPort)
	for i := 0; i < 12 && ctx.Err() == nil; i++ {
		time.Sleep(180 * time.Millisecond)
		conn, err := (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext(ctx, "tcp4", addr)
		if err != nil {
			continue
		}
		conn.SetDeadline(time.Now().Add(time.Second))
		if a.Mapping.ProxyVersion != 0 {
			fmt.Fprintf(conn, "PROXY TCP4 127.0.0.1 127.0.0.1 55555 %d\r\n", a.Mapping.WebPort)
		}
		// Pin the exact leaf selected in the panel, including a self-signed leaf.
		client := tls.Client(conn, &tls.Config{ServerName: a.Mapping.Domain, MinVersion: tls.VersionTLS13,
			NextProtos: []string{"h2"}, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
				if cs.NegotiatedProtocol != "h2" || len(cs.PeerCertificates) == 0 || hash(cs.PeerCertificates[0].Raw) != a.Fingerprint {
					return errWeb
				}
				return cs.PeerCertificates[0].VerifyHostname(a.Mapping.Domain)
			}})
		err = client.HandshakeContext(ctx)
		client.Close()
		if err == nil {
			return nil
		}
	}
	return errors.New("OpenResty 回环端口的证书或 HTTP/2 检查未通过。")
}
