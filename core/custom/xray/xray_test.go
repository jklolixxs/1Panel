package xray

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func entryForm() GenerateRequest {
	return GenerateRequest{Protocol: "vless", Tag: "VLESS_Reality_Vision", Domain: "site.test", Port: 443, Listen: "0.0.0.0", Target: "127.0.0.1", TargetPort: 34443, Xver: 1, Network: "raw", Security: "reality", Vision: true, Clients: []Identity{{Name: "one"}, {Name: "two"}}}
}

func webForm(network string) GenerateRequest {
	r := GenerateRequest{Protocol: "vless", Tag: "backend-" + network, Listen: "127.0.0.1", Port: 30443, Path: "/fixture.v1", Network: network, Security: "none", Clients: []Identity{{Name: "one"}}}
	if network == "grpc" {
		r.Path = "demo.service"
	}
	return r
}

func sampleCertificate(t *testing.T, domains ...string) ([]byte, []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: domains[0]}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), DNSNames: domains, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	raw, err := x509.CreateCertificate(rand.Reader, &cert, &cert, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})
}

func TestGenerator(t *testing.T) {
	r := entryForm()
	g, err := Generate(r, 28443)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Inbounds []struct {
			Settings struct {
				Clients []struct{ ID, Email, Flow string }
			}
			StreamSettings struct{ RealitySettings struct{ PrivateKey string } }
		}
	}
	if json.Unmarshal([]byte(g.Content), &doc) != nil || len(doc.Inbounds) != 1 {
		t.Fatal("not a single fragment")
	}
	in := doc.Inbounds[0]
	u := in.Settings.Clients
	if len(u) != 2 || u[0].Email != "one" || u[1].Email != "two" || u[0].ID == "" || u[0].ID == u[1].ID || u[0].Flow != "xtls-rprx-vision" {
		t.Fatal("client identity")
	}
	raw, err := base64.RawURLEncoding.DecodeString(in.StreamSettings.RealitySettings.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()) != g.PublicKey {
		t.Fatal("key pair")
	}
	for _, bad := range []func(*GenerateRequest){
		func(r *GenerateRequest) { r.Domain = "bad.test;" },
		func(r *GenerateRequest) { r.Port = 28443 },
		func(r *GenerateRequest) { r.TargetPort = 443 },
		func(r *GenerateRequest) { r.TargetPort = 28443 },
		func(r *GenerateRequest) { r.Clients[1].Name = "One" },
		func(r *GenerateRequest) { r.Network = "ws" },
		func(r *GenerateRequest) { r.Protocol = "trojan" },
		func(r *GenerateRequest) { r.Clients[0].Value = "not valid" },
		func(r *GenerateRequest) { r.Tag = "../../file" },
		func(r *GenerateRequest) { r.Security = "tls" },
		func(r *GenerateRequest) { r.Security = "unknown" },
	} {
		f := entryForm()
		bad(&f)
		if _, err := Generate(f, 28443); err == nil {
			t.Fatal("accepted invalid form")
		}
	}
}

func sampleRequest(t *testing.T, p Protocol, n Transport, security string) GenerateRequest {
	t.Helper()
	r := webForm(n.Network)
	r.Security = security
	r.Protocol = p.ID
	r.Tag = "node-" + r.Protocol
	r.Domain = "site.test"
	r.Target = "127.0.0.1"
	r.TargetPort = 24443
	r.Certificate = "/etc/ssl/site.pem"
	r.Key = "/etc/ssl/site.key"
	r.Method = "2022-blake3-aes-128-gcm"
	r.Device = "test0"
	r.MTU = 1380
	r.Address = "10.14.0.1/24"
	if n.Network == "xdrive" {
		r.Encryption = true
		r.Folder = "/data/local"
	}
	if p.ID == "wireguard" || p.ID == "amneziawg" {
		_, pub, err := keyPair(base64.StdEncoding)
		if err != nil {
			t.Fatal(err)
		}
		r.Clients[0].Value = pub
		r.Clients[0].Address = "10.14.0.2"
	}
	if p.ID == "tun" || p.ID == "tunnel" {
		r.Clients = nil
	}
	return r
}

