package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

func demoSites(t *testing.T) (Service, Workspace, Inventory, Link, report) {
	t.Helper()
	var names []string
	i := Inventory{HTTPPort: 80, HTTPSPort: 443}
	w := Workspace{Token: "mounted", container: Container{Network: "host", State: "running"}}
	l := Link{Token: w.Token, ConfDir: "/etc/nginx/conf.d", Entry: nodeRef{"entry.json", "VLESS_Reality_Vision"}}
	for j := 1; j <= 7; j++ {
		name := fmt.Sprintf("s%d.test", j)
		if j == 1 {
			name = "site.test"
		}
		names = append(names, name)
		i.Websites = append(i.Websites, Website{ID: uint(j), PrimaryDomain: name, Type: []string{"runtime", "static", "proxy"}[j%3], Status: "Running", Protocol: "HTTP"})
		i.Sites = append(i.Sites, Site{ID: uint(j + 100), WebsiteID: uint(j), Domain: name, Port: 8080})
		l.Domains = append(l.Domains, HostBinding{Domain: name, WebsiteID: uint(j), SiteID: uint(j + 100), CertID: 5})
	}
	for j, name := range []string{"alias.test", "www.site.test"} {
		names = append(names, name)
		i.Sites = append(i.Sites, Site{ID: uint(120 + j), Domain: name, WebsiteID: 1, Port: 8080})
		l.Domains = append(l.Domains, HostBinding{Domain: name, WebsiteID: 1, SiteID: uint(120 + j), CertID: 5})
	}
	cert, key := sampleCertificate(t, names...)
	i.Certificates = []Certificate{{ID: 5, Names: names, Fingerprint: hash(cert), Until: time.Now().Add(time.Hour).UnixMilli()}}
	s := Service{PanelPort: 20000, Certificate: func(id uint) ([]byte, []byte, error) {
		if id != 5 {
			return nil, nil, errChanged
		}
		return cert, key, nil
	}}
	r := report{files: map[string]string{}}
	ws := webForm("ws")
	ws.Port++
	for j, req := range []GenerateRequest{entryForm(), webForm("xhttp"), ws, webForm("grpc"), webForm("httpupgrade")} {
		if j > 2 {
			req.Port += j
		}
		name := []string{"entry.json", "x.json", "ws.json", "g.json", "upgrade.json"}[j]
		g, err := Generate(req, 20000)
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := parseNodes(name, []byte(g.Content))
		if err != nil || len(nodes) != 1 {
			t.Fatal(err)
		}
		if err = r.add(nodes[0]); err != nil {
			t.Fatal(err)
		}
		r.Nodes = append(r.Nodes, nodes[0])
		r.files[name] = hash([]byte(g.Content))
	}
	return s, w, i, l, r
}

func TestMultiWebsitePlan(t *testing.T) {
	s, w, i, l, r := demoSites(t)
	build := func() (plan, error) { return s.plan(w, l, "/conf.d", "1.27.1.2", i, r) }
	p, err := build()
	if err != nil || len(p.Hosts) != 9 || !strings.Contains(p.Config, "ssl_reject_handshake on;") || !strings.Contains(p.Config, "return 421;") {
		t.Fatal("website-only plan", err)
	}
	for _, h := range p.Hosts {
		if h.Origin != 8080 || len(h.Routes) != 0 || strings.Count(p.Config, "server_name "+h.Domain+";") != 1 {
			t.Fatal("unexpected site mapping")
		}
	}
	if raw, _ := json.Marshal(p.Preview); strings.Contains(string(raw), "PRIVATE KEY") || strings.Contains(string(raw), "clients") || strings.Contains(string(raw), "decryption") {
		t.Fatal("preview contains secrets")
	}
	l.Domains[0].Routes = []nodeRef{r.Nodes[1].nodeRef, r.Nodes[3].nodeRef}
	l.Domains[1].Routes = []nodeRef{r.Nodes[2].nodeRef}
	l.Domains[2].Routes = []nodeRef{r.Nodes[4].nodeRef}
	p2, err := build()
	if err != nil || p2.Revision == p.Revision || strings.Count(p2.Config, "location = /fixture.v1") != 2 || !strings.Contains(p2.Config, "grpc_pass grpc://127.0.0.1:") {
		t.Fatal("independent paths", err)
	}
	if len(p2.SourceFiles) != 5 {
		t.Fatal("selected hashes missing")
	}
	subset := p2.Link
	subset.Domains = subset.Domains[1:]
	trusted := report{files: p2.SourceFiles}
	if selectedHash(subset, trusted) != selectedHash(subset, r) {
		t.Fatal("removed site affected remaining source hashes")
	}
	r.files["ws.json"] = "external"
	if selectedHash(subset, trusted) == selectedHash(subset, r) {
		t.Fatal("accepted unrelated edit")
	}
	l.Domains[0].Routes = append(l.Domains[0].Routes, r.Nodes[2].nodeRef)
	if _, err = build(); err == nil {
		t.Fatal("overlapping paths accepted")
	}
	l.Domains[0].Routes = nil
	l.Domains[0].SiteID = 999
	if _, err = build(); err == nil {
		t.Fatal("recreated domain accepted")
	}
	l.Domains = l.Domains[1:]
	if _, err = build(); err == nil || !strings.Contains(err.Error(), "服务名") {
		t.Fatal("last fallback not protected")
	}
	l.Entry = nodeRef{}
	if _, err = build(); err == nil {
		t.Fatal("no entry")
	}
	if pathOverlap("/data", "/data-2") || !pathOverlap("/data", "/data/one") || !pathOverlap("/demo/", "/demo") {
		t.Fatal("path boundaries")
	}
}

