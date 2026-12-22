package xray

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const draftName = "@draft"

type certPair struct{ chain, key []byte }

func (inv Inventory) website(id uint) (Website, bool) {
	for _, site := range inv.Websites {
		if site.ID == id {
			return site, true
		}
	}
	return Website{}, false
}

func (inv Inventory) source(b HostBinding) (int, bool, error) {
	if b.SiteID == 0 && b.WebsiteID == 0 {
		return 0, false, nil
	}
	site, found := inv.website(b.WebsiteID)
	if !found || site.Status != "Running" || site.Type == "stream" || site.Type == "subsite" {
		return 0, false, errors.New("来源站未运行、已移除或不支持独立 HTTP 回源。")
	}
	for _, d := range inv.Sites {
		if d.ID != b.SiteID || d.WebsiteID != site.ID || !strings.EqualFold(d.Domain, b.Domain) {
			continue
		}
		if !portOK(d.Port) || d.Port == 443 {
			return 0, false, errors.New("来源需使用独立端口，请先在网站板块安排 443 迁移。")
		}
		https := d.SSL
		if site.Protocol == "HTTPS" && !https {
			if d.Port != inv.HTTPPort {
				// With no explicit TLS port 1Panel promotes a non-standard
				// HTTP port to HTTPS when there is no default HTTP binding.
				https = !slices.ContainsFunc(inv.Sites, func(a Site) bool { return a.WebsiteID == d.WebsiteID && (a.SSL || a.Port == inv.HTTPPort) })
			}
			if !https && site.HttpConfig != "HTTPAlso" {
				return 0, false, errors.New("此 HTTP 来源已关闭或强制跳转 HTTPS，请选择独立 HTTPS 来源。")
			}
		}
		return d.Port, https, nil
	}
	return 0, false, errors.New("域名绑定已改变，请刷新网站列表。")
}

