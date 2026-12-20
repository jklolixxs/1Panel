// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	dirName    = "/var/lib/1panel-personal"
	configName = "/etc/1panel/personal.json"
	socketName = "/run/1panel-personal/control.sock"
	publicDir  = "/var/lib/1panel-export"
)

type app struct {
	cfg      Config
	dir      string
	id       tls.Certificate
	groups   []*proxyGroup
	links    map[string]*link
	export   atomic.Pointer[bundle]
	syncLock sync.Mutex
}
type command struct {
	Op       string `json:"op"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Port     int    `json:"port"`
	Revision string `json:"revision"`
}

func newApp(dir string, c Config) (*app, *tls.Config, error) {
	if err := c.validate(); err != nil {
		return nil, nil, err
	}
	id, err := identity(dir)
	if err != nil {
		return nil, nil, err
	}
	a := &app{cfg: c, id: id, dir: dir}
	auth, err := a.trust()
	if err != nil {
		return nil, nil, err
	}
	for _, g := range c.Gateways {
		p, err := newGroup(dir, g)
		if err != nil {
			return nil, nil, err
		}
		a.groups = append(a.groups, p)
	}
	f, e := os.Open(filepath.Join(dir, "published.json"))
	if e == nil {
		defer f.Close()
		var b bundle
		if err = decode(io.LimitReader(f, wireLimit), &b); err != nil || !b.manifest().valid() {
			return nil, nil, errors.New("发布快照损坏")
		}
		a.export.Store(&b)
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, nil, e
	}
	return a, auth, nil
}
func (a *app) serveLocal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	var value any
	var err error
	switch r.URL.Path {
	case "/publish":
		var b bundle
		if decode(http.MaxBytesReader(w, r.Body, wireLimit), &b) != nil || !b.manifest().valid() {
			err = errors.New("发布内容无效")
		} else {
			a.syncLock.Lock()
			defer a.syncLock.Unlock()
			err = writePrivate(filepath.Join(a.dir, "published.json"), asJSON(b))
			if err == nil {
				a.export.Store(&b)
				value = map[string]any{"published": len(b), "digest": b.manifest().id()}
			}
		}
	case "/identity":
		value = map[string]any{"certificate": encodeCert(a.id), "fingerprint": digest(a.id.Certificate[0]), "expires": a.id.Leaf.NotAfter}
	case "/panel":
		var req command
		if decode(http.MaxBytesReader(w, r.Body, 4096), &req) != nil {
			err = errors.New("请求格式错误")
		} else {
			value, err = a.control(r.Context(), req)
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		w.WriteHeader(422)
		value = map[string]string{"error": err.Error()}
	}
	_ = json.NewEncoder(w).Encode(value)
}
func (a *app) control(ctx context.Context, req command) (any, error) {
	switch req.Op {
	case "status":
		groups := []GatewayStatus{}
		for _, g := range a.groups {
			groups = append(groups, g.snapshot())
		}
		exports := 0
		if b := a.export.Load(); b != nil {
			exports = len(*b)
		}
		return map[string]any{"health": a.health(), "listen": a.cfg.Listen, "fingerprint": digest(a.id.Certificate[0]),
			"expires": a.id.Leaf.NotAfter.UnixMilli(), "gateways": groups, "exports": exports, "peerCount": len(a.cfg.Peers)}, nil
	case "peers":
		return a.peers(ctx), nil
	case "policy", "drain", "resume":
		for _, g := range a.groups {
			if req.Name == g.config.Domain {
				if err := g.change(req); err != nil {
					return nil, err
				}
				return g.snapshot(), nil
			}
		}
		return nil, errors.New("站点未在本机授权")
	case "preview", "preview-revert", "pull", "revert":
		return a.syncFiles(ctx, req)
	default:
		return nil, errors.New("操作不受支持")
	}
}
func (a *app) run(parent context.Context, sock string, auth *tls.Config) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var servers []*http.Server
	failed := make(chan error, len(a.groups)+2)
	serve := func(l net.Listener, h http.Handler) {
		s := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10, ErrorLog: log.New(io.Discard, "", 0)}
		servers = append(servers, s)
		go func() { failed <- s.Serve(l) }()
	}
	defer func() {
		stop, done := context.WithTimeout(context.Background(), 6*time.Second)
		defer done()
		for _, s := range servers {
			_ = s.Shutdown(stop)
		}
	}()
	for _, g := range a.groups {
		listener, err := net.Listen("tcp4", address(g.config.Port))
		if err != nil {
			return err
		}
		go g.monitor(ctx)
		serve(listener, g)
	}
	if a.cfg.Listen != "" {
		listener, err := net.Listen("tcp", a.cfg.Listen)
		if err != nil {
			return err
		}
		serve(tls.NewListener(listener, auth), http.HandlerFunc(a.servePeer))
	}
	if st, e := os.Lstat(sock); e == nil && st.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(sock)
	}
	l, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	if err = os.Chmod(sock, 0600); err != nil {
		l.Close()
		return err
	}
	serve(l, http.HandlerFunc(a.serveLocal))
	log.Print("Personal services ready")
	select {
	case <-ctx.Done():
		return nil
	case e := <-failed:
		return e
	}
}
func local(path string, data any) error {
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: noRedirect, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketName)
		},
	}}
	resp, err := client.Post("http://local"+path, "application/json", bytes.NewReader(asJSON(data)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err = io.Copy(os.Stdout, io.LimitReader(resp.Body, 256<<10)); err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return errors.New("操作未完成")
	}
	return nil
}
func run(mode string) error {
	switch mode {
	case "id":
		return local("/identity", nil)
	case "status":
		return local("/panel", command{Op: "status"})
	case "publish":
		b, err := readBundle(publicDir)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return errors.New("发布目录为空，撤回请使用 unpublish")
		}
		return local("/publish", b)
	case "unpublish":
		return local("/publish", bundle{})
	case "check", "serve":
		file := configName
		if mode == "serve" {
			if root := os.Getenv("CREDENTIALS_DIRECTORY"); root != "" {
				file = filepath.Join(root, "personal.json")
			}
		}
		c, err := configAt(file)
		if err != nil {
			return err
		}
		if mode == "check" {
			fmt.Println("Configuration OK")
			return nil
		}
		// systemd supplies one private state and runtime directory per instance.
		dir, socket := dirName, socketName
		if path := os.Getenv("STATE_DIRECTORY"); filepath.IsAbs(path) {
			dir = path
		}
		if path := os.Getenv("RUNTIME_DIRECTORY"); filepath.IsAbs(path) {
			socket = filepath.Join(path, "control.sock")
		}
		a, auth, err := newApp(dir, c)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return a.run(ctx, socket, auth)
	default:
		return errors.New("usage: personal serve | check | id | status | publish | unpublish")
	}
}
func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
