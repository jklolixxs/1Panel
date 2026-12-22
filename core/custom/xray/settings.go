package xray

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

func (c Identity) password() string {
	if c.Value != "" {
		return c.Value
	}
	return randomPassword()
}

func (c Identity) id() string {
	if c.Value != "" {
		return strings.ToLower(c.Value)
	}
	return uuid.NewString()
}

func (r GenerateRequest) networks() string {
	if r.AllowedNetwork != "" {
		return r.AllowedNetwork
	}
	if r.UDP {
		return "tcp,udp"
	}
	return "tcp"
}

func (r GenerateRequest) settings(g *Generated) (object, error) {
	s := object{}
	switch r.Protocol {
	case "shadowsocks":
		return r.shadowsocks()
	case "tunnel":
		return object{"rewriteAddress": r.Target, "rewritePort": r.TargetPort, "allowedNetwork": r.networks()}, nil
	case "wireguard", "tun", "masque":
		if r.MTU == 0 {
			r.MTU = 1420
			if r.Protocol == "tun" {
				r.MTU = defaults.TunMTU
			}
		}
		if r.MTU < 1280 || r.MTU > 65535 {
			return nil, errors.New("MTU 范围为 1280 至 65535。")
		}
		prefix, err := netip.ParsePrefix(r.Address)
		if err != nil || prefix.Addr().IsUnspecified() {
			return nil, errors.New("请填写接口地址和前缀长度，例如 10.14.0.1/24。")
		}
		if r.Protocol == "tun" {
			if !deviceName.MatchString(r.Device) {
				return nil, errors.New("请填写接口名，例如 xray0。")
			}
			return object{"name": r.Device, "mtu": r.MTU, "gateway": []string{r.Address}}, nil
		}
		s = object{"address": []string{r.Address}, "mtu": r.MTU}
		if r.Protocol == "wireguard" {
			priv, pub, err := keyPair(base64.StdEncoding)
			if err != nil {
				return nil, err
			}
			peers, err := r.peers(prefix)
			if err != nil {
				return nil, err
			}
			s["secretKey"] = priv
			g.PublicKey = pub
			s["peers"] = peers
			s["noKernelTun"] = true
			return s, nil
		}
	case "vless":
		s["decryption"] = "none"
		if r.Encryption {
			secret, pub, err := keyPair(base64.RawURLEncoding)
			if err != nil {
				return nil, err
			}
			s["decryption"] = "mlkem768x25519plus.native.600s." + secret
			g.Encryption = "mlkem768x25519plus.native.0rtt." + pub
		}
	case "hysteria":
		s["version"] = 2
	case "mixed":
		s["auth"] = "password"
		s["udp"] = r.UDP
	}
	clients := make([]object, 0, len(r.Clients))
	key := "clients"
	for _, c := range r.Clients {
		client := object{"email": c.Name}
		switch r.Protocol {
		case "vless", "vmess":
			client["id"] = c.id()
			if r.Vision {
				client["flow"] = "xtls-rprx-vision"
			}
		case "trojan":
			client["password"] = c.password()
		case "masque":
			client["pass"] = c.password()
		case "hysteria":
			client["auth"] = c.password()
		case "mixed", "http":
			key = "accounts"
			client = object{"user": c.Name, "pass": c.password()}
		default:
			return nil, errors.New("此协议没有可用的 Xray 入站生成器。")
		}
		clients = append(clients, client)
	}
	s[key] = clients
	return s, nil
}

func (r GenerateRequest) shadowsocks() (object, error) {
	if r.Method == "" {
		r.Method = defaults.SSMethod
	}
	if !slices.Contains(defaults.Methods, r.Method) {
		return nil, errors.New("请选择支持的 Shadowsocks 加密方法。")
	}
	modern := strings.HasPrefix(r.Method, "2022-")
	if modern && strings.Contains(r.Method, "chacha") && len(r.Clients) != 1 {
		return nil, errors.New("SS 2022 ChaCha20 只支持单用户，请改选 AES 或保留一位客户端。")
	}
	size := 32
	if strings.Contains(r.Method, "128") {
		size = 16
	}
	salt := func() string { return base64.StdEncoding.EncodeToString(randomBytes(size)) }
	users := make([]object, 0, len(r.Clients))
	for _, c := range r.Clients {
		user := object{"email": c.Name}
		if modern {
			if c.Value == "" {
				c.Value = salt()
			}
			decoded, err := base64.StdEncoding.DecodeString(c.Value)
			if err != nil || len(decoded) != size {
				return nil, fmt.Errorf("此方法需要 %d 字节的 Base64 密钥，可留空自动生成。", size)
			}
		} else {
			user["method"] = r.Method
		}
		user["password"] = c.password()
		users = append(users, user)
	}
	if len(users) == 1 {
		users[0]["method"] = r.Method
		users[0]["network"] = r.networks()
		return users[0], nil
	}
	s := object{"network": r.networks(), "clients": users}
	if modern {
		s["method"] = r.Method
		s["password"] = salt()
	}
	return s, nil
}

