package xray

import (
	"crypto/ecdh"
	"crypto/rand"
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

type GenerateRequest struct {
	Domain    string   `json:"domain"`
	FrontPort int      `json:"frontPort"`
	WebPort   int      `json:"webPort"`
	XHTTPPort int      `json:"xhttpPort"`
	Path      string   `json:"path"`
	Public    bool     `json:"public"`
	Fragment  bool     `json:"fragment"`
	Clients   []string `json:"clients"`
}

type ClientConfig struct {
	Name   string `json:"name"`
	Vision string `json:"vision"`
	XHTTP  string `json:"xhttp"`
}

type Generated struct {
	Clients   []ClientConfig `json:"clients"`
	Content   string         `json:"content"`
	PublicKey string         `json:"publicKey"`
}

var (
	hostname   = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	route      = regexp.MustCompile(`^/[a-zA-Z0-9_-]+([./][a-zA-Z0-9_-]+)*$`)
	clientName = regexp.MustCompile(`^[a-zA-Z0-9_.@+-]{1,48}$`)
)

func (r GenerateRequest) validate(panelPort int) error {
	if len(r.Domain) > 253 || !hostname.MatchString(r.Domain) || net.ParseIP(r.Domain) != nil {
		return errors.New("请填写业务域名，不含协议、端口或路径。")
	}
	if len(r.Path) > 160 || !route.MatchString(r.Path) {
		return errors.New("XHTTP 路径应以 / 开头，仅包含字母、数字、点、下划线、短横线和路径分隔符。")
	}
	seen := map[int]bool{panelPort: true}
	for i, n := range []int{r.FrontPort, r.WebPort, r.XHTTPPort} {
		if seen[n] || n > 65535 || (n < 1024 && !(i == 0 && n == 443)) {
			return errors.New("入口可用 443 或高端口，内部端口须在 1024 到 65535 之间，端口不能重复或占用管理端口。")
		}
		seen[n] = true
	}
	return nil
}

func Generate(r GenerateRequest, panelPort int) (Generated, error) {
	r.Domain = strings.ToLower(strings.TrimSpace(r.Domain))
	if r.Path == "" {
		r.Path = "/" + strings.ReplaceAll(uuid.NewString(), "-", "")
	} else {
		r.Path = strings.TrimSuffix(r.Path, "/")
	}
	if err := r.validate(panelPort); err != nil {
		return Generated{}, err
	}
	if len(r.Clients) == 0 || len(r.Clients) > 100 {
		return Generated{}, errors.New("请添加 1 到 100 个客户端。")
	}
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return Generated{}, errors.New("无法生成密钥。")
	}
	sid := make([]byte, 8)
	rand.Read(sid)
	key := base64.RawURLEncoding.EncodeToString
	publicKey := key(priv.PublicKey().Bytes())
	var clients []ClientConfig
	var vision, xhttp []object
	for i, name := range r.Clients {
		if !clientName.MatchString(name) || slices.Contains(r.Clients[:i], name) {
			return Generated{}, errors.New("客户端名称须唯一，限 48 个英文字符、数字或 _ . @ + -。")
		}
		vID, xID := uuid.NewString(), uuid.NewString()
		clients = append(clients, ClientConfig{
			Name:   name,
			Vision: clientJSON(r, vID, publicKey, hex.EncodeToString(sid)),
			XHTTP:  clientJSON(r, xID, "", ""),
		})
		vision = append(vision, object{"email": name + "-vision", "id": vID, "flow": "xtls-rprx-vision"})
		xhttp = append(xhttp, object{"email": name + "-xhttp", "id": xID})
	}
	listen := "127.0.0.1"
	if r.Public {
		listen = "0.0.0.0"
	}
	result := object{"inbounds": []object{
		{"tag": "vision", "listen": listen, "port": r.FrontPort, "protocol": "vless",
			"settings": object{"clients": vision, "decryption": "none"},
			"streamSettings": object{"network": "raw", "security": "reality",
				"realitySettings": object{"target": fmt.Sprintf("127.0.0.1:%d", r.WebPort), "xver": 1, "serverNames": []string{r.Domain}, "privateKey": key(priv.Bytes()), "shortIds": []string{hex.EncodeToString(sid)}}}},
		{"tag": "xhttp", "listen": "127.0.0.1", "port": r.XHTTPPort, "protocol": "vless",
			"settings": object{"clients": xhttp, "decryption": "none"},
			"streamSettings": object{"network": "xhttp", "security": "none",
				"sockopt":       object{"trustedXForwardedFor": []string{"X-Forwarded-For"}},
				"xhttpSettings": object{"host": r.Domain, "path": r.Path, "mode": "auto"}}},
	}}
	if !r.Fragment {
		result["log"] = object{"access": "none", "loglevel": "warning"}
		result["outbounds"] = []object{{"tag": "direct", "protocol": "freedom", "settings": object{
			"finalRules": []object{{"action": "block", "ip": []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4", "240.0.0.0/4", "::/128", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8"}}},
		}}}
	}
	data, err := json.MarshalIndent(result, "", "  ")
	return Generated{Content: string(data) + "\n", PublicKey: publicKey, Clients: clients}, err
}

type object = map[string]any

