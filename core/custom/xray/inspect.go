package xray

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type nodeRef struct {
	File string `json:"file"`
	Tag  string `json:"tag"`
}

type node struct {
	nodeRef
	Protocol  string   `json:"protocol"`
	Network   string   `json:"network"`
	Security  string   `json:"security"`
	Listen    string   `json:"listen"`
	Port      int      `json:"port"`
	Transport string   `json:"transport"`
	State     string   `json:"state"`
	Role      string   `json:"role"`
	Reason    string   `json:"reason,omitempty"`
	Names     []string `json:"names,omitempty"`
	Host      string   `json:"host,omitempty"`
	Path      string   `json:"path,omitempty"`
	Mode      string   `json:"mode,omitempty"`
	WebPort   int      `json:"webPort,omitempty"`
	Xver      int      `json:"xver,omitempty"`
	ForwardIP bool     `json:"forwardIP,omitempty"`
	Offline   bool     `json:"offline,omitempty"`
}

type report struct {
	Time      int64    `json:"time"`
	Version   string   `json:"version"`
	Started   int64    `json:"started"`
	Nodes     []node   `json:"nodes"`
	Errors    []string `json:"errors"`
	Changed   bool     `json:"changed"`
	Directory bool     `json:"directory"`
	Revision  string   `json:"revision"`
	files     map[string]string
}

type webOptions struct {
	Host, Path, Mode    string
	AcceptProxyProtocol bool
}

// Decode only fields needed for diagnostics. Never return raw settings,
// credentials, environment variables or full process arguments in overview.
type inbound struct {
	Protocol, Tag, Listen string
	Port                  json.RawMessage
	Settings              struct {
		Decryption              string
		Network, AllowedNetwork json.RawMessage
		UDP                     bool
	}
	StreamSettings struct {
		Security, Network string
		RealitySettings   struct {
			Target, Dest string
			ServerNames  []string
			Xver         int
		}
		XHTTPSettings, SplitHTTPSettings, WSSettings, HTTPUpgradeSettings *webOptions
		GRPCSettings                                                      struct{ ServiceName string }
		Sockopt                                                           struct{ TrustedXForwardedFor []string }
		TLSSettings                                                       struct{ ALPN []string }
	}
}

func listenerNetworks(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return "", errors.New("无法识别入站监听协议。")
		}
		names = strings.Split(value, ",")
	}
	if slices.Contains(names, "udp") {
		if slices.Contains(names, "tcp") {
			return "tcp,udp", nil
		}
		return "udp", nil
	}
	return "tcp", nil
}

func parseNodes(filename string, data []byte) ([]node, error) {
	plain, err := jsonObject(data)
	if err != nil {
		return nil, err
	}
	var doc struct{ Inbounds []inbound }
	if json.Unmarshal(plain, &doc) != nil {
		return nil, errors.New("入站结构无法识别。")
	}
	out := make([]node, 0, len(doc.Inbounds))
	for _, i := range doc.Inbounds {
		s := i.StreamSettings
		n := node{nodeRef: nodeRef{filename, i.Tag}, Protocol: i.Protocol, Network: s.Network, Listen: i.Listen, Security: s.Security, Transport: "tcp", State: "unknown"}
		n.Port, _ = strconv.Atoi(strings.Trim(string(i.Port), "\""))
		if n.Listen == "" {
			n.Listen = "0.0.0.0"
		}
		if n.Network == "" || n.Network == "tcp" {
			n.Network = "raw"
		}
		if n.Network == "splithttp" {
			n.Network = "xhttp"
		}
		if n.Security == "" {
			n.Security = "none"
		}
		rawNetworks := i.Settings.Network
		if len(rawNetworks) == 0 {
			rawNetworks = i.Settings.AllowedNetwork
		}
		networks, err := listenerNetworks(rawNetworks)
		if err != nil {
			return nil, err
		}
		switch {
		case i.Protocol == "tun" || n.Network == "xdrive":
			n.Transport = ""
			if i.Protocol == "tun" {
				n.Listen = ""
			}
		case n.Network == "kcp" || i.Protocol == "hysteria" || i.Protocol == "wireguard" || i.Protocol == "masque" && !slices.Equal(s.TLSSettings.ALPN, []string{"h2"}) || slices.Equal(s.TLSSettings.ALPN, []string{"h3"}):
			n.Transport = "udp"
		case networks == "udp":
			n.Transport = "udp"
		case networks == "tcp,udp" || i.Settings.UDP:
			n.Transport = "tcp,udp"
		}
		n.Offline = i.Protocol == "vless" && i.Settings.Decryption != "" && i.Settings.Decryption != "none"
		n.classify(i)
		out = append(out, n)
	}
	return out, nil
}

