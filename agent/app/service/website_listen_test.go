package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/constant"
)

func TestCheckXrayListener(t *testing.T) {
	base := t.TempDir()
	filename := filepath.Join(base, "1panel", "xray", "binding.json")
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	ports := map[int]struct{}{443: {}}
	if err := checkXrayListener(base, ports); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("{\"active\":{\"mapping\":{\"frontPort\":443}}}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkXrayListener(base, ports); err == nil || !strings.Contains(err.Error(), "TCP 443") {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("{\"active\":{\"mapping\":{\"frontPort\":8443}}}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkXrayListener(base, ports); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkXrayListener(base, ports); err == nil {
		t.Fatal("malformed binding accepted")
	}
	if err := checkXrayListener(base, map[int]struct{}{80: {}}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckXrayListenerRejectsOversizeAndDirectory(t *testing.T) {
	base := t.TempDir()
	filename := filepath.Join(base, "1panel", "xray", "binding.json")
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, make([]byte, 2<<20+1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkXrayListener(base, map[int]struct{}{443: {}}); err == nil {
		t.Fatal("oversize accepted")
	}
	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filename, 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkXrayListener(base, map[int]struct{}{443: {}}); err == nil {
		t.Fatal("directory accepted")
	}
}
func TestXrayLastFallback(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "1panel", "xray", "binding.json")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"Active":{"mapping":{"frontPort":443},"names":["main.test"],"domains":[{"domain":"main.test","websiteID":10,"siteID":20,"routes":[{}]},{"domain":"other.test","websiteID":11,"siteID":21,"routes":[]}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := readXraySites(base)
	if err != nil {
		t.Fatal(err)
	}
	web := model.Website{Status: constant.WebRunning, Domains: []model.WebsiteDomain{{Domain: "other.test", Port: 80}}}
	web.ID = 11
	web.Domains[0].ID = 21
	lookup := func(id uint) (model.Website, error) { return web, nil }
	protect := func(id, domain uint) error { return a.protect([]uint{id}, domain, lookup) }
	if protect(10, 0) == nil || protect(10, 20) == nil || protect(11, 0) != nil || protect(10, 22) != nil || !strings.Contains(a.warning(10), "main.test") || a.warning(9) != "" {
		t.Fatal("incorrect domain impact")
	}
	a.Names = append(a.Names, "other.test")
	if protect(10, 0) != nil {
		t.Fatal("alternate target ignored")
	}
	if a.protect([]uint{10, 11}, 0, lookup) == nil {
		t.Fatal("entire batch included all fallbacks")
	}
	web.Status = "Stopped"
	if protect(10, 0) == nil {
		t.Fatal("stopped website counted as alternate")
	}
	web.Status = constant.WebRunning
	web.Domains[0].ID = 99
	if protect(10, 0) == nil {
		t.Fatal("recreated alias counted as alternate")
	}
	a.Prepared = true
	if protect(10, 20) != nil {
		t.Fatal("preparation should not reserve TCP 443")
	}
}
