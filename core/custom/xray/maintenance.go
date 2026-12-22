package xray

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// Maintain reconciles only existing, explicitly confirmed bindings. It never
// accepts new sites, changes the selected certificate ID or restarts Xray.
func (s Service) Maintain(ctx context.Context) error {
	if _, err := os.Lstat(path.Join(s.Dir, "binding.json")); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if !mutation.TryLock() {
		return nil
	}
	defer mutation.Unlock()
	state, cfg, err := settingsFile(s.Dir)
	if err != nil {
		return err
	}
	defer state.Close()
	if pendingWeb(state) {
		return errors.New("联动操作中断，请在联动页继续恢复。")
	}
	a := cfg.Active
	if a == nil || len(a.Hosts) == 0 {
		return nil
	}
	if len(a.Domains) != len(a.Hosts) {
		return errChanged
	}
	inv, err := s.Inventory()
	if err != nil {
		return errors.New("网站清单不可用，保留既有联动。")
	}
	var keep []int
	var suspended []string
	renewal := false
	for i, b := range a.Domains {
		v := a.Hosts[i]
		if b.WebsiteID != 0 {
			site, exists := inv.website(b.WebsiteID)
			bound := slices.ContainsFunc(inv.Sites, func(d Site) bool {
				return d.ID == b.SiteID && d.WebsiteID == b.WebsiteID && strings.EqualFold(d.Domain, b.Domain) && d.Port == v.Origin
			})
			port, secure, sourceErr := inv.source(b)
			if !exists || site.Status == "Stopped" || !bound || sourceErr != nil || port != v.Origin || secure != v.HTTPS {
				suspended = append(suspended, b.Domain)
				continue
			}
		}
		keep = append(keep, i)
		if slices.ContainsFunc(inv.Certificates, func(c Certificate) bool { return c.ID == b.CertID && c.Fingerprint != v.ChainHash }) {
			renewal = true
		}
	}
	if len(suspended) == 0 && !renewal {
		return nil
	}
	if s.run == nil {
		s.run = docker
	}
	web, err := s.container(ctx, a.WebID, "openresty")
	if err != nil {
		return err
	}
	dir, host, err := webDirectory(web, a.ConfDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if host != a.HostDir {
		return errOwner
	}
	if _, err := owned(dir, a); err != nil {
		return err
	}
	p := plan{Preview: Preview{Active: *a}}
	// Renew a certificate as a group. One failed group keeps its last
	// verified material and cannot prevent independent groups from renewing.
	rejected := map[uint]bool{}
	pairs := map[int]certPair{}
	hosts := map[int]virtualHost{}
	var warnings []error
	for _, i := range keep {
		b, v := a.Domains[i], a.Hosts[i]
		if !slices.ContainsFunc(inv.Certificates, func(c Certificate) bool { return c.ID == b.CertID && c.Fingerprint != v.ChainHash }) {
			continue
		}
		pair, err := s.pair(b, &v)
		if err != nil {
			rejected[b.CertID] = true
			warnings = append(warnings, fmt.Errorf("%s 证书更新失败，原证书到期日 %s · %w", b.Domain, time.UnixMilli(a.Hosts[i].Until).Format("2006-01-02"), err))
			continue
		}
		hosts[i] = v
		pairs[i] = pair
	}
	p.Suspended = append(slices.Clone(a.Suspended), suspended...)
	p.Domains = nil
	p.Hosts = nil
	for _, i := range keep {
		b, v := a.Domains[i], a.Hosts[i]
		pair, changed := pairs[i]
		if changed && !rejected[b.CertID] {
			v = hosts[i]
		} else {
			stem := a.certBase(i)
			pair.chain, _, err = read(dir, stem+".crt")
			if err != nil || hash(pair.chain) != v.ChainHash {
				return errOwner
			}
			pair.key, _, err = read(dir, stem+".key")
			if err != nil {
				return errOwner
			}
		}
		p.Domains = append(p.Domains, b)
		p.Hosts = append(p.Hosts, v)
		p.pairs = append(p.pairs, pair)
	}
	// Narrow the original set of approved fingerprints. Suspending a site must
	// not adopt externally modified node files or invalidate unaffected sites.
	if len(suspended) > 0 && len(a.SourceFiles) > 0 {
		original := report{files: a.SourceFiles}
		p.SourceFiles = selectedFiles(p.Link, original)
		p.SourceHash = selectedHash(p.Link, original)
	}
	p.finish()
	if p.Revision != a.Revision {
		if err = s.switchWeb(ctx, state, dir, web, cfg, &p); err != nil {
			return err
		}
	}
	return errors.Join(warnings...)
}
