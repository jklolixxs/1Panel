package main

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func pair(t *testing.T, share bool) (*app, *app) {
	t.Helper()
	dirA, dirB := t.TempDir(), t.TempDir()
	aID, err := identity(dirA)
	if err != nil {
		t.Fatal(err)
	}
	bID, err := identity(dirB)
	if err != nil {
		t.Fatal(err)
	}
	left, auth, err := newApp(dirA, Config{Peers: []Peer{{"b", "lab", "127.0.0.1:19001", encodeCert(bID), share}}})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(left.servePeer))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = auth
	srv.StartTLS()
	t.Cleanup(srv.Close)
	right, _, err := newApp(dirB, Config{Peers: []Peer{{"a", "lab", srv.Listener.Addr().String(), encodeCert(aID), false}}})
	if err != nil {
		t.Fatal(err)
	}
	return left, right
}
func TestPeers(t *testing.T) {
	left, right := pair(t, false)
	ctx := context.Background()
	rows := right.peers(ctx)
	if len(rows) != 1 || rows[0].Health == nil || rows[0].Error != "" {
		t.Fatalf("paired health: %+v", rows)
	}
	data := bundle{"index.html": []byte("version one")}
	left.export.Store(&data)
	if _, err := right.syncFiles(ctx, command{Op: "preview", Name: "a"}); err == nil {
		t.Fatal("explicit sharing required")
	}
	l := *right.links["a"]
	var status health
	if err := l.get(ctx, "/panel", &status); err == nil {
		t.Fatal("network must not provide control methods")
	}
	l.tls = l.tls.Clone()
	unknown, err := identity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l.tls.Certificates = []tls.Certificate{unknown}
	if err := l.get(ctx, "/status", &status); err == nil {
		t.Fatal("unpaired client accepted")
	}
	l.tls.Certificates = nil
	if err := l.get(ctx, "/status", &status); err == nil {
		t.Fatal("missing client identity accepted")
	}
}
func TestSync(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("atomic symlink test runs on Linux")
	}
	left, right := pair(t, true)
	ctx := context.Background()
	call := func(op, revision string) preview {
		t.Helper()
		v, err := right.syncFiles(ctx, command{Op: op, Name: "a", Revision: revision})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := bundle{"assets/a.css": []byte("old"), "index.html": []byte("1")}
	second := bundle{"assets/b.css": []byte("new"), "index.html": []byte("2")}
	left.export.Store(&first)
	v := call("preview", "")
	if len(v.Changes) != 2 {
		t.Fatal(v)
	}
	left.export.Store(&second)
	if _, e := right.syncFiles(ctx, command{Op: "pull", Name: "a", Revision: v.Revision}); e == nil {
		t.Fatal("stale preview")
	}
	left.export.Store(&first)
	v = call("pull", v.Revision)
	check := func(want string) {
		got, e := os.ReadFile(filepath.Join(v.Path, "index.html"))
		if e != nil || string(got) != want {
			t.Fatal(want, e)
		}
	}
	check("1")
	left.export.Store(&second)
	v = call("preview", "")
	if len(v.Changes) != 3 {
		t.Fatal(v)
	}
	v = call("pull", v.Revision)
	check("2")
	if !v.Previous {
		t.Fatal("previous missing")
	}
	v = call("preview-revert", "")
	v = call("revert", v.Revision)
	check("1")
	if err := os.WriteFile(filepath.Join(v.Path, "index.html"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := right.syncFiles(ctx, command{Op: "preview", Name: "a"}); e == nil {
		t.Fatal("changed local copy")
	}
}
func TestResourceBounds(t *testing.T) {
	for _, file := range []string{"../note.txt", "/outside.txt", ".key.pem", "private.key", "a\\b.jpg", "./test.css", "secret/.env", "demo.txt/../other.txt"} {
		if safeFile(file) {
			t.Fatal(file)
		}
	}
	data := bundle{"ok.txt": []byte("hello")}
	if err := stageBundle(t.TempDir(), data, digest(nil)); err == nil {
		t.Fatal("manifest mismatch")
	}
	if !data.manifest().valid() {
		t.Fatal("valid bundle rejected")
	}
	if (bundle{"large.txt": make([]byte, maxFile+1)}).manifest().valid() {
		t.Fatal("file size limit")
	}
}
