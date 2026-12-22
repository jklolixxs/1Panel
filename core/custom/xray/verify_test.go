package xray

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the actual TLS, SNI and HTTP/2 client with synthetic certificates
// and an ephemeral loopback listener. No Docker daemon or domain lookup is used.
func TestWebsiteCheck(t *testing.T) {
	chain, key := sampleCertificate(t, "site.test")
	cert, err := tls.X509KeyPair(chain, key)
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "HEAD" || r.URL.Path != "/" || r.Host != "site.test" || r.ProtoMajor != 2 || r.TLS == nil || r.TLS.ServerName != "site.test" || r.TLS.Version != tls.VersionTLS13 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected website check request")
		}
		switch hits.Load() {
		case 1:
			w.WriteHeader(http.StatusOK)
		case 2:
			http.Redirect(w, r, "https://site.test/", http.StatusMovedPermanently)
		case 3:
			http.Redirect(w, r, "/account", http.StatusFound)
		case 4:
			w.WriteHeader(http.StatusBadGateway)
		case 5:
			w.WriteHeader(http.StatusMisdirectedRequest)
		default:
			t.Error("unexpected request or followed redirect")
		}
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	defer server.Close()
	target := server.Listener.Addr().String()
	site := virtualHost{Domain: "site.test", Fingerprint: hash(cert.Certificate[0])}
	for _, tc := range []struct {
		code   int
		detail string
	}{
		{200, ""}, {301, "循环"}, {302, ""}, {502, "502"}, {421, "421"},
	} {
		got := websiteCheck(context.Background(), Active{}, site, target, false)
		if got.Domain != site.Domain || got.Status != tc.code || tc.detail == "" && got.Error != "" || !strings.Contains(got.Error, tc.detail) {
			t.Fatalf("unexpected website check: %+v", got)
		}
	}
	for _, wrong := range []virtualHost{
		{Domain: "site.test", Fingerprint: strings.Repeat("0", 64)},
		{Domain: "other.test", Fingerprint: site.Fingerprint},
	} {
		got := websiteCheck(context.Background(), Active{}, wrong, target, false)
		if got.Error == "" || got.Status != 0 {
			t.Fatal("unverified certificate reached origin", got)
		}
	}
	if hits.Load() != 5 {
		t.Fatal("unexpected request count", hits.Load())
	}
}

func TestWebsiteCheckRequiresHTTP2(t *testing.T) {
	chain, key := sampleCertificate(t, "site.test")
	cert, err := tls.X509KeyPair(chain, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("HTTP/1-only fallback accepted")
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	defer server.Close()
	site := virtualHost{Domain: "site.test", Fingerprint: hash(cert.Certificate[0])}
	got := websiteCheck(context.Background(), Active{}, site, server.Listener.Addr().String(), false)
	if got.Error == "" || got.Status != 0 {
		t.Fatal("missing HTTP/2 should prevent confirmation", got)
	}
}

func TestReloadMustReachNewGeneration(t *testing.T) {
	chain, key := sampleCertificate(t, "site.test")
	cert, err := tls.X509KeyPair(chain, key)
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	a := Active{Probe: true, Revision: strings.Repeat("a", 24) + strings.Repeat("b", 40), Hosts: []virtualHost{{Domain: "site.test", Fingerprint: hash(cert.Certificate[0])}}}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Fallback-Check") != a.Revision[:24] {
			t.Error("missing reload marker")
		}
		switch hits.Add(1) {
		case 1:
			w.WriteHeader(200) // old worker without markers
		case 2:
			w.Header().Set("X-Fallback-Generation", strings.Repeat("c", 24))
			w.WriteHeader(200)
		default:
			w.Header().Set("X-Fallback-Generation", a.Revision[24:48])
			w.WriteHeader(502)
		}
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	checks := checkWebsites(context.Background(), a, server.Listener.Addr().String(), true)
	if len(checks) != 1 || checks[0].Status != 502 || firstFailure(checks) == nil || hits.Load() != 3 {
		t.Fatal("stale worker concealed bad origin", checks)
	}
}
