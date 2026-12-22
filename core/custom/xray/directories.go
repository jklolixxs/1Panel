package xray

import (
	"errors"
	"path"
	"slices"
	"strings"
)

// ConfigDirectory describes a group of individual configuration mounts or
// explicit -config files. It is not itself a Docker mount. Only members
// resolved through Docker are eligible for reading, editing and diagnostics.
type ConfigDirectory struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Count       int    `json:"count"`
	Individual  bool   `json:"individual"`
	members     map[string]string
	otherMounts map[string]string
	readOnly    bool
}

func configFilename(name string) bool {
	return len(name) <= 240 && configName.MatchString(name)
}

func (c Container) configDirectories(mounts []Mount) []ConfigDirectory {
	groups := map[string]*ConfigDirectory{}
	rejected := map[string]bool{}
	add := func(inner string) {
		m, dest, src, err := c.resolve(inner, false)
		if err != nil || !configFilename(path.Base(dest)) || !configFilename(path.Base(src)) {
			return
		}
		in, out := path.Dir(dest), path.Dir(src)
		if !absolute(in) || !absolute(out) {
			return
		}
		single := m.Destination == dest
		g := groups[in]
		if g == nil {
			g = &ConfigDirectory{
				Source: out, Destination: in, Individual: single, readOnly: true,
				members: map[string]string{}, otherMounts: map[string]string{},
			}
			groups[in] = g
		}
		name := path.Base(src)
		if g.Source != out || single != g.Individual || g.members[name] != "" && g.members[name] != dest {
			rejected[in] = true
			return
		}
		g.members[name] = dest
		g.readOnly = g.readOnly && !m.RW
	}
	for _, m := range c.Mounts {
		if configFilename(path.Base(m.Destination)) {
			add(m.Destination)
		}
	}
	for _, p := range c.Paths {
		if p != c.confdir {
			add(p)
		}
	}
	// The command line may reference a subset of the individual binds.
	// Keep their names for display, without adding them to the active inputs.
	for _, m := range mounts {
		g := groups[path.Dir(m.Destination)]
		if g == nil || !g.Individual || m.Type != "bind" || !absolute(m.Source) || !absolute(m.Destination) || path.Dir(m.Source) != g.Source {
			continue
		}
		name, target := path.Base(m.Source), path.Base(m.Destination)
		if g.members[name] == "" && configFilename(name) && configFilename(target) {
			g.otherMounts[name] = target
		}
	}
	var dirs []ConfigDirectory
	for in, g := range groups {
		g.Count = len(g.members)
		// A lone bind never grants access to its parent directory.
		if rejected[in] || (g.Individual && g.Count+len(g.otherMounts) < 2) {
			continue
		}
		// Prefer an actual mounted directory. Never reinterpret an overlaid
		// directory as the parent of a set of unrelated individual binds.
		if _, _, _, err := c.resolve(in, false); err == nil {
			continue
		}
		if g.Individual && slices.ContainsFunc(c.Mounts, func(m Mount) bool { return within(in, m.Destination) }) {
			continue
		}
		dirs = append(dirs, *g)
	}
	slices.SortFunc(dirs, func(a, b ConfigDirectory) int { return strings.Compare(a.Destination, b.Destination) })
	return dirs
}

func (c Container) selectedDirectory(b Binding) (*ConfigDirectory, error) {
	p := strings.TrimSuffix(b.Path, "/")
	var found *ConfigDirectory
	for i := range c.Directories {
		d := &c.Directories[i]
		if (b.Host && p == d.Source) || (!b.Host && p == d.Destination) {
			if found != nil {
				return nil, errors.New("该宿主机目录对应多个容器路径，请选择容器内目录。")
			}
			found = d
		}
	}
	return found, nil
}
