// SPDX-License-Identifier: GPL-3.0-only
// Standalone, unprivileged companion. No access to the panel database, shell,
// Docker socket, website directories or the panel's TLS key is required.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Config struct {
	Listen   string    `json:"listen"`
	Peers    []Peer    `json:"peers"`
	Gateways []Gateway `json:"gateways"`
}
type Peer struct {
	Name        string `json:"name"`
	Group       string `json:"group"`
	Address     string `json:"address"`
	Certificate string `json:"certificate"`
	Share       bool   `json:"share"`
}
type Gateway struct {
	Domain   string `json:"domain"`
	Port     int    `json:"port"`
	Backends []int  `json:"backends"`
	Health   string `json:"health"`
}

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,39}$`)
var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,250}[a-z0-9])?$`)
var healthPattern = regexp.MustCompile(`^/[a-zA-Z0-9/_-]{0,127}$`)

func decode(r io.Reader, value any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("extra JSON data")
	}
	return nil
}
func configAt(path string) (Config, error) {
	var c Config
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if len(raw) > 128<<10 {
		return c, errors.New("configuration too large")
	}
	if err = decode(bytes.NewReader(raw), &c); err != nil {
		return c, err
	}
	return c, c.validate()
}
func checkAddr(addr string) bool {
	a, err := netip.ParseAddrPort(addr)
	return err == nil && a.Addr().Zone() == "" && a.Port() >= 1024 && (a.Addr().IsGlobalUnicast() || a.Addr().IsLoopback()) && !a.Addr().IsLinkLocalUnicast()
}
func (c Config) validate() error {
	if len(c.Peers) > 24 || len(c.Gateways) > 8 {
		return errors.New("最多 24 个节点与 8 个站点")
	}
	ports := map[int]bool{}
	if c.Listen != "" {
		if !checkAddr(c.Listen) {
			return errors.New("节点监听必须指定本机 IP 和非特权端口")
		}
		ports[int(netip.MustParseAddrPort(c.Listen).Port())] = true
	}
	names, certs := map[string]bool{}, map[string]bool{}
	for _, peer := range c.Peers {
		if !namePattern.MatchString(peer.Name) || names[peer.Name] || len(peer.Group) > 64 || !checkAddr(peer.Address) || peer.Address == c.Listen {
			return errors.New("节点名称、分组或地址无效")
		}
		cert, err := decodeCert(peer.Certificate)
		if err != nil || certs[peer.Certificate] || cert == nil {
			return fmt.Errorf("节点 %s 的公有证书无效或重复", peer.Name)
		}
		names[peer.Name] = true
		certs[peer.Certificate] = true
	}
	sites := map[string]bool{}
	for _, g := range c.Gateways {
		if !hostPattern.MatchString(g.Domain) || strings.Contains(g.Domain, "..") || sites[g.Domain] || !healthPattern.MatchString(g.Health) ||
			g.Port < 1024 || g.Port > 65535 || ports[g.Port] || len(g.Backends) < 1 || len(g.Backends) > 8 {
			return errors.New("站点域名、健康路径、监听端口或后端数量无效")
		}
		ports[g.Port] = true
		sites[g.Domain] = true
	}
	for _, g := range c.Gateways {
		used := map[int]bool{}
		for _, port := range g.Backends {
			if port < 1024 || port > 65535 || ports[port] || used[port] {
				return errors.New("后端端口重复、冲突或范围无效")
			}
			used[port] = true
		}
	}
	return nil
}
func writePrivate(path string, b []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".temp-")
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
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	if d, e := os.Open(dir); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func asJSON(value any) []byte {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return b
}
