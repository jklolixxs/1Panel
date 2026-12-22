package xray

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxConfig = 2 << 20

var (
	configName = regexp.MustCompile(`^[\p{L}\p{N}_-][\p{L}\p{N}_. -]{0,180}\.jsonc?$`)
	errFile    = errors.New("无法安全访问文件，请检查路径、挂载、权限和文件大小。")
	errFormat  = errors.New("配置须为 UTF-8 编码的 JSON 对象，可保留行注释和块注释。")
)

func hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// Pin every directory when traversing a mount. Reject symlinks, including
// intermediate components, and ensure the opened entry is the one we checked.
func directory(p string) (*os.Root, error) {
	if !absolute(p) {
		return nil, errFile
	}
	dir, err := os.OpenRoot("/")
	if err != nil {
		return nil, errFile
	}
	for _, part := range strings.Split(p[1:], "/") {
		info, err := dir.Lstat(part)
		if err != nil || !info.IsDir() {
			dir.Close()
			return nil, errFile
		}
		next, err := dir.OpenRoot(part)
		dir.Close()
		if err != nil {
			return nil, errFile
		}
		actual, err := next.Stat(".")
		if err != nil || !os.SameFile(info, actual) {
			next.Close()
			return nil, errFile
		}
		dir = next
	}
	return dir, nil
}

func read(dir *os.Root, name string) ([]byte, os.FileInfo, error) {
	info, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fs.ErrNotExist
	}
	if err != nil || !regular(info) || info.Size() > maxConfig {
		return nil, nil, errFile
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|nonblock, 0)
	if err != nil {
		return nil, nil, errFile
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !regular(current) || !os.SameFile(info, current) {
		return nil, nil, errFile
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, nil, errFile
	}
	return data, info, nil
}

type attrs struct {
	mode     os.FileMode
	uid, gid int
}

var private = attrs{0600, -1, -1}

// Write on the destination filesystem. The create-only path never replaces an
// existing entry, even when a second writer wins the race.
func write(dir *os.Root, name string, data []byte, attr attrs, create bool) error {
	tmp := ".1panel-" + uuid.NewString() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errFile
	}
	defer dir.Remove(tmp)
	_, err = f.Write(data)
	if err == nil && (attr.uid >= 0 || attr.gid >= 0) {
		err = f.Chown(attr.uid, attr.gid)
	}
	if err == nil {
		err = f.Chmod(attr.mode.Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errFile
	}
	if create {
		err = dir.Link(tmp, name)
	} else {
		err = dir.Rename(tmp, name)
	}
	if errors.Is(err, fs.ErrExist) {
		return errChanged
	}
	if err != nil {
		return errFile
	}
	return nil
}

type Binding struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Host bool   `json:"host"`
}
type File struct {
	Name          string `json:"name"`
	Size          int64  `json:"size"`
	Modified      int64  `json:"modified"`
	Backup        bool   `json:"backup"`
	Pending       bool   `json:"pending,omitempty"`
	ContainerName string `json:"containerName,omitempty"`
}
type Workspace struct {
	Binding
	HostPath   string `json:"hostPath"`
	ReadOnly   bool   `json:"readOnly"`
	Single     bool   `json:"single"`
	DirectBind bool   `json:"directBind"`
	Grouped    bool   `json:"grouped,omitempty"`
	Individual bool   `json:"individual,omitempty"`
	group      *ConfigDirectory
	Files      []File `json:"files"`
	Token      string `json:"token"`
	container  Container
	incomplete bool
}

func (w Workspace) folder() string {
	if w.Single {
		return path.Dir(w.HostPath)
	}
	return w.HostPath
}
func (w Workspace) backup(name string) string {
	return hash([]byte(path.Join(w.folder(), name))) + ".bak"
}
func (w Workspace) allowed(name string) bool {
	if !configFilename(name) {
		return false
	}
	if w.group != nil {
		return w.group.members[name] != ""
	}
	if w.Single {
		return name == path.Base(w.HostPath)
	}
	// Do not write through a nested bind that hides a host directory entry.
	for _, m := range w.container.Mounts {
		if m.Destination == path.Join(w.Path, name) {
			return false
		}
	}
	return true
}

func mountToken(id, inner, outer string) string {
	return hash([]byte(id + "\x00" + inner + "\x00" + outer))
}