func TestWebsiteSourcesAndImpact(t *testing.T) {
	_, _, i, l, _ := demoSites(t)
	for j := 0; j < 5; j++ {
		i.Websites[j].Protocol = "HTTPS"
		i.Sites[j].Port = 80
	}
	if got := i.affected(); len(got) != 7 || !slices.Contains(got, "s5.test") {
		t.Fatalf("missed shared TCP listener %v", got)
	}
	if _, _, err := i.source(l.Domains[0]); err == nil {
		t.Fatal("redirecting HTTP accepted")
	}
	i.Websites[0].HttpConfig = "HTTPAlso"
	if port, secure, err := i.source(l.Domains[0]); err != nil || secure || port != 80 {
		t.Fatal("HTTP and HTTPS", err)
	}
	i.Sites[0].Port = 8443
	if _, secure, err := i.source(l.Domains[0]); err != nil || !secure {
		t.Fatal("promoted HTTPS port")
	}
	i.Websites[0].Status = "Stopped"
	if _, _, err := i.source(l.Domains[0]); err == nil {
		t.Fatal("stopped site accepted")
	}
	if _, _, err := i.source(HostBinding{Domain: "site.test"}); err != nil {
		t.Fatal("built-in fallback")
	}
}

func TestWebsitePreflightPaths(t *testing.T) {
	dump := `# configuration file /etc/nginx/site.conf:
server { listen 127.0.0.1:8080; server_name site.test; location /assets { return 200; } location / { return 200; } }
# configuration file /etc/nginx/1panel-xray-link.conf:
server { listen 127.0.0.1:8080; server_name site.test; }
`
	b := sourceBlocks(dump)
	if len(b) != 1 || !slices.Equal(b[0].paths, []string{"/assets"}) {
		t.Fatal("managed location counted as source")
	}
	s := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "ps" {
			return nil, nil
		}
		return []byte(dump), nil
	}}
	p := plan{Preview: Preview{Active: Active{Listen: "0.0.0.0", Hosts: []virtualHost{{Domain: "site.test", Origin: 8080, Routes: []node{{Path: "/assets/data"}}}}}}}
	_, err := s.preflight(context.Background(), Container{}, Workspace{}, &p, Inventory{})
	if err != nil || !strings.Contains(p.Conflict, "原网站路径") {
		t.Fatal("path conflict not reported", err)
	}
}

func TestCertificatePairAndSocketBoundaries(t *testing.T) {
	cert, key := sampleCertificate(t, "*.example.test")
	unrelated, other := sampleCertificate(t, "other.test")
	s := Service{Certificate: func(uint) ([]byte, []byte, error) { return cert, key, nil }}
	b := HostBinding{Domain: "site.example.test"}
	if _, err := s.pair(b, &virtualHost{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"example.test", "a.b.example.test", "unrelated.test"} {
		if _, err := s.pair(HostBinding{Domain: name}, &virtualHost{}); err == nil {
			t.Fatal(name)
		}
	}
	cert = append(cert, unrelated...)
	if _, err := s.pair(b, &virtualHost{}); err == nil {
		t.Fatal("unrelated chain accepted")
	}
	key = other
	if _, err := s.pair(b, &virtualHost{}); err == nil {
		t.Fatal("wrong key accepted")
	}
	if overlap(net.ParseIP("192.0.2.1"), net.ParseIP("192.0.2.2")) || !overlap(net.ParseIP("::"), net.IPv4zero) || overlap(net.IPv4zero, net.ParseIP("2001:db8::1")) {
		t.Fatal("IP family overlap")
	}
}

func TestLegacyAndOfflineMetadata(t *testing.T) {
	one, err := Generate(entryForm(), 28888)
	if err != nil {
		t.Fatal(err)
	}
	two, err := Generate(webForm("xhttp"), 28888)
	if err != nil {
		t.Fatal(err)
	}
	var a, b struct {
		Inbounds []json.RawMessage `json:"inbounds"`
	}
	json.Unmarshal([]byte(one.Content), &a)
	json.Unmarshal([]byte(two.Content), &b)
	a.Inbounds = append(a.Inbounds, b.Inbounds...)
	raw, _ := json.Marshal(a)
	nodes, err := parseNodes("old.json", raw)
	if err != nil || len(nodes) != 2 || nodes[0].Role != "entry" || nodes[1].Role != "web" {
		t.Fatal("old pair", err)
	}
	in := webForm("raw")
	in.Encryption = true
	offline, err := Generate(in, 28888)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := parseNodes("05_VLESS_Encryption.json", []byte(offline.Content))
	if err != nil || !metadata[0].Offline || metadata[0].Role != "" {
		t.Fatal("offline-only status")
	}
	out, _ := json.Marshal(metadata)
	if strings.Contains(string(out), "mlkem") || strings.Contains(string(out), "clients") {
		t.Fatal("identity exposed")
	}
	if _, err = Generate(GenerateRequest{}, 0); err == nil {
		t.Fatal("old request accepted")
	}
}
