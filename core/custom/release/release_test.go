package release

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		installed, latest string
		want              bool
	}{
		{"v2.6.1", "v2.6.1-xray.1", false},
		{"v2.6.1", "v2.6.1-xray.2", true},
		{"v2.6.1-xray.9", "v2.6.1-xray.10", true},
		{"v2.6.1-xray.12", "v2.6.2-xray.1", true},
		{"v2.9.0-xray.8", "v2.10.0-xray.1", true},
		{"v2.10.0-xray.1", "v2.9.9-xray.10", false},
		{"v2.6.2-xray.3", "v2.6.2-xray.3", false},
		{"v2.6.2-xray.3", "v2.6.2-xray.2", false},
	} {
		got, err := Newer(tc.latest, tc.installed)
		if err != nil || got != tc.want {
			t.Errorf("%s -> %s: got %v, %v", tc.installed, tc.latest, got, err)
		}
	}
	for _, tag := range []string{"v2.6.2", "v2.7.0-beta.1", "v2.7.0-custom.1", "v2.7.0-xray.1/other", "v3.0.0-xray.18446744073709551616"} {
		if _, err := Newer(tag, "v2.6.1"); err == nil {
			t.Errorf("unexpected release accepted: %s", tag)
		}
	}
}

func TestSignedRelease(t *testing.T) {
	// Original public manifest and signature from v2.6.1-xray.1, no network access.
	const root = "https://github.com/jklolixxs/1Panel/releases"
	const tag = "v2.6.1-xray.1"
	fetch := func(url string) ([]byte, error) {
		switch url {
		case root + "/latest/download/SHA256SUMS":
			return os.ReadFile("testdata/SHA256SUMS")
		case root + "/download/" + tag + "/SHA256SUMS.sig":
			return os.ReadFile("testdata/SHA256SUMS.sig")
		default:
			t.Fatalf("unexpected URL %s", url)
			return nil, nil
		}
	}
	pkg, err := Latest(fetch, "amd64")
	if err != nil || pkg.Tag != tag || pkg.URL() != root+"/download/"+tag+"/1panel-"+tag+"-linux-amd64.tar.gz" {
		t.Fatalf("unexpected package: %+v, %v", pkg, err)
	}
	if _, err := Latest(fetch, "arm64"); err == nil {
		t.Error("missing architecture reported as up to date")
	}
	if _, err := Latest(func(url string) ([]byte, error) {
		data, err := fetch(url)
		return bytes.Replace(data, []byte("8bd6"), []byte("abcd"), 1), err
	}, "amd64"); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("modified manifest not rejected by signature: %v", err)
	}
	if _, err := Latest(func(string) ([]byte, error) { return nil, errors.New("offline") }, "amd64"); err == nil {
		t.Error("failed release request reported as up to date")
	}
}

func TestVerifyPackage(t *testing.T) {
	content := []byte("archive")
	line := fmt.Sprintf("%x  1panel-v2.7.0-xray.1-linux-amd64.tar.gz\n", sha256.Sum256(content))
	for _, bad := range []string{"", "<html>", line + line, strings.Replace(line, "xray", "custom", 1), line[1:]} {
		if _, err := parseManifest([]byte(bad), "amd64"); err == nil {
			t.Errorf("invalid manifest accepted: %q", bad)
		}
	}
	pkg, err := parseManifest([]byte(line), "amd64")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), pkg.Filename)
	if err := os.WriteFile(file, content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := pkg.VerifyFile(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := pkg.VerifyFile(file); err == nil {
		t.Fatal("accepted a download with the wrong checksum")
	}
}

func TestReleaseNotes(t *testing.T) {
	notes, err := Notes(func(string) ([]byte, error) { return nil, errors.New("rate limited") }, "v2.7.0-xray.1")
	if err != nil || !strings.Contains(notes, "https://github.com/jklolixxs/1Panel/releases/tag/v2.7.0-xray.1") {
		t.Fatal("release link missing", notes, err)
	}
	list, err := History(func(url string) ([]byte, error) {
		if url != "https://api.github.com/repos/jklolixxs/1Panel/releases" {
			t.Fatalf("unexpected history URL %s", url)
		}
		return []byte(`[{"tag_name":"v2.7.0-xray.2","prerelease":true},{"tag_name":"v2.6.1-custom.1"},
			{"tag_name":"v2.7.0-xray.3","draft":true},{"tag_name":"v2.7.0-xray.1","body":"Changes"}]`), nil
	})
	if err != nil || len(list) != 1 || !strings.Contains(list[0].Notes(), "Changes") {
		t.Fatal(list, err)
	}
}