func (inv Inventory) affected() []string {
	names := []string{}
	for _, d := range inv.Sites {
		site, ok := inv.website(d.WebsiteID)
		if !ok || site.Status != "Running" {
			continue
		}
		if d.Port == 443 || site.Protocol == "HTTPS" && inv.HTTPSPort == 443 && slices.ContainsFunc(inv.Sites, func(a Site) bool { return a.WebsiteID == d.WebsiteID && a.Port == inv.HTTPPort }) {
			names = append(names, strings.ToLower(d.Domain))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (s Service) pair(b HostBinding, v *virtualHost) (certPair, error) {
	chain, key, err := s.Certificate(b.CertID)
	if err != nil {
		return certPair{}, errors.New("无法读取业务证书。")
	}
	pair, err := tls.X509KeyPair(chain, key)
	if err != nil || pair.Leaf == nil {
		return certPair{}, errors.New("证书格式错误或私钥不匹配。")
	}
	leaf := pair.Leaf
	now := time.Now()
	if leaf.VerifyHostname(b.Domain) != nil || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return certPair{}, errors.New("证书未覆盖该域名或不在有效期内。")
	}
	child := leaf
	for _, der := range pair.Certificate[1:] {
		issuer, err := x509.ParseCertificate(der)
		if err != nil || now.Before(issuer.NotBefore) || !now.Before(issuer.NotAfter) || child.CheckSignatureFrom(issuer) != nil {
			return certPair{}, errors.New("提供的证书链顺序、签名或有效期不正确。")
		}
		child = issuer
	}
	if len(leaf.ExtKeyUsage) > 0 && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
		return certPair{}, errors.New("证书不能用于 TLS 服务器。")
	}
	v.Fingerprint = hash(leaf.Raw)
	v.Until = leaf.NotAfter.UnixMilli()
	v.ChainHash = hash(chain)
	return certPair{chain, key}, nil
}

func selectedFiles(l Link, r report) map[string]string {
	files := map[string]string{l.Entry.File: r.files[l.Entry.File]}
	for _, b := range l.Domains {
		for _, ref := range b.Routes {
			files[ref.File] = r.files[ref.File]
		}
	}
	return files
}

func selectedHash(l Link, r report) string {
	data, _ := json.Marshal(selectedFiles(l, r))
	return hash(data)
}

func (s Service) plan(w Workspace, l Link, hostDir, version string, inv Inventory, r report) (plan, error) {
	var p plan
	if w.container.Network != "host" {
		return p, errors.New("Xray 和 OpenResty 都需要使用 host 网络。")
	}
	if l.Token != w.Token || l.Entry.File == "" || l.Vision != "" || l.XHTTP != "" || l.Domain != "" || l.CertID != 0 || l.SiteID != 0 {
		return p, errors.New("请刷新页面并重新选择一个 REALITY 入口。")
	}
	if len(r.Errors) > 0 {
		return p, errors.New(r.Errors[0])
	}
	entry, err := r.find(l.Entry, "entry")
	if err != nil {
		return p, err
	}
	if s.PanelPort == 443 || entry.WebPort == s.PanelPort {
		return p, errors.New("入口或回落端口与管理端口冲突。")
	}
	if len(l.Domains) == 0 || len(l.Domains) > 256 {
		return p, errors.New("请至少选择一个网站域名或内置页，最多 256 个域名。")
	}
	for _, n := range r.Nodes {
		if n.Port == entry.WebPort && strings.Contains(n.Transport, "tcp") {
			return p, errors.New("回落端口与现有入站端口冲突。")
		}
	}
	p.Active = Active{Link: l, Listen: entry.Listen, Names: entry.Names, WebVersion: version, HostDir: hostDir, Upstream: "1.1",
		Mapping: Mapping{FrontPort: 443, WebPort: entry.WebPort, ProxyVersion: entry.Xver}}
	p.Entry = entry.nodeRef
	p.EntryHash = r.files[entry.File]
	if atLeast(version, 29, 4) {
		p.Upstream = "2"
	}
	p.Affected = inv.affected()
	p.Warnings = []string{}
	seen := map[string]bool{}
	primary := false
	count := 0
	for i, b := range p.Domains {
		b.Domain = strings.ToLower(strings.TrimSpace(b.Domain))
		if seen[b.Domain] || !domainOK(b.Domain) {
			return p, errors.New("存在重复或无效的业务域名，请检查网站及别名。")
		}
		seen[b.Domain] = true
		primary = primary || slices.Contains(entry.Names, b.Domain)
		if b.CertID == 0 {
			return p, fmt.Errorf("%s 需要有效证书。", b.Domain)
		}
		v := virtualHost{Domain: b.Domain, Routes: []node{}}
		v.Origin, v.HTTPS, err = inv.source(b)
		if err != nil {
			return p, fmt.Errorf("%s · %w", b.Domain, err)
		}
		if v.Origin != 0 {
			if v.Origin == entry.WebPort || v.Origin == s.PanelPort {
				return p, fmt.Errorf("%s 来源端口冲突。", b.Domain)
			}
			for _, n := range r.Nodes {
				if n.Port == v.Origin && strings.Contains(n.Transport, "tcp") {
					return p, fmt.Errorf("%s 来源与 Xray 入站端口重复。", b.Domain)
				}
			}
		}
		pair, err := s.pair(b, &v)
		if err != nil {
			return p, fmt.Errorf("%s · %w", b.Domain, err)
		}
		for j, ref := range b.Routes {
			count++
			if count > 512 {
				return p, errors.New("本次联动的全部映射不能超过 512 条。")
			}
			n, err := r.find(ref, "web")
			if err != nil {
				return p, fmt.Errorf("%s · %w", b.Domain, err)
			}
			if n.Port == s.PanelPort || n.Port == entry.WebPort || n.Host != "" && n.Host != b.Domain {
				return p, fmt.Errorf("%s · %s 域名不符或端口冲突。", b.Domain, n.Tag)
			}
			if n.Network == "xhttp" && p.Upstream == "1.1" && n.Mode != "" && n.Mode != "auto" && n.Mode != "packet-up" {
				return p, fmt.Errorf("%s · 当前 OpenResty 不支持所选 XHTTP 模式的 HTTP/2 上游。", b.Domain)
			}
			for _, other := range v.Routes {
				if pathOverlap(n.Path, other.Path) {
					return p, fmt.Errorf("%s 存在重叠的路径 %s 和 %s。", b.Domain, n.Path, other.Path)
				}
			}
			b.Routes[j] = n.nodeRef
			v.Routes = append(v.Routes, n)
		}
		p.pairs = append(p.pairs, pair)
		p.Hosts = append(p.Hosts, v)
		p.Domains[i] = b
	}
	if !primary {
		return p, errors.New("所选网站中至少一个域名需匹配 REALITY 的服务名。")
	}
	p.SourceFiles = selectedFiles(p.Link, r)
	p.SourceHash = selectedHash(p.Link, r)
	p.finish()
	return p, nil
}

func pathOverlap(a, b string) bool {
	a = strings.TrimSuffix(a, "/") + "/"
	b = strings.TrimSuffix(b, "/") + "/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (p *plan) finish() {
	p.Probe = true
	p.Revision = strings.Repeat("0", 64)
	p.ConfigHash = ""
	p.Applied = 0
	p.Verified = 0
	p.Checks = nil
	data, _ := json.Marshal([]any{p.Active, hash([]byte(render(p.Active)))})
	p.Revision = hash(data)
	p.Config = render(p.Active)
	p.ConfigHash = hash([]byte(p.Config))
}

func (p page) hostWarning() string {
	a := p.Active
	if len(a.Suspended) > 0 {
		return "已暂停失效网站 " + strings.Join(a.Suspended, "、") + "，请核对网站绑定。"
	}
	if p.InventoryError || len(a.Domains) != len(a.Hosts) {
		return "无法核对网站和证书，请重新检测。"
	}
	for i, b := range a.Domains {
		v := a.Hosts[i]
		from, secure, err := p.Inventory.source(b)
		if err != nil || from != v.Origin || secure != v.HTTPS {
			return b.Domain + " 来源已变化。"
		}
		if v.Until <= time.Now().UnixMilli() {
			return b.Domain + " 证书已过期。"
		}
		if !slices.ContainsFunc(p.Inventory.Certificates, func(c Certificate) bool { return c.ID == b.CertID && c.Fingerprint == v.ChainHash }) {
			return b.Domain + " 证书已移除或有待同步的更改。"
		}
	}
	if p.Report != nil && p.Report.Changed {
		return "Xray 启动后配置有修改，尚未确认新配置已加载。"
	}
	if p.Report == nil || a.SourceHash != selectedHash(a.Link, *p.Report) {
		return "入站配置已变更，请核对并重新预览。"
	}
	entry, err := p.Report.find(a.Entry, "entry")
	if err != nil || entry.State != "listening" {
		return "尚未确认所选 Xray 正在监听 TCP 443。"
	}
	for _, v := range a.Hosts {
		for _, n := range v.Routes {
			current, err := p.Report.find(n.nodeRef, "web")
			if err != nil || current.State != "listening" {
				return v.Domain + " · 后端 " + n.Tag + " 尚未确认监听。"
			}
		}
	}
	if err := firstFailure(a.Checks); err != nil {
		return err.Error()
	}
	return ""
}
