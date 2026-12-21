package xray

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"strings"
	"testing"
	"time"
)

func TestMountedFiles(t *testing.T) {
	dir := t.TempDir()
	root := path.Join(dir, "demo project")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	src := path.Join(root, "test.json")
	before := "// original example\n{\"route\":\"https://sample.test/\"}\n"
	if err := os.WriteFile(src, []byte(before), 0640); err != nil {
		t.Fatal(err)
	}
	linked := path.Join(root, "link.json")
	if err := os.Symlink(src, linked); err != nil {
		t.Fatal(err)
	}
	badDir := path.Join(root, "sub")
	if err := os.Symlink(dir, badDir); err != nil {
		t.Fatal(err)
	}
	if _, err := directory(badDir); err == nil {
		t.Fatal("directory symlink accepted")
	}
	id := strings.Repeat("1", 64)
	inspect := inspected{ID: id, Name: "/example", Path: "/usr/bin/xray", Args: []string{"run", "-confdir=/etc/xray"}, Mounts: []Mount{{Source: root, Destination: "/etc/xray", Type: "bind"}}}
	s := Service{Dir: path.Join(dir, "state"), Inventory: func() (Inventory, error) { return Inventory{}, nil },
		run: func(ctx context.Context, args ...string) ([]byte, error) {
			switch args[0] {
			case "ps":
				return []byte(id), nil
			case "inspect":
				return json.Marshal([]inspected{inspect})
			default:
				t.Fatal("unexpected Docker action", args)
			}
			return nil, nil
		}}
	run := func(op string, r Request, success bool) any {
		t.Helper()
		result, err := s.Handle(context.Background(), op, r)
		if success != (err == nil) {
			t.Fatalf("%s unexpected result: %v", op, err)
		}
		return result
	}
	req := Request{Binding: Binding{ID: id, Path: root + "/", Host: true}}
	w := run("inspect", req, true).(Workspace)
	if w.Single || len(w.Files) != 1 || w.Files[0].Name != "test.json" || !w.ReadOnly || w.Path != "/etc/xray" {
		t.Fatal(w)
	}
	run("bind", req, false)
	req.Revision = w.Token
	run("bind", req, true)
	if run("overview", Request{}, true).(page).Workspace.Token != w.Token {
		t.Fatal("not persisted")
	}
	w.container.State = "running"
	expiry := time.Now().Add(time.Hour).UnixMilli()
	active := &Active{Link: Link{Token: w.Token, Vision: "test.json", XHTTP: "test.json", CertID: 10, WebID: "web"},
		SourceHash: sourceHash([]byte(before), []byte(before)), Until: expiry}
	p := page{Workspace: &w, Active: active, Containers: []Container{{ID: "web", Kind: "openresty", State: "running"}},
		Inventory: Inventory{Certificates: []Certificate{{ID: 10, Until: expiry}}}}
	if p.linkWarning() != "" {
		t.Fatal(p.linkWarning())
	}
	p.Inventory.Certificates[0].Until += 86400000
	if !strings.Contains(p.linkWarning(), "有效期") {
		t.Fatal("missed renewal")
	}
	p.Inventory.Certificates[0].Until = expiry
	e := Edit{Token: w.Token, Name: "test.json"}
	d := run("read", Request{Edit: e}, true).(Document)
	if d.Content != before {
		t.Fatal("read modified text")
	}
	for _, name := range []string{"../test.json", "link.json", "sub/config.json", "key.pem", "/etc/shadow"} {
		run("read", Request{Edit: Edit{Token: w.Token, Name: name}}, false)
	}
	e.Content = "{}"
	run("save", Request{Edit: e}, false)
	e.Revision = d.Revision
	e.Content = "{"
	run("save", Request{Edit: e}, false)
	e.Content = "/* comment */\n{\"inbounds\":[]}"
	saved := run("save", Request{Edit: e}, true).(Document)
	if !strings.Contains(p.linkWarning(), "文件已变更") {
		t.Fatal("edited source not detected")
	}
	run("save", Request{Edit: e}, false)
	if info, err := os.Stat(src); err != nil || info.Mode().Perm() != 0640 {
		t.Fatal("permissions")
	}
	if info, err := os.Stat(path.Join(s.Dir, w.backup(e.Name))); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("backup permissions")
	}
	e.Revision = saved.Revision
	run("restore", Request{Edit: e}, true)
	if p.linkWarning() != "" {
		t.Fatal("restored source treated as stale")
	}
	if data, err := os.ReadFile(src); err != nil || string(data) != before {
		t.Fatal("restore")
	}
	e = Edit{Token: w.Token, Name: "new.json", Content: "{}"}
	run("save", Request{Edit: e}, true)
	run("save", Request{Edit: e}, false)
	req.Binding.Path = src
	single := run("inspect", req, true).(Workspace)
	if !single.Single || single.allowed("new.json") || single.DirectBind {
		t.Fatal("per-file scope")
	}
	req.Revision = single.Token
	run("bind", req, true)
	run("read", Request{Edit: e}, false)
	inspect.Mounts[0] = Mount{Source: src, Destination: "/etc/xray/config.json", Type: "bind"}
	inspect.Args = []string{"run", "-c", "/etc/xray/config.json"}
	one := run("inspect", req, true).(Workspace)
	if !one.Single || !one.DirectBind || one.Path != "/etc/xray/config.json" {
		t.Fatal("single-file bind")
	}
	run("unbind", Request{Binding: w.Binding}, false)
	run("unbind", Request{Binding: single.Binding}, true)
	if current := run("overview", Request{}, true).(page); current.Workspace != nil || current.Binding.ID != "" {
		t.Fatal("binding retained")
	}
	if data, err := os.ReadFile(src); err != nil || string(data) != before {
		t.Fatal("unbind changed file")
	}
}

func TestRollbackOnInvalidOpenResty(t *testing.T) {
	root := t.TempDir()
	dir, err := directory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	old := []byte("unmodified old version")
	if err := write(dir, gatewayFile, old, private, true); err != nil {
		t.Fatal(err)
	}
	if _, err := owned(dir, nil); !errors.Is(err, errOwner) {
		t.Fatal("foreign file not protected")
	}
	prev := &Active{Revision: strings.Repeat("1", 64), ConfigHash: hash(old)}
	next := &plan{Preview: Preview{Active: Active{Revision: strings.Repeat("2", 64)}, Config: "invalid"}, chain: []byte("cert"), key: []byte("key")}
	calls := 0
	s := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
		calls++
		if args[0] != "exec" || args[3] != "-T" {
			t.Fatal(args)
		}
		return nil, errWeb
	}}
	err = s.switchWeb(context.Background(), dir, dir, Container{}, settings{Active: prev}, next)
	if err == nil || calls != 2 {
		t.Fatal("expected nginx -T failure", err, calls)
	}
	if _, err = owned(dir, prev); err != nil {
		t.Fatal("rollback failed", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Fatal("sensitive files left behind")
	}
}