// Optional external checks always use fresh, synthetic in-memory examples.
// Never load the operator's confdir or start a listener.
func TestProtocolMatrix(t *testing.T) {
	chain, key := sampleCertificate(t, "site.test")
	cert := filepath.ToSlash(filepath.Join(t.TempDir(), "site.pem"))
	if err := os.WriteFile(cert, chain, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cert+".key", key, 0600); err != nil {
		t.Fatal(err)
	}
	if len(protocols) != 14 {
		t.Fatalf("unexpected number of supported protocols %d", len(protocols))
	}
	for _, p := range protocols {
		for _, n := range p.Networks {
			for _, security := range n.Security {
				t.Run(p.ID+"-"+n.Network+"-"+security, func(t *testing.T) {
					r := sampleRequest(t, p, n, security)
					g, err := Generate(r, 28443)
					if err != nil {
						t.Fatal(err)
					}
					if g.Content == "" || !strings.HasSuffix(g.Filename, "."+p.Ext) || g.Target != p.Target {
						t.Fatal("empty or incorrect output")
					}
					if p.Target != "Xray" {
						if p.Ext == "json" && !json.Valid([]byte(g.Content)) {
							t.Fatal("invalid external config")
						}
						return
					}
					var doc map[string][]object
					if err := json.Unmarshal([]byte(g.Content), &doc); err != nil || len(doc) != 1 || len(doc["inbounds"]) != 1 || doc["inbounds"][0]["protocol"] != p.ID {
						t.Fatal("wrong fragment shape")
					}
					if !r.Encryption {
						checkSample(t, strings.NewReplacer(r.Certificate, cert, r.Key, cert+".key").Replace(g.Content))
					}
				})
			}
		}
	}
}

