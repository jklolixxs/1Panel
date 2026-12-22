package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/app/repo"
	"github.com/1Panel-dev/1Panel/agent/buserr"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
)

var websiteListenMutation sync.Mutex

func websiteListenPorts(website model.Website, httpPort, httpsPort int) map[int]struct{} {
	ports := make(map[int]struct{})
	for _, domain := range website.Domains {
		if domain.Port > 0 {
			ports[domain.Port] = struct{}{}
		}
	}
	if website.Protocol == constant.ProtocolHTTPS {
		plan := buildWebsiteTLSPlan(website.Domains, httpPort, httpsPort)
		for _, port := range plan.httpsPorts {
			if port > 0 {
				ports[port] = struct{}{}
			}
		}
	}
	return ports
}

func checkWebsiteListenConflict(website model.Website, httpPort, httpsPort int) error {
	return checkWebsiteListenPorts(website, websiteListenPorts(website, httpPort, httpsPort), httpPort, httpsPort)
}

// Core owns the actual binding and the gateway. Do not let website
// mutations recreate an OpenResty listener on the same reserved TCP port.
type xraySites struct {
	Handoff  bool     `json:"handoff"`
	Prepared bool     `json:"prepared"`
	Names    []string `json:"names"`
	Mapping  struct {
		FrontPort int `json:"frontPort"`
	} `json:"mapping"`
	Hosts []struct {
		Origin int `json:"origin"`
	} `json:"hosts"`
	Domains []struct {
		WebsiteID uint       `json:"websiteID"`
		SiteID    uint       `json:"siteID"`
		Domain    string     `json:"domain"`
		Routes    []struct{} `json:"routes"`
	} `json:"domains"`
}

func readXraySites(base string) (xraySites, error) {
	var empty xraySites
	if base == "" {
		return empty, nil
	}
	filename := filepath.Join(base, "1panel", "xray", "binding.json")
	info, err := os.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return empty, errors.New("无法核实 Xray 联动端口，请检查关联记录。")
	}
	var record struct{ Active *xraySites }
	data, err := os.ReadFile(filename)
	if err != nil || json.Unmarshal(data, &record) != nil {
		return empty, errors.New("无法读取 Xray 联动记录，请先检查联动状态。")
	}
	if record.Active == nil {
		return empty, nil
	}
	return *record.Active, nil
}

func checkXrayListener(base string, ports map[int]struct{}) error {
	if _, ok := ports[443]; !ok {
		return nil
	}
	active, err := readXraySites(base)
	if err != nil {
		return err
	}
	if !active.Handoff && !active.Prepared && active.Mapping.FrontPort == 443 {
		return errors.New("TCP 443 已交给 Xray。请使用独立来源端口，并在 Xray 的 OpenResty 联动中添加域名。")
	}
	return nil
}

func (a xraySites) warning(id uint) string {
	var names []string
	for _, d := range a.Domains {
		if d.WebsiteID == id {
			names = append(names, fmt.Sprintf("%s（%d 个节点映射）", d.Domain, len(d.Routes)))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "停用、删除网站或移除来源绑定会暂停对应的 Xray 联动。涉及 " + strings.Join(names, "、") + "。"
}

// An approved alternative may have been stopped or removed since Core's
// last refresh. Resolve it by both original IDs before releasing a fallback.
func (a xraySites) protect(ids []uint, domain uint, lookup func(uint) (model.Website, error)) error {
	if a.Prepared || a.Handoff || len(a.Names) == 0 {
		return nil
	}
	matches := func(i int) bool {
		d := a.Domains[i]
		return slices.Contains(ids, d.WebsiteID) && (domain == 0 || domain == d.SiteID)
	}
	affected := false
	for i, d := range a.Domains {
		if matches(i) && slices.Contains(a.Names, d.Domain) {
			affected = true
			break
		}
	}
	if !affected {
		return nil
	}
	for i, d := range a.Domains {
		if matches(i) || !slices.Contains(a.Names, d.Domain) {
			continue
		}
		if d.WebsiteID == 0 && d.SiteID == 0 {
			return nil
		}
		site, err := lookup(d.WebsiteID)
		if err != nil || site.ID != d.WebsiteID || site.Status != constant.WebRunning {
			continue
		}
		for _, binding := range site.Domains {
			if binding.ID == d.SiteID && strings.EqualFold(binding.Domain, d.Domain) && (i >= len(a.Hosts) || a.Hosts[i].Origin == binding.Port) {
				return nil
			}
		}
	}
	return errors.New("此操作会移除最后一个 REALITY 回落域名，请先在 Xray 联动中选择替代目标或解除整组联动。")
}

func protectXraySites(ids []uint, domain uint) error {
	a, err := readXraySites(global.CONF.Base.InstallDir)
	if err != nil {
		return err
	}
	return a.protect(ids, domain, func(id uint) (model.Website, error) {
		return websiteRepo.GetFirst(repo.WithByID(id))
	})
}

func protectXraySite(website, domain uint) error { return protectXraySites([]uint{website}, domain) }

func checkWebsiteListenPorts(website model.Website, ports map[int]struct{}, httpPort, httpsPort int) error {
	if len(website.Domains) == 0 || len(ports) == 0 {
		return nil
	}
	if err := checkXrayListener(global.CONF.Base.InstallDir, ports); err != nil {
		return err
	}
	names := make(map[string]struct{}, len(website.Domains))
	for _, domain := range website.Domains {
		names[strings.ToLower(domain.Domain)] = struct{}{}
	}
	existing, err := websiteRepo.GetBy()
	if err != nil {
		return err
	}
	domains, err := websiteDomainRepo.GetBy()
	if err != nil {
		return err
	}
	byWebsite := make(map[uint][]model.WebsiteDomain)
	for _, domain := range domains {
		byWebsite[domain.WebsiteID] = append(byWebsite[domain.WebsiteID], domain)
	}
	for _, other := range existing {
		if website.ID != 0 && other.ID == website.ID || other.Type == constant.Stream {
			continue
		}
		other.Domains = byWebsite[other.ID]
		for _, domain := range other.Domains {
			if _, match := names[strings.ToLower(domain.Domain)]; !match {
				continue
			}
			for port := range websiteListenPorts(other, httpPort, httpsPort) {
				if _, occupied := ports[port]; occupied {
					return buserr.WithName("ErrDomainIsUsed", other.PrimaryDomain)
				}
			}
			break
		}
	}
	return nil
}
