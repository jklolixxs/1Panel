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
	next := &plan{Preview: Preview{Active: Active{Revision: strings.Repeat("2", 64)}, Config: "invalid"}, pairs: []certPair{{chain: []byte("cert"), key: []byte("key")}}}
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
func TestValidationCopyAndWithdrawal(t *testing.T) {
	dir := t.TempDir()
	state, err := directory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	file := func(name, content string) {
		if err := os.WriteFile(path.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw := `{"inbounds":[{"tag":"only","protocol":"http","listen":"127.0.0.1","port":8088}]}`
	file("base.json", `{"log":{"loglevel":"warning"},"dns":{"servers":["localhost"]},"outbounds":[{"tag":"direct","protocol":"freedom"}],"inbounds":[{"tag":"other","protocol":"vless","listen":"127.0.0.1","port":18090,"settings":{"decryption":"offline-value"}}]}`)
	file("02_tail.jsonc", "// test\n"+`{"outbounds":[{"protocol":"blackhole","tag":"drop"}]}`)
	d := inspected{ID: strings.Repeat("a", 64), Path: "/usr/bin/xray", Args: []string{"run", "-confdir", "/etc/xray"}, Mounts: []Mount{{Source: dir, Type: "bind", Destination: "/etc/xray"}}}
	d.State.Pid = os.Getpid()
	d.State.Status = "running"
	c := inspectContainer(d)
	c.started = 42
	bind := Binding{ID: c.ID, Path: "/etc/xray"}
	w, err := workspace(c, bind, state)
	if err != nil || !w.loadedDirectory() {
		t.Fatal("directory", err)
	}
	all, err := w.validationCopy(w.scan(), []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Inbounds, Outbounds []struct{ Tag string }
		DNS, Log            object
	}
	if err = json.Unmarshal(all, &data); err != nil || len(data.Inbounds) != 1 || data.Inbounds[0].Tag != "only" || len(data.Outbounds) != 2 || data.Outbounds[0].Tag != "direct" || data.Log == nil || data.DNS == nil || strings.Contains(string(all), "offline-value") {
		t.Fatal("validation copy changed wrong keys", err)
	}
	if err = rememberEntry(state, w, "entry.json", []byte(raw)); err != nil {
		t.Fatal(err)
	}
	file("entry.json", raw)
	w, _ = workspace(c, bind, state)
	ref := pendingEntry(state, w, w.scan())
	if ref == nil {
		t.Fatal("missing pending entry")
	}
	file("entry.json", raw+" ")
	if withdraw(state, w, *ref) == nil {
		t.Fatal("changed file withdrawn")
	}
	if pendingEntry(state, w, w.scan()) != nil {
		t.Fatal("modified entry eligible")
	}
	file("entry.json", raw)
	if err = withdraw(state, w, *ref); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path.Join(dir, "entry.json")); !os.IsNotExist(err) {
		t.Fatal("unchanged entry retained")
	}
	if got, _, err := read(state, "withdrawn-"+ref.Digest+".bak"); err != nil || string(got) != raw {
		t.Fatal("failed to preserve withdrawn draft")
	}
	file("invisible.yaml", "{}")
	w, _ = workspace(c, bind, state)
	if w.loadedDirectory() || len(w.scan().Errors) == 0 {
		t.Fatal("unmanaged format ignored")
	}
	d.Args = []string{"run", "-c", "/etc/xray/base.json", "-confdir", "/etc/xray"}
	if !inspectContainer(d).complex {
		t.Fatal("ambiguous mixed sources accepted")
	}
}

func TestInterruptedSwitchRecovery(t *testing.T) {
	root := t.TempDir()
	state, err := directory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	d, err := directory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	id := strings.Repeat("a", 64)
	web := inspected{ID: id, Name: "openresty", Mounts: []Mount{{Source: root, Destination: "/etc/nginx/conf.d", Type: "bind"}}}
	web.State.Status = "running"
	web.HostConfig.NetworkMode = "host"
	s := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "inspect" {
			return json.Marshal([]inspected{web})
		}
		if args[0] == "exec" && args[3] == "-T" {
			return []byte("# configuration file /etc/nginx/conf.d/" + gatewayFile + ":\n"), nil
		}
		if args[0] == "exec" && args[3] == "-s" {
			return nil, nil
		}
		t.Fatal("unexpected docker operation", args)
		return nil, nil
	}}
	old := &Active{Link: Link{WebID: id, ConfDir: "/etc/nginx/conf.d"}, HostDir: root, ConfigHash: hash([]byte("prev")), Revision: strings.Repeat("1", 64)}
	next := &plan{Preview: Preview{Active: *old}}
	next.Revision = strings.Repeat("2", 64)
	next.ConfigHash = hash([]byte("next"))
	if err = journal(state, old, next, []byte("prev")); err != nil {
		t.Fatal(err)
	}
	if err = write(d, gatewayFile, []byte("foreign"), private, true); err != nil {
		t.Fatal(err)
	}
	cfg := settings{Active: old}
	if s.recoverWeb(context.Background(), state, cfg) == nil || !pendingWeb(state) {
		t.Fatal("foreign configuration overwritten")
	}
	if err = write(d, gatewayFile, []byte("next"), private, false); err != nil {
		t.Fatal(err)
	}
	if err = s.recoverWeb(context.Background(), state, cfg); err != nil || pendingWeb(state) {
		t.Fatal("recovery", err)
	}
	if _, err = owned(d, old); err != nil {
		t.Fatal("original not restored")
	}
}