func (n *node) classify(i inbound) {
	s := i.StreamSettings
	if n.Offline {
		n.Reason = "独立 VLESS Encryption 仅作离线配置管理"
		return
	}
	if n.Security == "reality" {
		r := s.RealitySettings
		target := r.Target
		if target == "" {
			target = r.Dest
		}
		host, port, err := net.SplitHostPort(target)
		n.WebPort, _ = strconv.Atoi(port)
		n.Xver = r.Xver
		ip := net.ParseIP(n.Listen)
		for _, name := range r.ServerNames {
			name = strings.ToLower(name)
			if domainOK(name) {
				n.Names = append(n.Names, name)
			}
		}
		switch {
		case n.Transport != "tcp" || n.Port != 443:
			n.Reason = "REALITY 需监听 TCP 443"
		case ip == nil || ip.IsLoopback() || n.Network != "raw":
			n.Reason = "入口需使用 RAW 和对外监听地址"
		case err != nil || host != "127.0.0.1" || n.WebPort < 1024 || n.WebPort > 65535 || n.Xver < 0 || n.Xver > 2:
			n.Reason = "回落需指向 127.0.0.1 的高端口，PROXY 版本为 0、1 或 2"
		case len(n.Names) == 0:
			n.Reason = "缺少有效的 REALITY 服务名"
		default:
			n.Role = "entry"
		}
		return
	}
	var opts *webOptions
	switch n.Network {
	case "xhttp":
		opts = s.XHTTPSettings
		if opts == nil {
			opts = s.SplitHTTPSettings
		}
		n.ForwardIP = slices.Contains(s.Sockopt.TrustedXForwardedFor, "X-Forwarded-For")
	case "ws":
		opts = s.WSSettings
	case "httpupgrade":
		opts = s.HTTPUpgradeSettings
	case "grpc":
		name := s.GRPCSettings.ServiceName
		if !serviceName.MatchString(name) {
			n.Reason = "请配置独立的 gRPC 服务名"
			return
		}
		opts = &webOptions{Path: "/" + name}
	default:
		n.Reason = "此传输无需网站反代"
		return
	}
	if n.Security != "none" || n.Listen != "127.0.0.1" || n.Transport == "udp" || n.Port < 1024 || n.Port > 65535 {
		n.Reason = "反代后端需在 127.0.0.1 高端口接收明文请求"
		return
	}
	if opts == nil || opts.AcceptProxyProtocol {
		n.Reason = "缺少传输设置或要求 PROXY 协议"
		return
	}
	n.Host = strings.ToLower(opts.Host)
	n.Mode = opts.Mode
	n.Path, _, _ = strings.Cut(opts.Path, "?")
	if n.Network == "xhttp" {
		n.Path = "/" + strings.Trim(strings.TrimSuffix(n.Path, "/"), "/")
	}
	if len(n.Path) > 160 || !route.MatchString(strings.TrimSuffix(n.Path, "/")) || n.Host != "" && !domainOK(n.Host) || strings.HasPrefix(n.Path, "/.well-known/") {
		n.Reason = "请配置独立的有效路径和域名"
		return
	}
	n.Role = "web"
}

func conflicts(a, b node) bool {
	if a.Port == 0 || a.Port != b.Port || a.Transport == "" || b.Transport == "" {
		return false
	}
	if a.Transport != b.Transport && !strings.Contains(a.Transport, ",") && !strings.Contains(b.Transport, ",") {
		return false
	}
	return overlap(net.ParseIP(a.Listen), net.ParseIP(b.Listen))
}

