package xray

import (
	"crypto/ecdh"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

type object = map[string]any

// Shared with the Vue form. The server always rechecks the combination.
//
//go:embed protocols.json
var protocolsJSON []byte

//go:embed defaults.json
var defaultsJSON []byte

type nodeDefaults struct {
	XHTTPMode     string   `json:"xhttpMode"`
	XHTTPModes    []string `json:"xhttpModes"`
	KCPMTU        int      `json:"kcpMTU"`
	TunMTU        int      `json:"tunMTU"`
	SSMethod      string   `json:"ssMethod"`
	SSNetwork     string   `json:"ssNetwork"`
	TunnelNetwork string   `json:"tunnelNetwork"`
	Methods       []string `json:"methods"`
}

var defaults = func() nodeDefaults {
	var d nodeDefaults
	if err := json.Unmarshal(defaultsJSON, &d); err != nil {
		panic(err)
	}
	return d
}()

type Protocol struct {
	ID       string      `json:"id"`
	Label    string      `json:"label"`
	Target   string      `json:"target"`
	Ext      string      `json:"ext"`
	Networks []Transport `json:"networks"`
}

type Transport struct {
	Network  string   `json:"network"`
	Security []string `json:"security"`
}

var protocols = func() []Protocol {
	var list []Protocol
	if err := json.Unmarshal(protocolsJSON, &list); err != nil {
		panic(err)
	}
	return list
}()

type Identity struct {
	Name    string `json:"name"`
	Value   string `json:"value"` // UUID, password or a peer's public key
	Address string `json:"address"`
}

type GenerateRequest struct {
	Protocol       string     `json:"protocol"`
	Tag            string     `json:"tag"`
	Listen         string     `json:"listen"`
	Port           int        `json:"port"`
	Clients        []Identity `json:"clients"`
	Network        string     `json:"network"`
	Security       string     `json:"security"`
	Vision         bool       `json:"vision"`
	Encryption     bool       `json:"encryption"`
	Domain         string     `json:"domain"`
	Target         string     `json:"target"`
	TargetPort     int        `json:"targetPort"`
	Xver           int        `json:"xver"`
	Path           string     `json:"path"`
	Mode           string     `json:"mode"`
	Certificate    string     `json:"certificate"`
	Key            string     `json:"key"`
	Method         string     `json:"method"`
	AllowedNetwork string     `json:"allowedNetwork"`
	UDP            bool       `json:"udp"`
	Address        string     `json:"address"`
	MTU            int        `json:"mtu"`
	Device         string     `json:"device"`
	Folder         string     `json:"folder"`
}

type Generated struct {
	Content    string `json:"content"`
	Filename   string `json:"filename"`
	Target     string `json:"target"`
	PublicKey  string `json:"publicKey,omitempty"`
	Encryption string `json:"encryption,omitempty"`
}

var (
	hostname    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	route       = regexp.MustCompile(`^/[a-zA-Z0-9_-]+([./][a-zA-Z0-9_-]+)*$`)
	clientName  = regexp.MustCompile(`^[a-zA-Z0-9_.@+-]{1,48}$`)
	nodeTag     = regexp.MustCompile(`^[\p{L}\p{N}_-][\p{L}\p{N}_.-]{0,63}$`)
	serviceName = regexp.MustCompile(`^[a-zA-Z0-9_-]+([.][a-zA-Z0-9_-]+)*$`)
	deviceName  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,15}$`)
)

func domainOK(h string) bool {
	return len(h) <= 253 && hostname.MatchString(h) && net.ParseIP(h) == nil
}

func portOK(n int) bool { return n > 0 && n <= 65535 }

func (r GenerateRequest) validate(panelPort int) (Protocol, error) {
	var spec Protocol
	for _, p := range protocols {
		if r.Protocol != p.ID {
			continue
		}
		for _, n := range p.Networks {
			if n.Network == r.Network && slices.Contains(n.Security, r.Security) {
				spec = p
			}
		}
	}
	if spec.ID == "" {
		return spec, errors.New("请选择兼容的协议、传输和安全方式。旧版双入站请求请刷新页面后重试。")
	}
	if !nodeTag.MatchString(r.Tag) {
		return spec, errors.New("节点标签限 1 至 64 个字母、数字、汉字、点、短横线或下划线，不能以点开头。")
	}
	if r.Protocol != "tun" {
		if !portOK(r.Port) || r.Port == panelPort {
			return spec, errors.New("监听端口无效或与面板端口冲突。")
		}
		if r.Protocol != "amneziawg" && net.ParseIP(r.Listen) == nil {
			return spec, errors.New("请填写监听 IP 地址。")
		}
	}
	if r.Domain != "" && !domainOK(r.Domain) {
		return spec, errors.New("请输入有效域名，不含协议、端口或路径。")
	}
	if r.Encryption && r.Protocol != "vless" || r.Network == "xdrive" && !r.Encryption {
		return spec, errors.New("VLESS Encryption 仅用于 VLESS，XDRIVE 必须启用此选项。")
	}
	if r.Vision && (r.Protocol != "vless" || r.Network == "xdrive" || !r.Encryption && (r.Network != "raw" || r.Security == "none")) {
		return spec, errors.New("当前协议或传输组合不支持 Vision。")
	}
	if r.AllowedNetwork != "" && (r.Protocol != "tunnel" && r.Protocol != "shadowsocks" || !slices.Contains([]string{"tcp", "udp", "tcp,udp"}, r.AllowedNetwork)) {
		return spec, errors.New("请选择受支持的监听协议。")
	}
	if r.Protocol == "shadowsocks" && r.networks() == "udp" && (r.Security != "none" || r.Network != "raw") {
		return spec, errors.New("单独启用 UDP 时请使用 RAW 传输并关闭 TLS 和 REALITY。")
	}
	if r.Security == "reality" {
		if r.Domain == "" || r.Xver < 0 || r.Xver > 2 || r.Protocol == "shadowsocks" && r.networks() != "tcp" {
			return spec, errors.New("REALITY 需指定域名和有效 PROXY 版本，Shadowsocks 仅支持 TCP。")
		}
	}
	if r.Security == "reality" || r.Protocol == "tunnel" {
		if !portOK(r.TargetPort) || (net.ParseIP(r.Target) == nil && !domainOK(r.Target)) {
			return spec, errors.New("请填写有效的目标地址和端口。")
		}
		if ip := net.ParseIP(r.Target); ip != nil && (ip.IsLoopback() || ip.IsUnspecified() || ip.Equal(net.ParseIP(r.Listen))) && (r.TargetPort == r.Port || r.TargetPort == panelPort) {
			return spec, errors.New("本机目标端口不能使用监听端口或管理端口。")
		}
	}
	if r.Security == "tls" && (!absolute(r.Certificate) || !absolute(r.Key) || r.Certificate == r.Key) {
		return spec, errors.New("请填写服务容器内证书和私钥的不同绝对路径。")
	}
	if r.Protocol != "tunnel" && r.Protocol != "tun" && (len(r.Clients) == 0 || len(r.Clients) > 100) {
		return spec, errors.New("请添加 1 到 100 个客户端。")
	}
	names, values := map[string]bool{}, map[string]bool{}
	for _, c := range r.Clients {
		name := strings.ToLower(c.Name)
		if !clientName.MatchString(c.Name) || names[name] {
			return spec, errors.New("客户端名称须唯一，限 48 个英文字母、数字或 _ . @ + -。")
		}
		names[name] = true
		if c.Value != "" {
			value := c.Value
			if r.Protocol == "vless" || r.Protocol == "vmess" || r.Protocol == "tuic" {
				value = strings.ToLower(value)
				if id, err := uuid.Parse(value); err != nil || id.String() != value || id == uuid.Nil {
					return spec, errors.New("请填写标准 UUID 或留空自动生成。")
				}
			}
			if len(value) > 256 || strings.ContainsAny(value, "\x00\r\n") || values[value] {
				return spec, errors.New("客户端凭据无效或重复。")
			}
			values[value] = true
		}
	}
	return spec, nil
}

func randomBytes(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
func randomPassword() string   { return base64.RawURLEncoding.EncodeToString(randomBytes(24)) }
func keyPair(enc *base64.Encoding) (string, string, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", errors.New("无法生成密钥。")
	}
	return enc.EncodeToString(k.Bytes()), enc.EncodeToString(k.PublicKey().Bytes()), nil
}

func (r GenerateRequest) stream(g *Generated) (object, error) {
	s := object{"network": r.Network, "security": r.Security}
	switch r.Security {
	case "reality":
		secret, pub, err := keyPair(base64.RawURLEncoding)
		if err != nil {
			return nil, err
		}
		g.PublicKey = pub
		s["realitySettings"] = object{"target": net.JoinHostPort(r.Target, strconv.Itoa(r.TargetPort)), "xver": r.Xver, "serverNames": []string{r.Domain}, "privateKey": secret, "shortIds": []string{hex.EncodeToString(randomBytes(8))}}
	case "tls":
		tls := object{"certificates": []object{{"certificateFile": r.Certificate, "keyFile": r.Key}}}
		if r.Domain != "" {
			tls["serverName"] = r.Domain
		}
		if r.Protocol == "hysteria" || r.Protocol == "masque" {
			tls["alpn"] = []string{"h3"}
		}
		s["tlsSettings"] = tls
	}
	switch r.Network {
	case "xhttp", "ws", "httpupgrade":
		if r.Path == "" {
			r.Path = "/" + hex.EncodeToString(randomBytes(12))
		}
		if len(r.Path) > 160 || !route.MatchString(strings.TrimSuffix(r.Path, "/")) && r.Path != "/" {
			return nil, errors.New("请输入以 / 开头的有效路径。")
		}
		settings := object{"path": r.Path}
		if r.Domain != "" {
			settings["host"] = r.Domain
		}
		if r.Network == "xhttp" {
			if r.Mode == "" {
				r.Mode = defaults.XHTTPMode
			}
			if !slices.Contains(defaults.XHTTPModes, r.Mode) {
				return nil, errors.New("XHTTP 模式无效。")
			}
			settings["mode"] = r.Mode
			if r.Listen == "127.0.0.1" && r.Security == "none" {
				s["sockopt"] = object{"trustedXForwardedFor": []string{"X-Forwarded-For"}}
			}
		}
		s[r.Network+"Settings"] = settings
	case "grpc":
		if len(r.Path) > 128 || !serviceName.MatchString(r.Path) {
			return nil, errors.New("请填写 gRPC 服务名称，不含斜杠。")
		}
		s["grpcSettings"] = object{"serviceName": r.Path}
	case "kcp":
		s["kcpSettings"] = object{"mtu": defaults.KCPMTU}
	case "hysteria":
		s["hysteriaSettings"] = object{"version": 2}
	case "masque":
		if r.Path != "" && !route.MatchString(r.Path) {
			return nil, errors.New("MASQUE 路径无效。")
		}
		s["masqueSettings"] = object{"host": r.Domain, "path": r.Path}
	case "xdrive":
		if !absolute(r.Folder) {
			return nil, errors.New("请输入 XDRIVE 本地共享目录的绝对路径。")
		}
		s["xdriveSettings"] = object{"service": "local", "remoteFolder": r.Folder}
	}
	return s, nil
}

// Generate has no filesystem or Docker dependency. Each generated file represents
// one listener. Client identities are scoped to that listener.
func Generate(r GenerateRequest, panelPort int) (Generated, error) {
	r.Domain = strings.ToLower(strings.TrimSpace(r.Domain))
	r.Target = strings.ToLower(strings.TrimSpace(r.Target))
	if r.Security == "" {
		r.Security = "none"
	}
	if r.Listen == "" {
		r.Listen = "127.0.0.1"
	}
	spec, err := r.validate(panelPort)
	if err != nil {
		return Generated{}, err
	}
	g := Generated{Target: spec.Target, Filename: fmt.Sprintf("%s.%s", r.Tag, spec.Ext)}
	if spec.Target != "Xray" {
		return r.external(g)
	}
	settings, err := r.settings(&g)
	if err != nil {
		return Generated{}, err
	}
	in := object{"protocol": r.Protocol, "tag": r.Tag, "settings": settings}
	if r.Protocol != "tun" {
		in["listen"] = r.Listen
		in["port"] = r.Port
	}
	if r.Network != "" {
		stream, err := r.stream(&g)
		if err != nil {
			return Generated{}, err
		}
		in["streamSettings"] = stream
	}
	return g.withJSON(object{"inbounds": []object{in}})
}

func (g Generated) withJSON(v object) (Generated, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return Generated{}, err
	}
	g.Content = string(data) + "\n"
	return g, nil
}
