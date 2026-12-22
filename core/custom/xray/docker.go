// Package xray manages only explicitly selected, mounted configuration files.
// No Xray process is installed or launched by the panel.
package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	containerID = regexp.MustCompile(`^[a-f0-9]{64}$`)
	errDocker   = errors.New("无法访问本机 Docker，请检查 Docker 服务和容器状态。")
	errChanged  = errors.New("文件或关联已变化，请刷新后重试。")
)

type Mount struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	RW          bool   `json:"rw"`
	Type        string `json:"type"`
}
type Container struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Image       string            `json:"image"`
	State       string            `json:"state"`
	Network     string            `json:"network"`
	Kind        string            `json:"kind"`
	Mounts      []Mount           `json:"mounts"`
	Paths       []string          `json:"paths"`
	Directories []ConfigDirectory `json:"directories,omitempty"`
	pid         int
	started     int64
	binary      string
	user        string
	confdir     string
	format      string
	complex     bool
}
type portBinding struct{ HostIP, HostPort string }

type inspected struct {
	ID, Name, Path string
	Args           []string
	State          struct {
		Status, StartedAt string
		Pid               int
	}
	HostConfig      struct{ NetworkMode string }
	NetworkSettings struct{ Ports map[string][]portBinding }
	Config          struct {
		Image, User, WorkingDir string
		Env                     []string
		Labels                  map[string]string
	}
	Mounts []Mount
}

type command func(context.Context, ...string) ([]byte, error)

// Do not inherit a remote Docker context or pass a command line through a shell.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	return dockerInput(ctx, nil, args...)
}

func dockerInput(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", append([]string{"--host", "unix:///var/run/docker.sock"}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out cappedBuffer
	cmd.Stdout = &out
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	// OpenResty prints its version on stderr. Keep diagnostics from other
	// operations separate from the JSON and the configuration dump.
	if len(args) == 4 && args[0] == "exec" && args[3] == "-v" {
		cmd.Stderr = &out
	}
	if err := cmd.Run(); err != nil || out.exceeded {
		return nil, errDocker
	}
	return out.data.Bytes(), nil
}

type cappedBuffer struct {
	data     bytes.Buffer
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 8<<20 {
		b.exceeded = true
		return 0, errDocker
	}
	return b.data.Write(p)
}

func absolute(p string) bool {
	return len(p) > 1 && len(p) <= 1024 && strings.HasPrefix(p, "/") && path.Clean(p) == p &&
		!strings.ContainsAny(p, "\x00\r\n\\")
}

func within(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }

func inspectContainer(d inspected) Container {
	c := Container{ID: d.ID, Name: strings.TrimPrefix(d.Name, "/"), State: d.State.Status, Network: d.HostConfig.NetworkMode,
		Image: d.Config.Image, user: d.Config.User, Paths: []string{}, Mounts: []Mount{}}
	c.pid = d.State.Pid
	if t, err := time.Parse(time.RFC3339Nano, d.State.StartedAt); err == nil {
		c.started = t.UnixMilli()
	}
	c.binary = "xray"
	if path.Base(d.Path) == "xray" && absolute(d.Path) {
		c.binary = d.Path
	}
	image := strings.Split(strings.Split(path.Base(c.Image), "@")[0], ":")[0]
	names := strings.ToLower(strings.Join([]string{image, c.Name, path.Base(d.Path), d.Config.Labels["com.docker.compose.service"]}, " "))
	switch {
	case strings.Contains(names, "openresty"):
		c.Kind = "openresty"
	case strings.Contains(names, "xray"):
		c.Kind = "xray"
	default:
		return c
	}
	if c.Kind == "xray" {
		for i := 0; i < len(d.Args); i++ {
			flag, value, hasValue := strings.Cut(strings.TrimLeft(d.Args[i], "-"), "=")
			if flag != "c" && flag != "config" && flag != "confdir" && flag != "format" {
				continue
			}
			if !hasValue && i+1 < len(d.Args) {
				i++
				value = d.Args[i]
			}
			if value == "" {
				continue
			}
			if flag == "format" {
				c.format = strings.ToLower(value)
				continue
			}
			if !path.IsAbs(value) && path.IsAbs(d.Config.WorkingDir) {
				value = path.Join(d.Config.WorkingDir, value)
			}
			if flag == "confdir" && c.confdir == "" {
				c.confdir = path.Clean(value)
			} else {
				c.complex = true
			}
			if q := path.Clean(value); absolute(q) && !slices.Contains(c.Paths, q) {
				c.Paths = append(c.Paths, q)
			}
		}
		// Xray also accepts a configuration directory from the environment.
		// Only retain a directory backed by a visible Docker mount.
		if c.confdir == "" {
			var value string
			for _, env := range d.Config.Env {
				key, v, _ := strings.Cut(env, "=")
				if key == "xray.location.confdir" {
					value = v
					break
				}
				if key == "XRAY_LOCATION_CONFDIR" {
					value = v
				}
			}
			q := path.Clean(value)
			if absolute(q) && slices.ContainsFunc(d.Mounts, func(m Mount) bool {
				return (m.Type == "bind" || m.Type == "volume") && absolute(m.Destination) && (within(q, m.Destination) || within(m.Destination, q))
			}) {
				c.confdir = q
				if !slices.Contains(c.Paths, q) {
					c.Paths = append([]string{q}, c.Paths...)
				}
			}
		}
	}
	for _, m := range d.Mounts {
		if (m.Type != "bind" && m.Type != "volume") || !absolute(m.Source) || !absolute(m.Destination) {
			continue
		}
		if m.Destination == "/etc/localtime" || m.Destination == "/etc/timezone" || within(m.Destination, "/var/log") {
			continue
		}
		if c.Kind == "xray" && len(c.Paths) > 0 && !slices.ContainsFunc(c.Paths, func(p string) bool {
			return within(p, m.Destination) || within(m.Destination, p)
		}) {
			continue
		}
		c.Mounts = append(c.Mounts, m)
	}
	if c.Kind == "xray" {
		c.Directories = c.configDirectories(d.Mounts)
	}
	return c
}

