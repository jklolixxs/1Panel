// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	wireLimit   = 14 << 20
	maxContents = 8 << 20
	maxFile     = 2 << 20
	maxFiles    = 256
)

type bundle map[string][]byte
type item struct {
	Name string `json:"name"`
	Size int    `json:"size"`
	Hash string `json:"hash"`
}
type manifest []item

var filePattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,79}$`)
var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func safeFile(s string) bool {
	if len(s) > 200 || !fs.ValidPath(s) || strings.Contains(s, "\\") || strings.Count(s, "/") > 4 {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if !filePattern.MatchString(part) || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return slices.Contains([]string{".html", ".txt", ".css", ".js", ".json", ".xml", ".png", ".webp", ".jpg", ".jpeg", ".gif", ".ico", ".woff2", ".md", ".csv"}, strings.ToLower(filepath.Ext(s)))
}
func (b bundle) manifest() manifest {
	items := manifest{}
	for name, data := range b {
		items = append(items, item{name, len(data), digest(data)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}
func (m manifest) valid() bool {
	if len(m) > maxFiles {
		return false
	}
	total := 0
	for i, v := range m {
		if !safeFile(v.Name) || !hashPattern.MatchString(v.Hash) || v.Size < 0 || v.Size > maxFile || i > 0 && m[i-1].Name >= v.Name {
			return false
		}
		total += v.Size
	}
	return total <= maxContents
}
func (m manifest) id() string { return digest(asJSON(m)) }
func readBundle(dir string) (bundle, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	b := bundle{}
	total, count := 0, 0
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 512 || strings.Count(name, "/") > 4 {
			return errors.New("目录过大或层级过深")
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() || !safeFile(name) || len(b) >= maxFiles {
			return errors.New("仅限静态资源，禁止链接、隐藏文件、私钥和特殊文件")
		}
		info, e := entry.Info()
		if e != nil || !oneLink(info) || info.Size() > maxFile {
			return errors.New("文件超过 2 MiB、存在硬链接或不可读")
		}
		f, e := root.Open(name)
		if e != nil {
			return e
		}
		defer f.Close()
		actual, e := f.Stat()
		if e != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
			return errors.New("发布目录已改变")
		}
		data, e := io.ReadAll(io.LimitReader(f, maxFile+1))
		if e != nil || len(data) > maxFile {
			return errors.New("读取静态资源失败")
		}
		total += len(data)
		if total > maxContents {
			return errors.New("资源合计超过 8 MiB")
		}
		b[name] = data
		return nil
	})
	return b, err
}

type delta struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Size   int    `json:"size"`
}
type preview struct {
	Changes  []delta `json:"changes"`
	Revision string  `json:"revision"`
	Count    int     `json:"count"`
	Size     int     `json:"size"`
	Previous bool    `json:"previous"`
	Path     string  `json:"path"`
}

func compare(local, remote manifest) preview {
	p := preview{Changes: []delta{}, Revision: digest(asJSON([]manifest{local, remote})), Count: len(remote)}
	files := map[string]item{}
	for _, v := range local {
		files[v.Name] = v
	}
	for _, v := range remote {
		p.Size += v.Size
		action := "add"
		if old, ok := files[v.Name]; ok {
			delete(files, v.Name)
			if old.Hash == v.Hash {
				continue
			}
			action = "replace"
		}
		p.Changes = append(p.Changes, delta{v.Name, action, v.Size})
	}
	for _, v := range files {
		p.Changes = append(p.Changes, delta{v.Name, "remove", v.Size})
	}
	sort.Slice(p.Changes, func(i, j int) bool { return p.Changes[i].Name < p.Changes[j].Name })
	return p
}
func currentAt(dir, which string) (string, manifest, error) {
	target, err := os.Readlink(filepath.Join(dir, which))
	if errors.Is(err, os.ErrNotExist) {
		return "", manifest{}, nil
	}
	if err != nil || !hashPattern.MatchString(target) {
		return "", nil, errors.New("资源指针异常")
	}
	b, err := readBundle(filepath.Join(dir, target))
	if err != nil || b.manifest().id() != target {
		return "", nil, errors.New("本机资源校验失败，请检查快照")
	}
	return target, b.manifest(), nil
}
func pointer(dir, name, target string) error {
	if !hashPattern.MatchString(target) {
		return errors.New("资源版本无效")
	}
	temp := filepath.Join(dir, ".link-"+name)
	_ = os.Remove(temp)
	if err := os.Symlink(target, temp); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, name))
}
func stageBundle(dir string, b bundle, want string) error {
	if !hashPattern.MatchString(want) || len(b) == 0 || !b.manifest().valid() || b.manifest().id() != want {
		return errors.New("远程资源已更改或校验失败，必须重新预览")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	dest := filepath.Join(dir, want)
	if _, err := os.Stat(dest); err == nil {
		existing, e := readBundle(dest)
		if e != nil || existing.manifest().id() != want {
			return errors.New("已保存的资源校验失败")
		}
		return nil
	}
	stage, err := os.MkdirTemp(dir, ".stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for name, data := range b {
		path := filepath.Join(stage, name)
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err = writePrivate(path, data); err != nil {
			return err
		}
	}
	check, err := readBundle(stage)
	if err != nil || check.manifest().id() != want {
		return errors.New("写入资源校验失败")
	}
	return os.Rename(stage, dest)
}
func switchVersion(dir, old, next string) error {
	if old == next {
		return nil
	}
	if old != "" {
		if err := pointer(dir, "previous", old); err != nil {
			return err
		}
	}
	if err := pointer(dir, "current", next); err != nil {
		return err
	}
	// Remove only outdated immutable snapshots from this service's private scope.
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() && hashPattern.MatchString(name) && name != old && name != next {
			_ = os.RemoveAll(filepath.Join(dir, name))
		}
	}
	return nil
}
func (a *app) syncFiles(ctx context.Context, req command) (preview, error) {
	var result preview
	peer := a.links[req.Name]
	if peer == nil {
		return result, errors.New("未配对此节点")
	}
	if !a.syncLock.TryLock() {
		return result, errors.New("正在处理其他资源任务")
	}
	defer a.syncLock.Unlock()
	dir := filepath.Join(a.dir, "incoming", peer.fingerprint)
	current, local, err := currentAt(dir, "current")
	if err != nil {
		return result, err
	}
	prev, previous, err := currentAt(dir, "previous")
	if err != nil {
		return result, err
	}
	var remote manifest
	rollback := req.Op == "revert" || req.Op == "preview-revert"
	if rollback {
		if prev == "" || prev == current {
			return result, errors.New("没有可恢复的上一版")
		}
		remote = previous
	} else if err = peer.get(ctx, "/manifest", &remote); err != nil {
		return result, err
	}
	if !remote.valid() || len(remote) == 0 {
		return result, errors.New("对方资源清单无效或为空")
	}
	result = compare(local, remote)
	result.Path = filepath.Join(dir, "current")
	result.Previous = prev != "" && prev != current
	if req.Op == "preview" || req.Op == "preview-revert" {
		return result, nil
	}
	if req.Revision != result.Revision || len(result.Changes) == 0 {
		return result, errors.New("资源有变化或无需同步，请重新预览")
	}
	if !rollback {
		var b bundle
		if err = peer.get(ctx, "/bundle", &b); err != nil {
			return result, err
		}
		if err = stageBundle(dir, b, remote.id()); err != nil {
			return result, fmt.Errorf("保存资源失败：%w", err)
		}
	}
	if err = switchVersion(dir, current, remote.id()); err != nil {
		return result, errors.New("切换版本失败，原目录仍可用")
	}
	result.Previous = current != ""
	return result, nil
}
