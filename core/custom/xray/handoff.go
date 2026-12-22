package xray

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

type removalPlan struct {
	Confirmation string   `json:"confirmation"`
	Conflict     string   `json:"conflict"`
	Lines        []string `json:"lines"`
	Release      bool     `json:"release"`
}

// Releasing the reservation and removing the managed fallback are separate.
// No site or Xray configuration is ever rewritten to force a port transfer.
func (s Service) removal(ctx context.Context, state *os.Root, cfg settings, r Request, op string) (any, error) {
	a := cfg.Active
	if a == nil {
		return nil, errChanged
	}
	web, err := s.container(ctx, a.WebID, "openresty")
	if err != nil {
		return nil, err
	}
	dir, host, err := webDirectory(web, a.ConfDir)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if host != a.HostDir {
		return nil, errChanged
	}
	if _, err = owned(dir, a); err != nil {
		return nil, err
	}
	_, raw, err := s.nginxDump(ctx, web)
	if err != nil {
		return nil, err
	}
	inv, err := s.Inventory()
	if err != nil {
		return nil, errors.New("清单不可用，暂缓解除联动。")
	}
	p := removalPlan{Lines: []string{}, Release: !a.Prepared && !a.Handoff && a.Mapping.FrontPort == 443}
	address := a.Listen
	if address == "" {
		address = "0.0.0.0"
	}
	owner := "missing"
	if a.Mapping.FrontPort == 443 {
		list, err := s.containers(ctx, "")
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			if c.Kind != "xray" || c.State != "running" || c.Network != "host" {
				continue
			}
			st := inspectSockets(c.pid).state(address, 443, "tcp")
			if st == "listening" || st == "unknown" {
				owner = st
				break
			}
		}
		if owner != "missing" {
			p.Conflict = "请先在 Xray 配置中移交 TCP 443 并单独重启，或停止对应容器。当前仍在使用或无法确认归属，保留本机回落。"
		}
	}
	if a.Domain != "" {
		p.Lines = append(p.Lines, a.Domain+" · 旧版联动，请确认原站入口")
	}
	blocks := sourceBlocks(string(raw))
	for _, v := range a.Hosts {
		var origins []string
		for _, block := range blocks {
			if !slices.Contains(block.names, v.Domain) {
				continue
			}
			for _, port := range block.ports {
				if port != a.Mapping.WebPort {
					origins = append(origins, fmt.Sprint(port))
				}
			}
		}
		note := "未识别独立网站入口，请确认替代方案"
		if len(origins) > 0 {
			note = "原站配置端口 " + strings.Join(origins, " / ")
		}
		p.Lines = append(p.Lines, fmt.Sprintf("%s · %s · 将解除 %d 个节点映射", v.Domain, note, len(v.Routes)))
	}
	full, _ := json.Marshal([]any{a.Revision, a.Handoff, hash(raw), inv, owner, p})
	p.Confirmation = hash(full)
	if op == "reviewRemoval" {
		return p, nil
	}
	if p.Confirmation != r.Revision {
		return nil, errChanged
	}
	if p.Conflict != "" {
		return nil, errors.New(p.Conflict)
	}
	if op == "handoff" && p.Release {
		a.Handoff = true
		a.Verified = 0
		a.Checks = nil
		return nil, persist(state, cfg)
	}
	if op != "remove" || p.Release {
		return nil, errors.New("请先交还 443 预留，在网站板块恢复原站监听后再确认解除。")
	}
	return nil, s.switchWeb(ctx, state, dir, web, cfg, nil)
}