func TestReassociateOnlyRecreatedXray(t *testing.T) {
	folder := t.TempDir()
	state := path.Join(t.TempDir(), "xray")
	const inner = "/etc/xray"
	oldID, newID := strings.Repeat("a", 64), strings.Repeat("b", 64)
	d := inspected{ID: newID, Path: "/usr/bin/xray", Args: []string{"run", "-confdir", inner}, Mounts: []Mount{{Source: folder, Destination: inner, Type: "bind"}}}
	d.HostConfig.NetworkMode = "host"
	g, err := Generate(entryForm(), 20000)
	if err != nil {
		t.Fatal(err)
	}
	file := path.Join(folder, "entry.json")
	if err = os.WriteFile(file, []byte(g.Content), 0600); err != nil {
		t.Fatal(err)
	}
	b := Binding{ID: newID, Path: inner}
	st, _, err := settingsFile(state)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w, err := workspace(inspectContainer(d), b, st)
	if err != nil {
		t.Fatal(err)
	}
	l := Link{Token: mountToken(oldID, inner, folder), Entry: nodeRef{"entry.json", entryForm().Tag}}
	a := &Active{Link: l, Revision: strings.Repeat("3", 64), Verified: 99, Checks: []HostCheck{{Domain: "site.test"}}, EntryHash: hash([]byte(g.Content)), SourceHash: selectedHash(l, w.scan())}
	cfg := settings{Binding: Binding{ID: oldID, Path: inner}, Active: a}
	if err = persist(st, cfg); err != nil {
		t.Fatal(err)
	}
	oldExists := true
	s := Service{Dir: state, run: func(ctx context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "ps":
			if oldExists {
				return []byte(newID + "\n" + oldID), nil
			}
			return []byte(newID), nil
		case "inspect":
			out := []inspected{d}
			if oldExists && len(args) > 4 {
				old := d
				old.ID = oldID
				out = append(out, old)
			}
			return json.Marshal(out)
		}
		t.Fatal("unexpected Docker change", args)
		return nil, nil
	}}
	rebind := func(rev, token string) error {
		_, err := s.Handle(context.Background(), "bind", Request{Binding: b, Revision: token, Snapshot: rev})
		return err
	}
	if rebind(a.Revision, w.Token) == nil {
		t.Fatal("two independent containers accepted")
	}
	oldExists = false
	if rebind("stale", w.Token) == nil {
		t.Fatal("stale confirmation accepted")
	}
	d.Mounts[0].Source = t.TempDir()
	if rebind(a.Revision, mountToken(newID, inner, d.Mounts[0].Source)) == nil {
		t.Fatal("different folder accepted")
	}
	d.Mounts[0].Source = folder
	if err = os.WriteFile(file, []byte(g.Content+" "), 0600); err != nil {
		t.Fatal(err)
	}
	if rebind(a.Revision, w.Token) == nil {
		t.Fatal("different inbound accepted")
	}
	if err = os.WriteFile(file, []byte(g.Content), 0600); err != nil {
		t.Fatal(err)
	}
	if err = rebind(a.Revision, w.Token); err != nil {
		t.Fatal(err)
	}
	r, after, err := settingsFile(state)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if after.Binding != b || after.Active == nil || after.Active.Token != w.Token || after.Active.Revision != a.Revision || after.Active.Verified != 0 || len(after.Active.Checks) != 0 {
		t.Fatal("lost web association or kept stale verification")
	}
}