func (s *Service) inspectDocker(ctx context.Context, id string, visit func(inspected)) error {
	ids := []string{id}
	if id == "" {
		raw, err := s.run(ctx, "ps", "-aq", "--no-trunc")
		if err != nil {
			return errDocker
		}
		ids = strings.Fields(string(raw))
	}
	for batch := range slices.Chunk(ids, 32) {
		for _, value := range batch {
			if !containerID.MatchString(value) {
				return errDocker
			}
		}
		// Keep environment variables and full startup arguments out of the API.
		raw, err := s.run(ctx, append([]string{"inspect", "--type", "container"}, batch...)...)
		if err != nil {
			return errors.New("读取容器失败，容器可能已重建，请刷新并重新选择。")
		}
		var list []inspected
		if json.Unmarshal(raw, &list) != nil {
			return errDocker
		}
		for _, d := range list {
			if slices.Contains(batch, d.ID) {
				visit(d)
			}
		}
	}
	return nil
}

func (s *Service) containers(ctx context.Context, id string) ([]Container, error) {
	result := []Container{}
	err := s.inspectDocker(ctx, id, func(d inspected) {
		if c := inspectContainer(d); c.Kind != "" {
			result = append(result, c)
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) container(ctx context.Context, id, kind string) (Container, error) {
	if !containerID.MatchString(id) {
		return Container{}, errors.New("请选择容器。")
	}
	list, err := s.containers(ctx, id)
	if err != nil {
		return Container{}, err
	}
	if len(list) != 1 || list[0].ID != id || list[0].Kind != kind {
		return Container{}, errors.New("容器与记录不符，请重新选择。")
	}
	return list[0], nil
}

func (c Container) resolve(p string, host bool) (Mount, string, string, error) {
	p = strings.TrimSuffix(p, "/")
	bad := errors.New("请输入已挂载的配置目录或文件的绝对路径。")
	if !absolute(p) {
		return Mount{}, "", "", bad
	}
	var match Mount
	longest := 0
	for _, m := range c.Mounts {
		base := m.Destination
		if host {
			base = m.Source
		}
		if !within(p, base) || len(base) < longest {
			continue
		}
		if longest == len(base) {
			return Mount{}, "", "", errors.New("同一路径有多个挂载，请使用容器内路径。")
		}
		match = m
		longest = len(base)
	}
	if longest == 0 {
		return Mount{}, "", "", bad
	}
	inner, outer := match.Destination+p[longest:], match.Source+p[longest:]
	// A nested mount may mask a file in the parent bind.
	for _, m := range c.Mounts {
		if len(m.Destination) > len(match.Destination) && within(inner, m.Destination) {
			return Mount{}, "", "", bad
		}
	}
	if c.Kind == "xray" && len(c.Paths) > 0 && !slices.ContainsFunc(c.Paths, func(v string) bool { return within(inner, v) }) {
		return Mount{}, "", "", errors.New("路径与 Xray 启动参数不符，请选择 -config 文件或 -confdir 目录。")
	}
	return match, inner, outer, nil
}
