// SPDX-License-Identifier: GPL-3.0-only
package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type GuardNotice struct {
	Site    uint   `json:"site"`
	Domain  string `json:"domain"`
	Last    int64  `json:"last"`
	Changes int    `json:"changes"`
	Problem bool   `json:"problem"`
}

func (local Local) guardPath(id uint, file string) string {
	return filepath.Join(local.Store(), "integrity", fmt.Sprintf("%d", id), file)
}
func (local Local) Guard(ctx context.Context, req GuardRequest) (Inspection, error) {
	dir, site, err := local.Site(ctx, req.Site)
	if err != nil {
		return Inspection{}, err
	}
	r, err := Inspect(ctx, dir, local.Store(), site, req)
	if err == nil && r.Baseline > 0 {
		notice := GuardNotice{site.ID, site.Domain, r.Now, len(r.Differences), false}
		if save(local.guardPath(site.ID, "notice.json"), notice) != nil {
			return r, errors.New("操作已完成，但未能保存检查摘要，请重新检查")
		}
	}
	return r, err
}
func (local Local) Notices(sites []Site) []GuardNotice {
	out := []GuardNotice{}
	for _, s := range sites {
		if _, err := os.Stat(local.guardPath(s.ID, "current.json")); err != nil {
			continue
		}
		var n GuardNotice
		b, e := os.ReadFile(local.guardPath(s.ID, "notice.json"))
		if e != nil || json.Unmarshal(b, &n) != nil || n.Domain != s.Domain {
			n = GuardNotice{Site: s.ID, Domain: s.Domain, Problem: true}
		}
		out = append(out, n)
	}
	return out
}

var once sync.Once

func (local Local) StartChecks() {
	once.Do(func() {
		go func() {
			tick := time.NewTicker(15 * time.Minute)
			defer tick.Stop()
			for range tick.C {
				local.checkSites()
			}
		}()
	})
}
func (local Local) checkSites() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if _, err := os.Stat(filepath.Join(local.Store(), "integrity")); err != nil {
		return
	}
	dir, sites, err := local.Websites(ctx)
	if err != nil {
		return
	}
	for _, s := range sites {
		if ctx.Err() != nil {
			return
		}
		if _, err := os.Stat(local.guardPath(s.ID, "current.json")); err != nil {
			continue
		}
		r, e := Inspect(ctx, dir, local.Store(), s, GuardRequest{Site: s.ID, Action: "scan"})
		notice := GuardNotice{s.ID, s.Domain, r.Now, len(r.Differences), e != nil}
		if e != nil {
			notice.Last = time.Now().UnixMilli()
		}
		_ = save(local.guardPath(s.ID, "notice.json"), notice)
	}
}
