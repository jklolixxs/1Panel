// SPDX-License-Identifier: GPL-3.0-only
package ops

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxFiles  = 3000
	maxBytes  = 64 << 20
	maxSingle = 8 << 20
)

var scanLock sync.Mutex

func fingerprint(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func hashJSON(v any) string       { b, _ := json.Marshal(v); return fingerprint(b) }
func save(path string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".new-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func openRegular(root *os.Root, path string, st os.FileInfo) (*os.File, error) {
	if !st.Mode().IsRegular() {
		return nil, errors.New("禁止读取特殊文件或链接")
	}
	f, err := root.OpenFile(path, os.O_RDONLY|noFollow(), 0)
	if err != nil {
		return nil, err
	}
	current, err := f.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(st, current) {
		f.Close()
		return nil, errors.New("文件读取期间发生变更")
	}
	if _, _, ok := metadata(current); !ok {
		f.Close()
		return nil, errors.New("不支持硬链接")
	}
	return f, nil
}

type Entry struct {
	Digest string      `json:"digest"`
	Size   int64       `json:"size"`
	Mode   fs.FileMode `json:"mode"`
	UID    int         `json:"uid"`
	GID    int         `json:"gid"`
}
type collection struct {
	Site  string           `json:"site"`
	At    int64            `json:"at"`
	Files map[string]Entry `json:"files"`
}
type Difference struct {
	File       string `json:"file"`
	Kind       string `json:"kind"`
	Size       int64  `json:"size"`
	CanRestore bool   `json:"canRestore"`
}
type Inspection struct {
	Revision    string       `json:"revision"`
	Baseline    int64        `json:"baseline"`
	Now         int64        `json:"now"`
	Files       int          `json:"files"`
	Bytes       int64        `json:"bytes"`
	Skipped     int          `json:"skipped"`
	Differences []Difference `json:"differences"`
}
type GuardRequest struct {
	Site     uint   `json:"site"`
	Action   string `json:"action"`
	Revision string `json:"revision"`
	File     string `json:"file"`
}

func readFile(root *os.Root, path string, st os.FileInfo) ([]byte, Entry, error) {
	var empty Entry
	if st.Size() > maxSingle {
		return nil, empty, errors.New("单文件超过 8 MiB")
	}
	f, err := openRegular(root, path, st)
	if err != nil {
		return nil, empty, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSingle+1))
	stat, e := f.Stat()
	if err != nil || e != nil || int64(len(b)) != st.Size() || stat.Size() != st.Size() || !stat.ModTime().Equal(st.ModTime()) {
		return nil, empty, errors.New("读取时发现文件变化")
	}
	uid, gid, ok := metadata(stat)
	if !ok {
		return nil, empty, errors.New("不支持硬链接")
	}
	return b, Entry{fingerprint(b), stat.Size(), stat.Mode().Perm(), uid, gid}, nil
}
func scan(ctx context.Context, root *os.Root, stage string) (map[string]Entry, int64, int, error) {
	entries := map[string]Entry{}
	skipped, count := 0, 0
	var total int64
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("无法遍历静态站点目录")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name == "." {
			return nil
		}
		count++
		if count > 6000 || len(name) > 512 || strings.Count(name, "/") > 20 {
			return errors.New("目录过大或层级过深")
		}
		if d.IsDir() {
			switch d.Name() {
			case "uploads", "cache", "logs", "node_modules", ".git", ".well-known":
				skipped++
				return fs.SkipDir
			}
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return errors.New("无法读取文件信息")
		}
		_, _, ok := metadata(info)
		if !info.Mode().IsRegular() || !ok || strings.HasPrefix(d.Name(), ".env") || strings.HasSuffix(d.Name(), ".key") || strings.HasSuffix(d.Name(), ".pem") {
			skipped++
			return nil
		}
		if len(entries) >= maxFiles || total+info.Size() > maxBytes {
			return errors.New("超出单个站点 3000 个文件或 64 MiB 的保护范围")
		}
		b, item, e := readFile(root, name, info)
		if e != nil {
			return errors.New("读取失败，请检查文件是否正在变更、为链接或超过 8 MiB")
		}
		entries[name] = item
		total += item.Size
		if stage != "" {
			return os.WriteFile(filepath.Join(stage, item.Digest), b, 0600)
		}
		return nil
	})
	return entries, total, skipped, err
}
func restoreOne(root *os.Root, dir, name string, old Entry, actual *Entry) error {
	if !fs.ValidPath(name) || strings.Contains(name, "\\") || len(old.Digest) != 64 || strings.Trim(old.Digest, "0123456789abcdef") != "" {
		return errors.New("基线元数据异常")
	}
	b, err := os.ReadFile(filepath.Join(dir, old.Digest))
	if err != nil || fingerprint(b) != old.Digest || int64(len(b)) != old.Size {
		return errors.New("基线副本校验失败，已取消恢复")
	}
	sub, err := root.OpenRoot(filepath.Dir(name))
	if err != nil {
		return errors.New("原目录不存在，请先恢复目录")
	}
	defer sub.Close()
	base := filepath.Base(name)
	t := make([]byte, 12)
	if _, err = rand.Read(t); err != nil {
		return err
	}
	temp := ".restore-" + hex.EncodeToString(t)
	f, err := sub.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer sub.Remove(temp)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = setOwner(f, old.UID, old.GID)
	}
	if err == nil {
		err = f.Chmod(old.Mode.Perm())
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.New("写入恢复文件失败")
	}
	st, err := sub.Lstat(base)
	if actual == nil {
		if !errors.Is(err, os.ErrNotExist) {
			return errors.New("原位置出现新文件或链接，已取消恢复")
		}
	} else {
		if err != nil {
			return errors.New("原文件已变化")
		}
		_, current, e := readFile(sub, base, st)
		if e != nil || current != *actual {
			return errors.New("文件已变更，请重新检查")
		}
	}
	return sub.Rename(temp, base)
}
func inspect(ctx context.Context, web, store string, site Site, req GuardRequest) (Inspection, error) {
	r := Inspection{Now: time.Now().UnixMilli(), Differences: []Difference{}}
	if site.Type != "static" || site.ID != req.Site || site.ID == 0 {
		return r, errors.New("仅可操作面板已登记的静态网站")
	}
	root, err := siteRoot(web, site, "index")
	if err != nil {
		return r, errors.New("网站 index 目录不可访问或包含链接")
	}
	defer root.Close()
	key := hashJSON([]any{site.ID, site.Alias, site.Domain, web})
	base := filepath.Join(store, "integrity", fmt.Sprintf("%d", site.ID))
	var old collection
	current := ""
	data, err := os.ReadFile(filepath.Join(base, "current.json"))
	if err == nil {
		if json.Unmarshal(data, &current) != nil || len(current) != 64 || strings.Trim(current, "0123456789abcdef") != "" {
			return r, errors.New("基线指针异常")
		}
		raw, e := os.ReadFile(filepath.Join(base, current, "manifest.json"))
		if e != nil || fingerprint(raw) != current || json.Unmarshal(raw, &old) != nil || old.Site != key {
			return r, errors.New("站点身份或基线已变化，请检查本机保护目录")
		}
		r.Baseline = old.At
	} else if !errors.Is(err, os.ErrNotExist) {
		return r, errors.New("无法读取基线")
	}
	stage := ""
	if req.Action == "baseline" {
		if err = os.MkdirAll(base, 0700); err != nil {
			return r, err
		}
		if stage, err = os.MkdirTemp(base, ".stage-"); err != nil {
			return r, err
		}
		defer os.RemoveAll(stage)
	}
	files, n, skipped, err := scan(ctx, root, stage)
	if err != nil {
		return r, err
	}
	r.Files, r.Bytes, r.Skipped = len(files), n, skipped
	r.Revision = hashJSON([]any{key, current, files})
	if req.Action != "scan" && req.Revision != r.Revision {
		return r, errors.New("目录或基线有变化，请重新检查")
	}
	switch req.Action {
	case "baseline":
		if len(files) == 0 {
			return r, errors.New("不能以空目录创建基线")
		}
		snapshot := collection{key, r.Now, files}
		if err = save(filepath.Join(stage, "manifest.json"), snapshot); err != nil {
			return r, err
		}
		version := hashJSON(snapshot)
		if err = os.Rename(stage, filepath.Join(base, version)); err != nil {
			return r, err
		}
		if err = save(filepath.Join(base, "current.json"), version); err != nil {
			return r, err
		}
		dirs, _ := os.ReadDir(base)
		for _, d := range dirs {
			if d.IsDir() && len(d.Name()) == 64 && strings.Trim(d.Name(), "0123456789abcdef") == "" && d.Name() != current && d.Name() != version {
				_ = os.RemoveAll(filepath.Join(base, d.Name()))
			}
		}
		r.Baseline = r.Now
		r.Revision = hashJSON([]any{key, version, files})
		return r, nil
	case "restore":
		item, ok := old.Files[req.File]
		if !ok {
			return r, errors.New("该文件不在基线内")
		}
		var actual *Entry
		if got, yes := files[req.File]; yes {
			if item == got {
				return r, errors.New("文件未变化")
			}
			actual = &got
		}
		if err = restoreOne(root, filepath.Join(base, current), req.File, item, actual); err != nil {
			return r, err
		}
		return inspect(ctx, web, store, site, GuardRequest{Action: "scan", Site: req.Site})
	case "scan":
	default:
		return r, errors.New("不支持的操作")
	}
	if r.Baseline == 0 {
		return r, nil
	}
	for name, stored := range old.Files {
		v, ok := files[name]
		if !ok {
			_, e := root.Lstat(name)
			r.Differences = append(r.Differences, Difference{name, "missing", stored.Size, errors.Is(e, os.ErrNotExist)})
		} else if v != stored {
			r.Differences = append(r.Differences, Difference{name, "changed", v.Size, true})
		}
	}
	for name, added := range files {
		if _, ok := old.Files[name]; !ok {
			r.Differences = append(r.Differences, Difference{name, "added", added.Size, false})
		}
	}
	sort.Slice(r.Differences, func(i, j int) bool { return r.Differences[i].File < r.Differences[j].File })
	return r, nil
}
func Inspect(ctx context.Context, web, store string, site Site, req GuardRequest) (Inspection, error) {
	if !scanLock.TryLock() {
		return Inspection{}, errors.New("已有检查进行中")
	}
	defer scanLock.Unlock()
	return inspect(ctx, web, store, site, req)
}