// Client files contain one identity, never the server private key or other users.
func clientJSON(r GenerateRequest, id, publicKey, shortID string) string {
	user := object{"id": id, "encryption": "none"}
	var stream object
	if publicKey != "" {
		user["flow"] = "xtls-rprx-vision"
		stream = object{"network": "raw", "security": "reality", "realitySettings": object{
			"serverName": r.Domain, "fingerprint": "chrome", "password": publicKey, "shortId": shortID,
		}}
	} else {
		stream = object{"network": "xhttp", "security": "tls", "xhttpSettings": object{"host": r.Domain, "path": r.Path, "mode": "auto"},
			"tlsSettings": object{"serverName": r.Domain, "alpn": []string{"h2"}}}
	}
	address := r.Domain
	if !r.Public {
		address = "127.0.0.1"
	}
	doc := object{
		"log":       object{"loglevel": "warning", "access": "none"},
		"inbounds":  []object{{"listen": "127.0.0.1", "port": 10808, "protocol": "socks", "settings": object{"auth": "noauth"}}},
		"outbounds": []object{{"protocol": "vless", "settings": object{"vnext": []object{{"address": address, "port": r.FrontPort, "users": []object{user}}}}, "streamSettings": stream}},
	}
	data, _ := json.MarshalIndent(doc, "", "  ")
	return string(data) + "\n"
}

// Decode routing fields only. Credentials and unrelated sections never enter
// an OpenResty preview or a saved binding.
type inbound struct {
	Protocol, Listen string
	Port             json.RawMessage
	StreamSettings   struct {
		Security, Network string
		RealitySettings   struct {
			Target, Dest string
			ServerNames  []string
			Xver         int
		}
		XHTTPSettings, SplitHTTPSettings *xhttpOptions
		Sockopt                          struct{ TrustedXForwardedFor []string }
	}
}

type xhttpOptions struct{ Host, Path, Mode string }

func pick(data []byte, kind string) (inbound, error) {
	doc, err := jsonObject(data)
	if err != nil {
		return inbound{}, err
	}
	var config struct{ Inbounds []json.RawMessage }
	if json.Unmarshal(doc, &config) != nil {
		return inbound{}, errFormat
	}
	var hits []inbound
	for _, raw := range config.Inbounds {
		var i inbound
		if json.Unmarshal(raw, &i) != nil || i.Protocol != "vless" {
			continue
		}
		s := i.StreamSettings
		if kind == "REALITY" && s.Security == "reality" || kind == "XHTTP" && (s.Network == "xhttp" || s.Network == "splithttp") {
			hits = append(hits, i)
		}
	}
	if len(hits) != 1 {
		return inbound{}, fmt.Errorf("所选配置需包含一个 VLESS %s 入站，当前识别到 %d 个。", kind, len(hits))
	}
	return hits[0], nil
}

func port(raw json.RawMessage) int {
	n, _ := strconv.Atoi(strings.Trim(string(raw), `"`))
	return n
}

type Mapping struct {
	Domain       string `json:"domain"`
	FrontPort    int    `json:"frontPort"`
	WebPort      int    `json:"webPort"`
	XHTTPPort    int    `json:"xhttpPort"`
	ProxyVersion int    `json:"proxyVersion"`
	Path         string `json:"-"`
	Mode         string `json:"-"`
	ForwardIP    bool   `json:"-"`
}

func mapping(v, x []byte, domain string, panelPort int) (Mapping, error) {
	var m Mapping
	vision, err := pick(v, "REALITY")
	if err != nil {
		return m, err
	}
	xhttp, err := pick(x, "XHTTP")
	if err != nil {
		return m, err
	}
	r := vision.StreamSettings.RealitySettings
	target := r.Target
	if target == "" {
		target = r.Dest
	}
	host, p, err := net.SplitHostPort(target)
	if err != nil || host != "127.0.0.1" || r.Xver < 0 || r.Xver > 2 {
		return m, errors.New("REALITY 的 target 或 dest 须指向 127.0.0.1 的高端口，xver 支持 0、1 或 2。")
	}
	s := xhttp.StreamSettings
	if xhttp.Listen != "127.0.0.1" || (s.Security != "" && s.Security != "none") {
		return m, errors.New("XHTTP 需在 127.0.0.1 回环地址使用明文传输。")
	}
	options := s.XHTTPSettings
	if options == nil {
		options = s.SplitHTTPSettings
	}
	if options == nil {
		return m, errors.New("所选 XHTTP 入站缺少路径配置。")
	}
	h := strings.ToLower(options.Host)
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		domain = h
	}
	if domain == "" && len(r.ServerNames) == 1 {
		domain = strings.ToLower(r.ServerNames[0])
	}
	if (h != "" && h != domain) || !slices.ContainsFunc(r.ServerNames, func(n string) bool { return strings.EqualFold(n, domain) }) {
		return m, errors.New("业务域名需要同时匹配 REALITY 的 serverNames 和 XHTTP 的 host。")
	}
	web, _ := strconv.Atoi(p)
	// Xray uses a trailing slash for session IDs and ignores the URL query
	// when matching a request. The gateway only needs the path component.
	prefix, _, _ := strings.Cut(options.Path, "?")
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix != "" && !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	m = Mapping{Domain: domain, FrontPort: port(vision.Port), WebPort: web,
		XHTTPPort: port(xhttp.Port), ProxyVersion: r.Xver, Path: prefix, Mode: options.Mode,
		ForwardIP: len(s.Sockopt.TrustedXForwardedFor) > 0}
	return m, (GenerateRequest{Domain: domain, FrontPort: m.FrontPort, WebPort: web, XHTTPPort: m.XHTTPPort, Path: m.Path}).validate(panelPort)
}
