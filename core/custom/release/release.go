// Package release implements the signed Xray release channel used by 1panel-personal.sh.
package release

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	repository = "jklolixxs/1Panel"
	releases   = "https://github.com/" + repository + "/releases"
	api        = "https://api.github.com/repos/" + repository + "/releases"
)

//go:embed release.pub
var publicKey []byte

var tagPattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)-xray\.([0-9]+)$`)

type Fetch func(url string) ([]byte, error)

type Package struct {
	Tag      string
	Filename string
	checksum string
}

func (p Package) URL() string {
	return releases + "/download/" + p.Tag + "/" + p.Filename
}

func (p Package) VerifyFile(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != p.checksum {
		return fmt.Errorf("SHA256 mismatch for %s", p.Filename)
	}
	return nil
}

func version(tag string) ([]uint64, error) {
	match := tagPattern.FindStringSubmatch(tag)
	if match == nil {
		return nil, fmt.Errorf("invalid Xray release tag %q", tag)
	}
	parts := make([]uint64, 4)
	for i, part := range match[1:] {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil, err
		}
		parts[i] = n
	}
	return parts, nil
}

func Newer(tag, installed string) (bool, error) {
	// The first Xray package shipped with only the upstream version in 1pctl.
	if installed == "v2.6.1" {
		installed = "v2.6.1-xray.1"
	}
	current, err := version(installed)
	if err != nil {
		return false, err
	}
	next, err := version(tag)
	if err != nil {
		return false, err
	}
	return slices.Compare(next, current) > 0, nil
}

func parseManifest(data []byte, arch string) (Package, error) {
	var pkg Package
	suffix := "-linux-" + arch + ".tar.gz"
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "1panel-") || !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		tag := strings.TrimSuffix(strings.TrimPrefix(fields[1], "1panel-"), suffix)
		if _, err := version(tag); err != nil {
			return Package{}, err
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != sha256.Size || pkg.Tag != "" {
			return Package{}, fmt.Errorf("invalid or duplicate checksum for linux/%s", arch)
		}
		pkg = Package{Tag: tag, Filename: fields[1], checksum: strings.ToLower(fields[0])}
	}
	if pkg.Tag == "" {
		return Package{}, fmt.Errorf("no Xray package for linux/%s in %s", arch, repository)
	}
	return pkg, nil
}

// Latest pins the signature and archive to the tag found in the manifest, even
// if GitHub's Latest pointer moves while a check or download is in progress.
func Latest(fetch Fetch, arch string) (Package, error) {
	data, err := fetch(releases + "/latest/download/SHA256SUMS")
	if err != nil {
		return Package{}, err
	}
	pkg, err := parseManifest(data, arch)
	if err != nil {
		return Package{}, err
	}
	sig, err := fetch(releases + "/download/" + pkg.Tag + "/SHA256SUMS.sig")
	if err != nil {
		return Package{}, err
	}
	block, _ := pem.Decode(publicKey)
	if block == nil {
		return Package{}, fmt.Errorf("invalid embedded release key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return Package{}, err
	}
	pub, ok := key.(*rsa.PublicKey)
	if !ok {
		return Package{}, fmt.Errorf("expected RSA release key")
	}
	hash := sha256.Sum256(data)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, hash[:], sig); err != nil {
		return Package{}, fmt.Errorf("invalid signature for %s SHA256SUMS: %w", pkg.Tag, err)
	}
	return pkg, nil
}

type Release struct {
	Tag         string    `json:"tag_name"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Prerelease  bool      `json:"prerelease"`
	Draft       bool      `json:"draft"`
}

func (r Release) Notes() string {
	return fmt.Sprintf("[%s %s](%s/tag/%s)\n\n%s", repository, r.Tag, releases, r.Tag, r.Body)
}

// GitHub API limits or missing release notes must not hide a signed update.
func Notes(fetch Fetch, tag string) (string, error) {
	if _, err := version(tag); err != nil {
		return "", err
	}
	var r Release
	data, err := fetch(api + "/tags/" + tag)
	if err != nil || json.Unmarshal(data, &r) != nil || r.Tag != tag || r.Prerelease || r.Draft {
		r = Release{Tag: tag}
	}
	return r.Notes(), nil
}

func History(fetch Fetch) ([]Release, error) {
	data, err := fetch(api)
	if err != nil {
		return nil, err
	}
	var list []Release
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(r Release) bool {
		return r.Draft || r.Prerelease || !tagPattern.MatchString(r.Tag)
	}), nil
}