func TestCommentsAndRouting(t *testing.T) {
	v := []byte(`// comments
 {"inbounds":[{"port":"443","protocol":"vless","streamSettings":{"security":"reality","realitySettings":{"dest":"127.0.0.1:34443","serverNames":["site.test"],"xver":2}}}]}`)
	x := []byte(`{"url":"https://example.test/a/*b*/","inbounds":[/* more */{"protocol":"vless","listen":"127.0.0.1","port":34081,"streamSettings":{"network":"xhttp","xhttpSettings":{"path":"/x","host":"site.test"}}}]}`)
	n, err := parseNodes("v.json", v)
	if err != nil || len(n) != 1 || n[0].Role != "entry" || n[0].Xver != 2 || n[0].WebPort != 34443 || n[0].Port != 443 {
		t.Fatal(err)
	}
	plain, err := jsonObject([]byte("# test\n" + strings.ReplaceAll(string(x), "/a/*b*/", "/a#b/*c*/") + " # tail"))
	if err != nil || !strings.Contains(string(plain), "/a#b/*c*/") {
		t.Fatal("comment stripping changed URL")
	}
	for _, p := range []string{"x", "/x/", "/x?ed=32", "/x/?v=1"} {
		alternate := strings.NewReplacer("/x", p, "xhttp", "splithttp").Replace(string(x))
		got, err := parseNodes("x.json", []byte(alternate))
		if err != nil || len(got) != 1 || got[0].Path != "/x" || got[0].Role != "web" {
			t.Fatalf("path %q failed: %v", p, err)
		}
	}
	for _, bad := range []string{"null", "[]", "{} /*", `{"v":}`, "{}{}", "// no object"} {
		if _, err := jsonObject([]byte(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, replace := range [][2]string{{"/x", "/x;"}, {"127.0.0.1", "0.0.0.0"}, {"34081", "443"}} {
		nodes, err := parseNodes("x.json", []byte(strings.ReplaceAll(string(x), replace[0], replace[1])))
		if err == nil && nodes[0].Role == "web" {
			t.Fatal("unsafe mapping")
		}
	}
}

func TestWebVersions(t *testing.T) {
	for _, tc := range []struct{ version, upstream, listen string }{
		{"1.21.4.3", "1.1", "ssl http2 proxy_protocol;"},
		{"1.27.1.2", "1.1", "ssl proxy_protocol;\n    http2 on;"},
		{"1.29.3", "1.1", "ssl proxy_protocol;\n    http2 on;"},
		{"1.29.4", "2", "ssl proxy_protocol;\n    http2 on;"},
		{"1.31.9.1", "2", "ssl proxy_protocol;\n    http2 on;"},
	} {
		s := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
			if strings.Join(args, " ") != "exec official nginx -v" {
				t.Fatal("unexpected Docker arguments")
			}
			return []byte("nginx version: openresty/" + tc.version + "\n"), nil
		}}
		version, err := s.version(context.Background(), Container{ID: "official"})
		if err != nil || version != tc.version || atLeast(version, 29, 4) != (tc.upstream == "2") {
			t.Fatal(tc.version, err)
		}
		conf := render(Active{WebVersion: version, Upstream: tc.upstream, Revision: strings.Repeat("1", 64), Mapping: Mapping{WebPort: 34443, ProxyVersion: 1}, Hosts: []virtualHost{{Domain: "site.test", Routes: []node{{Network: "xhttp", Path: "/demo", Port: 34081}}}}})
		if !strings.Contains(conf, tc.listen) || !strings.Contains(conf, "proxy_http_version "+tc.upstream+";") ||
			!strings.Contains(conf, `proxy_set_header X-Forwarded-For "";`) {
			t.Fatal("incorrect directives", tc.version)
		}
	}
}

func TestDockerResolution(t *testing.T) {
	id := strings.Repeat("a", 64)
	raw := `[{"Id":"` + id + `","Name":"/custom","Path":"/usr/local/bin/xray","Args":["run","-confdir","/etc/xray/"],"Config":{"Env":["SECRET=not-for-output"],"Image":"vendor/core"},"HostConfig":{"NetworkMode":"host"},"Mounts":[{"Source":"/srv/demo project/xray","Destination":"/etc/xray","Type":"bind","RW":false},{"Source":"/etc/localtime","Destination":"/etc/localtime","Type":"bind"}]}]`
	svc := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
		if strings.Join(args, " ") != "inspect --type container "+id {
			t.Fatal("unexpected docker call")
		}
		return []byte(raw), nil
	}}
	c, err := svc.container(context.Background(), id, "xray")
	if err != nil || len(c.Mounts) != 1 || c.Paths[0] != "/etc/xray" {
		t.Fatal(err)
	}
	result, _ := json.Marshal(c)
	if strings.Contains(string(result), "SECRET") {
		t.Fatal("environment leaked")
	}
	_, inner, outer, err := c.resolve("/srv/demo project/xray/v.json", true)
	if err != nil || inner != "/etc/xray/v.json" || outer != "/srv/demo project/xray/v.json" {
		t.Fatal(inner, outer, err)
	}
	for _, p := range []string{"../x.json", "/etc/xray/../x.json", "/etc/xray2/a.json", "/etc/localtime", "/etc/xray//foo", "/etc/xray/a\nb"} {
		if _, _, _, err := c.resolve(p, false); err == nil {
			t.Fatal(p)
		}
	}
	c.Mounts = append(c.Mounts, Mount{Source: "/srv/elsewhere.json", Destination: inner, Type: "bind"})
	if _, _, _, err := c.resolve(outer, true); err == nil {
		t.Fatal("nested mount not detected")
	}
	c.Paths = []string{"/etc/xray/single.json"}
	if _, _, _, err := c.resolve("/etc/xray", false); err == nil {
		t.Fatal("widened single-file scope")
	}
	if _, _, _, err := c.resolve(c.Paths[0], false); err != nil {
		t.Fatal(err)
	}
}

func checkSample(t *testing.T, content string) {
	t.Helper()
	bin := os.Getenv("XRAY_TEST_BINARY")
	if bin == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run", "-test", "-format", "json", "-c", "stdin:")
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_CONFDIR=", "xray.location.confdir=")
	cmd.Stdin = strings.NewReader(content)
	if err := cmd.Run(); err != nil {
		t.Errorf("offline sample check failed: %v", err)
	}
}

