package ops

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fixtures(t *testing.T) (string, string, Site) {
	t.Helper()
	root := t.TempDir()
	web := filepath.Join(root, "www")
	store := filepath.Join(root, "personal")
	site := Site{ID: 9, Domain: "site.test", Alias: "site", Type: "static", AccessLog: true}
	for _, d := range []string{"index", "log"} {
		if err := os.MkdirAll(filepath.Join(web, "sites", "site", d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return web, store, site
}
func TestTrustedRestore(t *testing.T) {
	web, store, site := fixtures(t)
	ctx := context.Background()
	dir := filepath.Join(web, "sites", "site", "index")
	put := func(path, content string) {
		if e := os.WriteFile(filepath.Join(dir, path), []byte(content), 0644); e != nil {
			t.Fatal(e)
		}
	}
	read := func(path string) string {
		b, e := os.ReadFile(filepath.Join(dir, path))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	run := func(op, rev, path string) Inspection {
		t.Helper()
		s, err := Inspect(ctx, web, store, site, GuardRequest{site.ID, op, rev, path})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	put("index.html", "original")
	put("app.js", "base")
	put(".env", "excluded")
	v := run("scan", "", "")
	if v.Files != 2 || v.Skipped != 1 {
		t.Fatal(v)
	}
	v = run("baseline", v.Revision, "")
	if v.Baseline == 0 {
		t.Fatal("no baseline")
	}
	put("index.html", "edited")
	put("new.css", "added")
	if err := os.Remove(filepath.Join(dir, "app.js")); err != nil {
		t.Fatal(err)
	}
	v = run("scan", "", "")
	if len(v.Differences) != 3 {
		t.Fatal(v)
	}
	put("index.html", "second change")
	if _, err := Inspect(ctx, web, store, site, GuardRequest{site.ID, "restore", v.Revision, "index.html"}); err == nil {
		t.Fatal("stale revision")
	}
	v = run("scan", "", "")
	v = run("restore", v.Revision, "index.html")
	v = run("restore", v.Revision, "app.js")
	if read("index.html") != "original" || read("app.js") != "base" || len(v.Differences) != 1 || v.Differences[0].Kind != "added" {
		t.Fatal(v)
	}
	if _, err := Inspect(ctx, web, store, site, GuardRequest{site.ID, "restore", v.Revision, "../outside"}); err == nil {
		t.Fatal("unknown name")
	}
	matches, err := filepath.Glob(filepath.Join(store, "integrity", "9", "*", fingerprint([]byte("original"))))
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	if err = os.WriteFile(matches[0], []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	put("index.html", "edited")
	v = run("scan", "", "")
	if _, err = Inspect(ctx, web, store, site, GuardRequest{site.ID, "restore", v.Revision, "index.html"}); err == nil || read("index.html") != "edited" {
		t.Fatal("changed backup restored")
	}
}
func TestSiteBoundary(t *testing.T) {
	web, store, site := fixtures(t)
	original := site
	for _, alias := range []string{"/opt/1panel", "../another", "..", "", "a/b", "a\\b"} {
		site.Alias = alias
		if _, err := Inspect(context.Background(), web, store, site, GuardRequest{Site: site.ID, Action: "scan"}); err == nil {
			t.Fatal("alias accepted")
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink(store, filepath.Join(web, "sites/site/index/link")); err != nil {
		t.Fatal(err)
	}
	r, err := Inspect(context.Background(), web, store, original, GuardRequest{Site: original.ID, Action: "scan"})
	if err != nil || r.Skipped != 1 {
		t.Fatal(err, r)
	}
	if err = os.Symlink("/dev/null", filepath.Join(web, "sites/site/log/access.log")); err != nil {
		t.Fatal(err)
	}
	if _, _, err = openLog(web, original); err == nil {
		t.Fatal("symlink access log")
	}
}
func TestAccessLog(t *testing.T) {
	web, _, site := fixtures(t)
	end := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	raw := `192.0.2.1 - - [20/Dec/2026:17:10:00 +0800] "GET /private HTTP/1.1" 200 1024 "-" "user agent" rt=1.2
192.0.2.1 - - [20/Dec/2026:17:15:00 +0800] "GET /other HTTP/1.1" 404 - "-" "user agent"
192.0.2.2 - - [12/Dec/2026:17:20:00 +0800] "GET /other HTTP/1.1" 404 - "-" "user agent"
{"time_iso8601":"2026-12-20T09:30:00Z","status":503,"body_bytes_sent":"10","request_time":0.1}
invalid
` + strings.Repeat("x", 40000) + "\n"
	if err := os.WriteFile(filepath.Join(web, "sites/site/log/access.log"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	s, e := Analyze(context.Background(), web, []Site{site}, 1, end)
	if e != nil || s.Requests != 3 || s.Codes != [5]int64{0, 1, 0, 1, 1} || s.Bytes != 1034 || s.Slow != 1 || s.Timed != 2 || s.Sites[0].Skipped != 2 || s.Trend[23].Requests != 3 {
		t.Fatal(e, s)
	}
}