func (r *report) add(n node) error {
	for _, o := range r.Nodes {
		if n.Tag != "" && n.Tag == o.Tag {
			return fmt.Errorf("%s 与 %s 的入站标签 %s 重复。", n.File, o.File, n.Tag)
		}
		if conflicts(n, o) {
			return fmt.Errorf("%s 与 %s 的监听端口 %d 冲突。", n.File, o.File, n.Port)
		}
	}
	return nil
}
func (r report) find(ref nodeRef, role string) (node, error) {
	var found []node
	for _, n := range r.Nodes {
		if n.File == ref.File && (ref.Tag == "" || n.Tag == ref.Tag) && n.Role == role {
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		return node{}, errors.New("请选择唯一且符合条件的 REALITY 入口或 Web 入站，配置变化后请重新检测。")
	}
	return found[0], nil
}

func (w Workspace) loadedDirectory() bool {
	return !w.Single && !w.Grouped && !w.container.complex && !w.incomplete && w.container.confdir == w.Path && slices.Contains([]string{"", "auto", "json"}, w.container.format)
}

func (w Workspace) scan() report {
	r := report{Time: time.Now().UnixMilli(), Started: w.container.started, Nodes: []node{}, Errors: []string{}, files: map[string]string{},
		Directory: w.loadedDirectory()}
	dir, err := directory(w.folder())
	if err != nil {
		r.Errors = append(r.Errors, errFile.Error())
		return r
	}
	defer dir.Close()
	if w.incomplete {
		r.Errors = append(r.Errors, "存在无法安全读取的分片、子挂载或其他配置格式，当前只显示可管理的 JSON 文件。")
	}
	var bytes int64
	for _, f := range w.Files {
		if f.Pending {
			continue
		}
		bytes += f.Size
		if bytes > 32<<20 || len(r.Nodes) > 2048 {
			r.Errors = append(r.Errors, "文件或入站过多，未完成检查。")
			break
		}
		data, _, err := read(dir, f.Name)
		if err != nil {
			r.Errors = append(r.Errors, f.Name+" 无法读取")
			continue
		}
		r.files[f.Name] = hash(data)
		if r.Started > 0 && f.Modified > r.Started {
			r.Changed = true
		}
		nodes, err := parseNodes(f.Name, data)
		if err != nil {
			r.Errors = append(r.Errors, f.Name+" "+err.Error())
			continue
		}
		for _, n := range nodes {
			if len(r.Nodes) >= 2048 {
				r.Errors = append(r.Errors, "入站数量超过检测范围。")
				return r
			}
			if err := r.add(n); err != nil {
				r.Errors = append(r.Errors, err.Error())
			}
			r.Nodes = append(r.Nodes, n)
		}
	}
	v, _ := json.Marshal(r.files)
	r.Revision = hash(v)
	return r
}

var versionLine = regexp.MustCompile(`(?im)^Xray\s+([0-9]+\.[0-9]+\.[0-9]+[a-z0-9.-]*)`)

func (s Service) diagnose(ctx context.Context, w Workspace) report {
	r := w.scan()
	c := w.container
	if c.State != "running" {
		return r
	}
	if data, err := s.run(ctx, "exec", c.ID, c.binary, "version"); err == nil {
		if m := versionLine.FindSubmatch(data); len(m) > 1 {
			r.Version = string(m[1])
		}
	}
	table := inspectSockets(c.pid)
	for i, n := range r.Nodes {
		if n.Offline || n.Transport == "" || !portOK(n.Port) {
			continue
		}
		r.Nodes[i].State = "listening"
		for _, transport := range strings.Split(n.Transport, ",") {
			if st := table.state(n.Listen, n.Port, transport); st != "listening" {
				r.Nodes[i].State = st
				break
			}
		}
	}
	return r
}

// Only explicit user selections go through the container's test command.
// stdin avoids a scratch config in the live confdir and keeps secrets off argv.
func (s Service) checkFragment(ctx context.Context, c Container, data []byte) error {
	if c.State != "running" {
		return errors.New("请先启动关联容器，再进行内核校验。")
	}
	args := []string{"exec", "-i", "-e", "xray.location.confdir=", "-e", "XRAY_LOCATION_CONFDIR=", c.ID, c.binary, "run", "-test", "-format", "json", "-c", "stdin:"}
	exec := s.testInput
	if exec == nil {
		exec = dockerInput
	}
	if _, err := exec(ctx, data, args...); err != nil {
		return errors.New("容器内核校验失败，请检查版本、字段、证书路径和基础配置。")
	}
	return nil
}

func (s Service) fragment(ctx context.Context, stateRoot *os.Root, w Workspace, e Edit, save bool) (any, error) {
	// With per-file mounts the new fragment is staged on the host only.
	// Never grant normal file operations or gateway access to its siblings.
	stage := save && w.Grouped && !w.incomplete && configFilename(e.Name)
	if e.Token != w.Token || (!stage && !w.allowed(e.Name)) {
		return nil, errChanged
	}
	var data []byte
	if save {
		if slices.ContainsFunc(w.Files, func(f File) bool { return f.Name == e.Name }) {
			return nil, errors.New("该文件已存在，请更换文件名。")
		}
		if (!w.loadedDirectory() && !stage) || !strings.HasSuffix(e.Name, ".json") || e.Revision != "" {
			return nil, errors.New("仅可向已确认的配置目录新增 JSON 分片，请核对容器启动参数。")
		}
		data = []byte(e.Content)
		var obj map[string]json.RawMessage
		if len(data) > maxConfig || json.Unmarshal(data, &obj) != nil || len(obj) != 1 || obj["inbounds"] == nil {
			return nil, errors.New("仅支持单入站文件。")
		}
	} else {
		doc, err := w.file(stateRoot, "read", Edit{Token: e.Token, Name: e.Name})
		if err != nil {
			return nil, err
		}
		data = []byte(doc.(Document).Content)
	}
	nodes, err := parseNodes(e.Name, data)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.Offline && !save {
			return nil, errors.New("VLESS Encryption 仅作离线管理，请下载后自行部署。")
		}
	}
	if !save {
		if len(nodes) > 1 {
			return nil, errors.New("旧组合文件仅供读取和编辑，请选择独立分片校验。")
		}
		return nil, s.checkFragment(ctx, w.container, data)
	}
	if len(nodes) != 1 {
		return nil, errors.New("需要且仅允许一个入站。")
	}
	n := nodes[0]
	if !slices.ContainsFunc(protocols, func(p Protocol) bool { return p.ID == n.Protocol && p.Target == "Xray" }) || !nodeTag.MatchString(n.Tag) || n.Protocol != "tun" && (!portOK(n.Port) || n.Port == s.PanelPort) {
		return nil, errors.New("协议、入站标签或监听端口无效。")
	}
	r := w.scan()
	if len(r.Errors) > 0 {
		return nil, errors.New(r.Errors[0])
	}
	if err := r.add(n); err != nil {
		return nil, err
	}
	if !n.Offline && n.Transport != "" {
		if w.container.Network == "host" {
			if err := s.checkPublished(ctx, n); err != nil {
				return nil, err
			}
		}
		table := inspectSockets(w.container.pid)
		for _, kind := range strings.Split(n.Transport, ",") {
			if st := table.state(n.Listen, n.Port, kind); st == "unknown" {
				return nil, errors.New("无法核实监听地址与端口占用，请先核对容器运行状态和进程权限。")
			} else if st != "missing" {
				return nil, errors.New("端口已被占用，请保留草稿，释放端口后再保存。")
			}
		}
	}
	if !n.Offline {
		copy, err := w.validationCopy(r, data)
		if err != nil {
			return nil, err
		}
		if err := s.checkFragment(ctx, w.container, copy); err != nil {
			return nil, err
		}
	}
	again, err := workspace(w.container, w.Binding, stateRoot)
	if err != nil || again.Token != w.Token || again.incomplete || (!again.loadedDirectory() && !(stage && again.Grouped)) || again.scan().Revision != r.Revision {
		return nil, errChanged
	}
	if stage {
		dir, err := directory(again.folder())
		if err != nil {
			return nil, err
		}
		defer dir.Close()
		attr, err := newFileAttrs(w.container.user)
		if err != nil {
			return nil, err
		}
		if err = write(dir, e.Name, data, attr, true); err != nil {
			return nil, err
		}
		return Document{Revision: hash(data)}, nil
	}
	if n.Role == "entry" {
		if err := rememberEntry(stateRoot, w, e.Name, data); err != nil {
			return nil, err
		}
	}
	doc, err := w.file(stateRoot, "save", e)
	if err != nil && n.Role == "entry" {
		stateRoot.Remove(pendingEntryFile)
	}
	return doc, err
}
