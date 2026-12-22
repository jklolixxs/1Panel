package xray

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

func TestIndividualDirectory(t *testing.T) {
	root := t.TempDir()
	dir := path.Join(root, "xray configs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	names := []string{"01_log.json", "02_dns.json", "03_VLESS_Reality_Vision.json", "04_VLESS_XHTTP.json", "07_outbounds.json", "08_routing.json"}
	d := inspected{ID: strings.Repeat("a", 64), Path: "/usr/bin/xray", Args: []string{"run", "-confdir", "/etc/xray/"}}
	d.State.Status = "running"
	d.State.Pid = os.Getpid()
	writeConfig := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(path.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range names {
		writeConfig(name, "{}")
		d.Mounts = append(d.Mounts, Mount{Type: "bind", Source: path.Join(dir, name), Destination: "/etc/xray/" + name})
	}
	writeConfig(names[2], `{"inbounds":[{"tag":"alpha","protocol":"http","port":12343}]}`)
	writeConfig(names[3], `{"inbounds":[{"tag":"beta","protocol":"http","port":12344}]}`)
	writeConfig(names[4], `{"outbounds":[{"protocol":"freedom","tag":"out"}]}`)
	writeConfig("README.txt", "not a config")
	if err := os.Symlink(path.Join(dir, names[0]), path.Join(dir, "symlink.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path.Join(dir, "folder.json"), 0700); err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc := Service{Dir: path.Join(root, "panel"), Inventory: func() (Inventory, error) { return Inventory{}, nil },
		run: func(_ context.Context, args ...string) ([]byte, error) {
			calls++
			switch args[0] {
			case "ps":
				return []byte(d.ID), nil
			case "inspect":
				return json.Marshal([]inspected{d})
			case "exec":
				if args[len(args)-1] == "version" {
					return []byte("Xray 26.10.21"), nil
				}
			}
			t.Fatalf("unexpected action %v", args)
			return nil, nil
		}, testInput: func(_ context.Context, data []byte, args ...string) ([]byte, error) {
			if strings.Contains(string(data), "not-managed") || !strings.Contains(string(data), "freedom") || !slices.Contains(args, "-test") {
				t.Fatal("wrong validation copy")
			}
			return nil, nil
		},
	}
	run := func(op string, r Request, ok bool) any {
		t.Helper()
		result, err := svc.Handle(context.Background(), op, r)
		if (err == nil) != ok {
			t.Fatalf("%s success=%t, err=%v", op, ok, err)
		}
		return result
	}
	c := run("overview", Request{}, true).(page).Containers[0]
	if len(c.Directories) != 1 || c.Directories[0].Count != 6 || !c.Directories[0].Individual || c.Directories[0].Source != dir {
		t.Fatal("missing directory")
	}
	byHost := Request{Binding: Binding{ID: d.ID, Host: true, Path: dir + "/"}}
	w := run("inspect", byHost, true).(Workspace)
	byContainer := Request{Binding: Binding{ID: d.ID, Path: "/etc/xray"}}
	if !w.Grouped || w.Single || !w.ReadOnly || w.loadedDirectory() || len(w.Files) != 6 || w.Token != run("inspect", byContainer, true).(Workspace).Token {
		t.Fatalf("workspace %+v", w)
	}
	for i, f := range w.Files {
		if f.Name != names[i] || f.Pending {
			t.Fatal("unsorted or pending", f)
		}
	}
	for _, bad := range []string{"/etc", "/etc/xray/..", "/etc/xray//", "/etc/xray/sub", "/etc/xray2"} {
		run("inspect", Request{Binding: Binding{ID: d.ID, Path: bad}}, false)
	}
	byHost.Revision = w.Token
	run("bind", byHost, true)
	first := run("overview", Request{}, true).(page)
	if first.Binding.Path != "/etc/xray" || first.Binding.Host || len(first.Report.Nodes) != 2 || len(first.Report.Errors) != 0 {
		t.Fatal("unexpected report")
	}
	writeConfig("09_local.jsonc", "// not-managed\n{broken")
	calls = 0
	list := run("files", Request{}, true).(Workspace)
	if calls != 1 || len(list.Files) != 7 || !list.Files[6].Pending || list.Token != w.Token {
		t.Fatal("expected metadata-only refresh", list.Files, calls)
	}
	if r := list.scan(); r.Revision != first.Report.Revision || len(r.Errors) > 0 || len(r.Nodes) != 2 {
		t.Fatal("unmounted sibling participated in scan")
	}
	for _, op := range []string{"read", "save", "restore", "check", "saveFragment"} {
		run(op, Request{Edit: Edit{Token: w.Token, Name: "09_local.jsonc", Content: "{}"}}, false)
	}
	for _, bad := range []string{"../escape.json", "symlink.json", "folder.json", "foo.toml", names[0]} {
		run("saveFragment", Request{Edit: Edit{Token: w.Token, Name: bad, Content: `{"inbounds":[{"protocol":"http","tag":"next","port":38983}]}`}}, false)
	}
	if err := os.Rename(path.Join(dir, "09_local.jsonc"), path.Join(dir, "10_renamed.json")); err != nil {
		t.Fatal(err)
	}
	if got := run("files", Request{}, true).(Workspace).Files[6].Name; got != "10_renamed.json" {
		t.Fatal(got)
	}
	if err := os.Remove(path.Join(dir, "10_renamed.json")); err != nil {
		t.Fatal(err)
	}
	if len(run("files", Request{}, true).(Workspace).Files) != 6 {
		t.Fatal("deletion not detected")
	}
	e := Edit{Token: w.Token, Name: "09_generated.json", Content: `{"inbounds":[{"tag":"next","protocol":"http","listen":"127.0.0.1","port":38983}]}`}
	run("save", Request{Edit: e}, false)
	run("saveFragment", Request{Edit: e}, true)
	run("saveFragment", Request{Edit: e}, false)
	next := run("overview", Request{}, true).(page)
	if next.NewEntry != "" || len(next.Workspace.Files) != 7 || !next.Workspace.Files[6].Pending || len(next.Report.Nodes) != 2 {
		t.Fatal("unmounted fragment treated as live")
	}
	if data, err := os.ReadFile(path.Join(dir, e.Name)); err != nil || string(data) != e.Content {
		t.Fatal("host file mismatch")
	}
	run("read", Request{Edit: e}, false)
	doc := run("read", Request{Edit: Edit{Token: w.Token, Name: names[0]}}, true).(Document)
	rev := run("save", Request{Edit: Edit{Token: w.Token, Name: names[0], Revision: doc.Revision, Content: "{ }"}}, true).(Document)
	run("restore", Request{Edit: Edit{Token: w.Token, Name: names[0], Revision: rev.Revision}}, true)
	d.Mounts = append(d.Mounts, Mount{Source: path.Join(dir, e.Name), Destination: "/etc/xray/renamed.json", Type: "bind"})
	updated := run("overview", Request{}, true).(page)
	if len(updated.Report.Nodes) != 3 || updated.Workspace.Files[6].Pending || updated.Workspace.Files[6].ContainerName != "renamed.json" {
		t.Fatal("new mount not recognized")
	}
	if err := os.Remove(path.Join(dir, names[1])); err != nil {
		t.Fatal(err)
	}
	if r := run("overview", Request{}, true).(page); len(r.Report.Errors) == 0 || len(r.Workspace.Files) != 6 {
		t.Fatal("missing mount not detected")
	}
}

func TestDirectoryScope(t *testing.T) {
	root := t.TempDir()
	state, err := directory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	for _, name := range []string{"a.json", "b.json", "c.jsonc"} {
		if err := os.WriteFile(path.Join(root, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d := inspected{ID: strings.Repeat("d", 64), Path: "/usr/bin/xray", Args: []string{"run", "-c", "/etc/xray/a.json", "-config=/etc/xray/b.json"}, Mounts: []Mount{{Type: "bind", Source: root, Destination: "/etc/xray"}}}
	b := Binding{ID: d.ID, Path: "/etc/xray"}
	w, err := workspace(inspectContainer(d), b, state)
	if err != nil || !w.Grouped || w.Individual || len(w.Files) != 3 || !w.Files[2].Pending || w.allowed("c.jsonc") || w.loadedDirectory() {
		t.Fatal("should respect explicit -c inputs", err, w)
	}
	d.Args = []string{"run"}
	d.Config.Env = []string{"UNRELATED=hidden", "XRAY_LOCATION_CONFDIR=/etc/xray/"}
	c := inspectContainer(d)
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), "hidden") || len(c.Directories) > 0 {
		t.Fatal("leak or grouped directory")
	}
	w, err = workspace(c, b, state)
	if err != nil || !w.loadedDirectory() || len(w.Files) != 3 || w.Files[2].Pending {
		t.Fatal("real directory not recognized", err)
	}
	d.Config.Env = nil
	d.Mounts = []Mount{{Source: path.Join(root, "a.json"), Destination: "/etc/xray/a.json", Type: "bind"}}
	if len(inspectContainer(d).Directories) != 0 {
		t.Fatal("single bind widened")
	}
	d.Mounts = append(d.Mounts, Mount{Source: "/elsewhere/b.json", Destination: "/etc/xray/b.json", Type: "bind"})
	if len(inspectContainer(d).Directories) != 0 {
		t.Fatal("mixed host directories grouped")
	}
	d.Mounts[1].Source = path.Join(root, "b.json")
	d.Args = []string{"run", "-c", "/etc/xray/a.json"}
	w, err = workspace(inspectContainer(d), b, state)
	if err != nil || len(w.Files) != 3 || !w.Files[1].Pending || w.Files[1].ContainerName != "b.json" || w.allowed("b.json") {
		t.Fatal("single -c scope not preserved", err)
	}
	if !w.Files[2].Pending || w.Files[2].ContainerName != "" {
		t.Fatal("unmounted file treated as a bind")
	}
}