func TestShadowsocksUsers(t *testing.T) {
	for _, method := range defaults.Methods {
		t.Run(method, func(t *testing.T) {
			r := webForm("raw")
			r.Protocol = "shadowsocks"
			r.Method = method
			r.UDP = true
			for _, name := range []string{"one", "two"} {
				if name == "two" {
					r.Clients = append(r.Clients, Identity{Name: name})
				}
				g, err := Generate(r, 28443)
				if name == "two" && strings.HasPrefix(method, "2022-") && strings.Contains(method, "chacha") {
					if err == nil {
						t.Fatal("SS2022 ChaCha20 multiuser accepted")
					}
					continue
				}
				if err != nil {
					t.Fatal(name, err)
				}
				var doc struct {
					Inbounds []struct {
						Settings struct {
							Method, Password, Network string
							Clients                   []struct{ Email, Method, Password string }
						}
					}
				}
				if err = json.Unmarshal([]byte(g.Content), &doc); err != nil || len(doc.Inbounds) != 1 {
					t.Fatal("fragment", err)
				}
				v := doc.Inbounds[0].Settings
				if v.Network != "tcp,udp" {
					t.Fatal("wrong network")
				}
				if name == "one" {
					if len(v.Clients) != 0 || v.Password == "" || v.Method != method {
						t.Fatal("invalid single user")
					}
				} else {
					if len(v.Clients) != 2 || v.Clients[0].Password == v.Clients[1].Password || v.Clients[0].Email != "one" || v.Clients[1].Email != "two" {
						t.Fatal("invalid multi user")
					}
					if strings.HasPrefix(method, "2022-") {
						if v.Method != method || v.Password == "" || v.Clients[0].Method != "" {
							t.Fatal("2022 identity fields")
						}
					} else if v.Clients[0].Method != method {
						t.Fatal("legacy per-client method")
					}
				}
				checkSample(t, g.Content)
			}
		})
	}
}

func TestXHTTPModesAndMultipleCredentials(t *testing.T) {
	for _, mode := range defaults.XHTTPModes {
		t.Run(mode, func(t *testing.T) {
			r := webForm("xhttp")
			r.Mode = mode
			r.Clients = append(r.Clients, Identity{Name: "two"})
			g, err := Generate(r, 28443)
			if err != nil {
				t.Fatal(err)
			}
			nodes, err := parseNodes("01.json", []byte(g.Content))
			if err != nil || len(nodes) != 1 || nodes[0].Mode != mode || nodes[0].Role != "web" {
				t.Fatal("mode", err)
			}
			checkSample(t, g.Content)
		})
	}
	for _, p := range []string{"http", "mixed", "vmess", "trojan"} {
		t.Run(p, func(t *testing.T) {
			r := webForm("raw")
			r.Protocol = p
			key := "clients"
			if p == "http" || p == "mixed" {
				r.Network = ""
				key = "accounts"
			}
			r.Clients = append(r.Clients, Identity{Name: "two"})
			g, err := Generate(r, 28443)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Inbounds []struct{ Settings map[string]json.RawMessage }
			}
			var users []object
			if json.Unmarshal([]byte(g.Content), &doc) != nil || len(doc.Inbounds) != 1 || json.Unmarshal(doc.Inbounds[0].Settings[key], &users) != nil || len(users) != 2 {
				t.Fatal("wrong credential count")
			}
			checkSample(t, g.Content)
		})
	}
}

func TestTransportSelections(t *testing.T) {
	for _, proto := range []string{"shadowsocks", "tunnel"} {
		for _, network := range []string{"tcp", "udp", "tcp,udp"} {
			t.Run(proto+"-"+network, func(t *testing.T) {
				r := webForm("raw")
				r.Protocol = proto
				r.AllowedNetwork = network
				r.Method = defaults.SSMethod
				if proto == "tunnel" {
					r.Network = ""
					r.Target = "127.0.0.1"
					r.TargetPort = 23555
					r.Clients = nil
				}
				g, err := Generate(r, 28443)
				if err != nil {
					t.Fatal(err)
				}
				v, err := parseNodes("one.json", []byte(g.Content))
				if err != nil || len(v) != 1 || v[0].Transport != network {
					t.Fatal("network", err)
				}
				checkSample(t, g.Content)
			})
		}
	}
	for _, legacy := range []string{`"tcp,udp"`, `["tcp","udp"]`} {
		raw := `{"inbounds":[{"protocol":"tunnel","settings":{"network":` + legacy + `}}]}`
		nodes, err := parseNodes("old.json", []byte(raw))
		if err != nil || len(nodes) != 1 || nodes[0].Transport != "tcp,udp" {
			t.Fatal("legacy network list", err)
		}
	}
	r := entryForm()
	r.Protocol = "shadowsocks"
	r.Vision = false
	r.AllowedNetwork = "tcp,udp"
	if _, err := Generate(r, 28443); err == nil {
		t.Fatal("UDP REALITY accepted")
	}
}
