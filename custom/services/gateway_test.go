package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func testBackend(t *testing.T, body string, up *atomic.Bool) (int, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			w.WriteHeader(503)
			return
		}
		if r.Host != "demo.test" {
			w.WriteHeader(400)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server.Listener.Addr().(*net.TCPAddr).Port, server
}
func TestPolicyAndFailover(t *testing.T) {
	var first, second atomic.Bool
	first.Store(true)
	second.Store(true)
	p1, s1 := testBackend(t, "one", &first)
	p2, _ := testBackend(t, "two", &second)
	g := Gateway{"demo.test", 18080, []int{p1, p2}, "/health"}
	dir := t.TempDir()
	group, err := newGroup(dir, g)
	if err != nil {
		t.Fatal(err)
	}
	group.probe(context.Background())
	request := func(method, host string) (string, int) {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/docs", nil)
		r.Host = host
		r.Header.Set("User-Agent", "Example browser")
		r.Header.Set("Accept", "text/plain")
		group.ServeHTTP(rec, r)
		return strings.TrimSpace(rec.Body.String()), rec.Code
	}
	if _, code := request("GET", "different.test"); code != 421 {
		t.Fatal(code)
	}
	for _, expect := range []string{"one", "two", "one", "two"} {
		if b, code := request("GET", "demo.test"); code != 200 || b != expect {
			t.Fatalf("got %s %d", b, code)
		}
	}
	if _, code := request("PUT", "demo.test"); code != 200 || group.snapshot().Hits == 0 {
		t.Fatalf("observation mode: %d %+v", code, group.snapshot())
	}
	if err = group.change(command{Op: "policy", Mode: "block", Revision: group.snapshot().Revision}); err != nil {
		t.Fatal(err)
	}
	if _, code := request("PUT", "demo.test"); code != 403 || group.snapshot().Rejected != 1 {
		t.Fatalf("blocking mode: %d %+v", code, group.snapshot())
	}
	if _, code := request("GET", "demo.test"); code != 200 {
		t.Fatalf("valid request: %d", code)
	}
	if err = group.change(command{Op: "drain", Port: p1, Revision: group.snapshot().Revision}); err != nil {
		t.Fatal(err)
	}
	if err = group.change(command{Op: "drain", Port: p2, Revision: group.snapshot().Revision}); err == nil {
		t.Fatal("allowed last backend drain")
	}
	if b, _ := request("GET", "demo.test"); b != "two" {
		t.Fatal("drain")
	}
	if err = group.change(command{Op: "resume", Port: p1, Revision: group.snapshot().Revision}); err != nil {
		t.Fatal(err)
	}
	first.Store(false)
	group.probe(context.Background())
	if b, _ := request("GET", "demo.test"); b != "two" {
		t.Fatal("unhealthy endpoint")
	}
	second.Store(false)
	group.probe(context.Background())
	if _, code := request("GET", "demo.test"); code != 503 {
		t.Fatalf("no backends: %d", code)
	}
	first.Store(true)
	group.probe(context.Background())
	if b, _ := request("GET", "demo.test"); b != "one" {
		t.Fatal("recovery")
	}
	s1.Close()
	if _, code := request("POST", "demo.test"); code != 502 {
		t.Fatal("passive failover")
	}
	if _, code := request("GET", "demo.test"); code != 503 {
		t.Fatal("failed target not removed")
	}
	restored, err := newGroup(dir, g)
	if err != nil || restored.snapshot().Mode != "block" {
		t.Fatal("policy not persistent", err)
	}
}
func TestRejectConfig(t *testing.T) {
	valid := Gateway{"demo.test", 18080, []int{18081, 18082}, "/health"}
	for _, c := range []Config{
		{Listen: "0.0.0.0:18200"}, {Listen: "example.com:18100"}, {Peers: []Peer{{Name: "bad", Address: "127.0.0.1:8888"}}},
		{Gateways: []Gateway{valid, valid}}, {Gateways: []Gateway{{"demo.test", 18080, []int{18080}, "/"}}},
		{Gateways: []Gateway{{"demo.test", 18080, []int{80}, "/"}}},
	} {
		if c.validate() == nil {
			t.Fatal("invalid config accepted")
		}
	}
}