func (r GenerateRequest) peers(prefix netip.Prefix) ([]object, error) {
	var peers []object
	used := map[netip.Addr]bool{prefix.Addr(): true}
	for _, c := range r.Clients {
		raw, err := base64.StdEncoding.DecodeString(c.Value)
		if err != nil || len(raw) != 32 || string(raw) == strings.Repeat("\x00", 32) || base64.StdEncoding.EncodeToString(raw) != c.Value {
			return nil, errors.New("请填写对端提供的 32 字节 Base64 公钥。")
		}
		a, err := netip.ParseAddr(c.Address)
		if err != nil || !prefix.Contains(a) || used[a] || a.IsUnspecified() || a == prefix.Masked().Addr() {
			return nil, errors.New("对端 IP 必须在接口网段内，且与其他对端、接口地址不重复。")
		}
		used[a] = true
		peers = append(peers, object{"email": c.Name, "publicKey": c.Value, "allowedIPs": []string{netip.PrefixFrom(a, a.BitLen()).String()}})
	}
	return peers, nil
}

// External services are download-only. Their output never becomes an Xray
// fragment even when the external service itself uses a JSON config.
func (r GenerateRequest) external(g Generated) (Generated, error) {
	var b strings.Builder
	switch r.Protocol {
	case "tuic":
		users := make([]object, 0, len(r.Clients))
		for _, c := range r.Clients {
			users = append(users, object{"name": c.Name, "uuid": c.id(), "password": randomPassword()})
		}
		in := object{"type": "tuic", "tag": r.Tag, "listen": r.Listen, "listen_port": r.Port, "users": users,
			"tls": object{"enabled": true, "certificate_path": r.Certificate, "key_path": r.Key, "alpn": []string{"h3"}}}
		return g.withJSON(object{"inbounds": []object{in}})
	case "mtproto":
		if !domainOK(r.Domain) {
			return g, errors.New("MTProto 需要有效的域名。")
		}
		if len(r.Clients) != 1 || r.Clients[0].Value != "" {
			return g, errors.New("mtg 使用单个服务端密钥，请保留一位客户端并留空凭据。")
		}
		fmt.Fprintf(&b, "bind-to = %q\nsecret = %q\n", net.JoinHostPort(r.Listen, strconv.Itoa(r.Port)), "ee"+hex.EncodeToString(randomBytes(16))+hex.EncodeToString([]byte(r.Domain)))
	case "amneziawg":
		prefix, err := netip.ParsePrefix(r.Address)
		if err != nil || prefix.Addr().IsUnspecified() || r.MTU < 1280 || r.MTU > 1500 {
			return g, errors.New("请填写有效的接口网段和 1280 至 1500 的 MTU。")
		}
		peers, err := r.peers(prefix)
		if err != nil {
			return g, err
		}
		priv, pub, err := keyPair(base64.StdEncoding)
		if err != nil {
			return g, err
		}
		g.PublicKey = pub
		fmt.Fprintf(&b, "[Interface]\nAddress = %s\nListenPort = %d\nPrivateKey = %s\nMTU = %d\n", prefix.String(), r.Port, priv, r.MTU)
		b.WriteString("Jc = 4\nJmin = 40\nJmax = 120\nS1 = 32\nS2 = 48\n")
		for i, v := range randomBytes(4) {
			fmt.Fprintf(&b, "H%d = %d\n", i+1, 1000*(i+1)+int(v))
		}
		for _, p := range peers {
			fmt.Fprintf(&b, "\n[Peer]\nPublicKey = %s\nAllowedIPs = %s\n", p["publicKey"], p["allowedIPs"].([]string)[0])
		}
	default:
		return g, errors.New("不支持的独立服务。")
	}
	g.Content = b.String()
	return g, nil
}