func workspace(c Container, b Binding, state *os.Root) (Workspace, error) {
	group, err := c.selectedDirectory(b)
	if err != nil {
		return Workspace{}, err
	}
	var m Mount
	var inner, outer string
	if group != nil {
		inner, outer = group.Destination, group.Source
		m.RW = !group.readOnly
	} else {
		m, inner, outer, err = c.resolve(b.Path, b.Host)
		if err != nil {
			return Workspace{}, err
		}
	}
	w := Workspace{
		Binding: Binding{ID: c.ID, Path: inner}, HostPath: outer, ReadOnly: !m.RW,
		Files: []File{}, container: c, group: group,
		Grouped: group != nil, Individual: group != nil && group.Individual,
	}
	st, err := os.Lstat(outer)
	if err != nil || (!st.IsDir() && !regular(st)) {
		return w, errFile
	}
	w.Single = !st.IsDir()
	if w.Single && w.Grouped {
		return w, errFile
	}
	w.DirectBind = w.Single && m.Destination == inner
	dir, err := directory(w.folder())
	if err != nil {
		return w, err
	}
	defer dir.Close()
	names := []string{path.Base(outer)}
	if !w.Single {
		d, err := dir.Open(".")
		if err != nil {
			return w, errFile
		}
		defer d.Close()
		names, err = d.Readdirnames(2049)
		if err != nil && err != io.EOF {
			return w, errFile
		}
		if len(names) > 2048 {
			return w, errors.New("目录文件过多，请选择具体配置文件。")
		}
		slices.Sort(names)
	}
	managed := 0
	for _, name := range names {
		pending := w.Grouped && group.members[name] == ""
		if pending && !configFilename(name) {
			continue
		}
		if !pending && !w.allowed(name) {
			ext := path.Ext(name)
			if ext == ".json" || ext == ".jsonc" || c.format != "json" && slices.Contains([]string{".yaml", ".yml", ".toml"}, ext) {
				w.incomplete = true
			}
			continue
		}
		info, err := dir.Lstat(name)
		if err != nil || !regular(info) {
			if !pending {
				w.incomplete = true
			}
			continue
		}
		f := File{Name: name, Size: info.Size(), Modified: info.ModTime().UnixMilli(), Pending: pending}
		if pending {
			// Only metadata is visible for files outside the selected inputs.
			f.ContainerName = group.otherMounts[name]
			w.Files = append(w.Files, f)
			continue
		}
		_, err = state.Lstat(w.backup(name))
		f.Backup = err == nil
		if w.Grouped {
			managed++
			if dst := path.Base(group.members[name]); dst != name {
				f.ContainerName = dst
			}
		}
		w.Files = append(w.Files, f)
	}
	if w.Grouped && managed != group.Count {
		w.incomplete = true
		if managed == 0 {
			return w, errors.New("逐项挂载的配置文件均不可用，请核对目录和容器挂载。")
		}
	}
	if w.Single && len(w.Files) == 0 {
		return w, errors.New("请选择普通 .json 或 .jsonc 配置文件。")
	}
	w.Token = mountToken(c.ID, inner, outer)
	return w, nil
}

type Edit struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Content  string `json:"content"`
}
type Document struct {
	Content  string `json:"content"`
	Revision string `json:"revision"`
}

func (w Workspace) file(state *os.Root, op string, e Edit) (any, error) {
	if w.Token != e.Token || !w.allowed(e.Name) {
		return nil, errChanged
	}
	dir, err := directory(w.folder())
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	old, info, err := read(dir, e.Name)
	create := op == "save" && e.Revision == "" && !w.Single && !w.Grouped
	if create && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("该文件已存在，请换一个文件名或打开原文件编辑。")
	}
	if !create && err != nil {
		return nil, errFile
	}
	if op == "read" {
		if !utf8.Valid(old) {
			return nil, errFormat
		}
		return Document{string(old), hash(old)}, nil
	}
	if !create && hash(old) != e.Revision {
		return nil, errChanged
	}
	data := []byte(e.Content)
	if op == "restore" {
		data, _, err = read(state, w.backup(e.Name))
		if err != nil {
			return nil, errors.New("未找到该文件的可用备份。")
		}
	} else if op == "save" {
		if _, err := jsonObject(data); err != nil {
			return nil, err
		}
	} else {
		return nil, errFile
	}
	attr := private
	if !create {
		if bytes.Equal(data, old) {
			return nil, errors.New("文件内容没有变化。")
		}
		attr = attributes(info)
		if err = write(state, w.backup(e.Name), old, private, false); err != nil {
			return nil, errors.New("备份失败，已取消写入。")
		}
		check, now, err := read(dir, e.Name)
		if err != nil || !os.SameFile(info, now) || !bytes.Equal(old, check) {
			return nil, errChanged
		}
	} else {
		attr, err = newFileAttrs(w.container.user)
		if err != nil {
			return nil, err
		}
	}
	if err = write(dir, e.Name, data, attr, create); err != nil {
		return nil, err
	}
	return Document{Revision: hash(data)}, nil
}

// Strip comments only from the parsing copy. Preserve the original
// bytes, including paths with double slashes and quoted escape sequences.
func jsonObject(data []byte) ([]byte, error) {
	if len(data) > maxConfig || !utf8.Valid(data) {
		return nil, errFormat
	}
	p := bytes.Clone(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	quoted := false
	for i := 0; i < len(p); i++ {
		if p[i] == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			if p[i] == '\\' {
				i++
			}
			continue
		}
		switch {
		case p[i] == '#' || p[i] == '/' && i+1 < len(p) && p[i+1] == '/':
			for i < len(p) && p[i] != '\n' && p[i] != '\r' {
				p[i] = ' '
				i++
			}
		case p[i] == '/' && i+1 < len(p) && p[i+1] == '*':
			end := bytes.Index(p[i+2:], []byte("*/"))
			if end < 0 {
				return nil, errFormat
			}
			for j := i; j < i+end+4; j++ {
				if p[j] != '\n' {
					p[j] = ' '
				}
			}
			i += end + 3
		}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(p, &obj); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) && syntax.Offset > 0 {
			return nil, fmt.Errorf("第 %d 行附近存在 JSON 语法错误，请修改后保存。", 1+bytes.Count(p[:syntax.Offset-1], []byte("\n")))
		}
		return nil, errFormat
	}
	if obj == nil {
		return nil, errFormat
	}
	return p, nil
}

func newFileAttrs(user string) (attrs, error) {
	u, _, _ := strings.Cut(user, ":")
	if u == "" || u == "root" {
		return private, nil
	}
	var uid int
	if _, err := fmt.Sscanf(u, "%d", &uid); err != nil || fmt.Sprint(uid) != u || uid < 0 || uid > 2147483647 {
		return attrs{}, errors.New("无法确定容器用户的数字 UID，请先在宿主机创建文件并授权。")
	}
	return attrs{0600, uid, -1}, nil
}
