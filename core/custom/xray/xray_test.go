package xray

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func template() GenerateRequest {
	return GenerateRequest{Domain: "site.test", FrontPort: 8443, WebPort: 34443, XHTTPPort: 34081, Path: "/fixture.v1", Clients: []string{"one", "two"}}
}
func TestGenerator(t *testing.T) {
	for _, fragment := range []bool{true, false} {
		form := template()
		form.Fragment = fragment
		g, err := Generate(form, 28443)
		if err != nil {
			t.Fatal(err)
		}
		var obj struct {
			Inbounds []struct {
				Listen         string
				Settings       struct{ Clients []struct{ ID, Email string } }
				StreamSettings struct{ RealitySettings struct{ PrivateKey string } }
			}
			Outbounds []json.RawMessage
		}
		if json.Unmarshal([]byte(g.Content), &obj) != nil || len(obj.Inbounds) != 2 || fragment != (len(obj.Outbounds) == 0) {
			t.Fatal("invalid inbound template")
		}
		ids := map[string]bool{}
		for _, i := range obj.Inbounds {
			if len(i.Settings.Clients) != 2 || i.Listen != "127.0.0.1" {
				t.Fatal("client or scope mismatch")
			}
			for _, c := range i.Settings.Clients {
				if ids[c.ID] || c.ID == "" || c.Email == "" {
					t.Fatal("identity mismatch")
				}
				ids[c.ID] = true
			}
		}
		raw, err := base64.RawURLEncoding.DecodeString(obj.Inbounds[0].StreamSettings.RealitySettings.PrivateKey)
		if err != nil {
			t.Fatal(err)
		}
		priv, err := ecdh.X25519().NewPrivateKey(raw)
		if err != nil || base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()) != g.PublicKey {
			t.Fatal("public key mismatch")
		}
		if len(g.Clients) != 2 {
			t.Fatal("client count")
		}
		for i, c := range g.Clients {
			for j, doc := range []string{c.Vision, c.XHTTP} {
				if !json.Valid([]byte(doc)) || !strings.Contains(doc, obj.Inbounds[j].Settings.Clients[i].ID) ||
					strings.Contains(doc, obj.Inbounds[0].StreamSettings.RealitySettings.PrivateKey) ||
					strings.Contains(doc, obj.Inbounds[j].Settings.Clients[1-i].ID) {
					t.Fatal("client isolation")
				}
			}
		}
		m, err := mapping([]byte(g.Content), []byte(g.Content), "", 28443)
		if err != nil || m.Domain != form.Domain || m.Path != form.Path || m.ProxyVersion != 1 {
			t.Fatal("mapping", err)
		}
		rendered := render(Active{Revision: strings.Repeat("0", 64), Mapping: m, Origin: 18080, Link: Link{ConfDir: "/www/conf.d"}})
		for _, want := range []string{"127.0.0.1:34443 ssl proxy_protocol", "127.0.0.1:34081;", "^/fixture[.]v1(/|$)", "proxy_http_version 2;", "127.0.0.1:18080;"} {
			if !strings.Contains(rendered, want) {
				t.Fatal("gateway missing", want)
			}
		}
		if strings.Contains(rendered, obj.Inbounds[0].StreamSettings.RealitySettings.PrivateKey) {
			t.Fatal("secret exposed")
		}
	}
	for _, bad := range []func(*GenerateRequest){
		func(r *GenerateRequest) { r.Domain = "invalid.test;" },
		func(r *GenerateRequest) { r.Path = "/a;" },
		func(r *GenerateRequest) { r.WebPort = r.FrontPort },
		func(r *GenerateRequest) { r.WebPort = 28443 },
		func(r *GenerateRequest) { r.Clients = []string{"one", "one"} },
	} {
		r := template()
		bad(&r)
		if _, err := Generate(r, 28443); err == nil {
			t.Fatal("accepted bad template")
		}
	}
}

func TestCommentsAndRouting(t *testing.T) {
	v := []byte(`// comments
 {"inbounds":[{"port":"443","protocol":"vless","streamSettings":{"security":"reality","realitySettings":{"dest":"127.0.0.1:34443","serverNames":["site.test"],"xver":2}}}]}`)
	x := []byte(`{"url":"https://example.test/a/*b*/","inbounds":[/* more */{"protocol":"vless","listen":"127.0.0.1","port":34081,"streamSettings":{"network":"xhttp","xhttpSettings":{"path":"/x","host":"site.test"}}}]}`)
	m, err := mapping(v, x, "", 28443)
	if err != nil || m.ProxyVersion != 2 || m.WebPort != 34443 || m.FrontPort != 443 {
		t.Fatal(err)
	}
	withHash := []byte("# test\n" + strings.ReplaceAll(string(x), "/a/*b*/", "/a#b/*c*/") + " # tail")
	plain, err := jsonObject(withHash)
	if err != nil || !strings.Contains(string(plain), "/a#b/*c*/") {
		t.Fatal("comment stripping changed URL")
	}
	for _, p := range []string{"x", "/x/", "/x?ed=32", "/x/?v=1"} {
		alternate := strings.NewReplacer("/x", p, "xhttp", "splithttp").Replace(string(x))
		got, err := mapping(v, []byte(alternate), "site.test", 28443)
		if err != nil || got.Path != "/x" {
			t.Fatalf("path %q failed: %v", p, err)
		}
	}
	for _, bad := range []string{"null", "[]", "{} /*", `{"v":}`, "{}{}", "// no object"} {
		if _, err := jsonObject([]byte(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, replace := range [][2]string{{"/x", "/x;"}, {"site.test", "other.test"}, {"127.0.0.1", "0.0.0.0"}, {"34081", "34443"}} {
		if _, err := mapping(v, []byte(strings.ReplaceAll(string(x), replace[0], replace[1])), "", 28443); err == nil {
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
		conf := render(Active{WebVersion: version, Upstream: tc.upstream, Revision: strings.Repeat("1", 64), Mapping: Mapping{Domain: "site.test", Path: "/demo", WebPort: 34443, XHTTPPort: 34081, ProxyVersion: 1}})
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
