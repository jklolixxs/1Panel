package ctl_conf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareUpgrade(t *testing.T) {
	dir := t.TempDir()
	current, template := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	settings := "BASE_DIR=/srv\nORIGINAL_PORT=9999\nORIGINAL_ENTRANCE=panel\nORIGINAL_USERNAME=test\nORIGINAL_PASSWORD=***\nLANGUAGE=zh\nPANEL_EDITION=cn\n"
	if err := os.WriteFile(current, []byte(settings+"ORIGINAL_VERSION=v2.6.1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(template, []byte(strings.ReplaceAll(settings, "/srv", "/opt")+"ORIGINAL_VERSION=v2.6.2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := PrepareUpgrade(current, template, "v2.6.2-xray.1"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(template)
	if err != nil || string(got) != settings+"ORIGINAL_VERSION=v2.6.2-xray.1\n" {
		t.Fatalf("unexpected control file: %s, %v", got, err)
	}
	if err := os.WriteFile(template, []byte(settings), 0700); err != nil {
		t.Fatal(err)
	}
	if err := PrepareUpgrade(current, template, "v2.6.2-xray.1"); err == nil {
		t.Error("accepted a template without ORIGINAL_VERSION")
	}
}
