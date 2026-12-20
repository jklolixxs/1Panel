package paneltls

import (
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestFirstInstall(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "panel-ips"), []byte("203.0.113.33\n2001:db8::5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := Bootstrap(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(a.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"127.0.0.1", "localhost", "::1", "203.0.113.33", "2001:db8::5"} {
		if err := leaf.VerifyHostname(name); err != nil {
			t.Fatal(err)
		}
	}
	if leaf.IsCA || leaf.VerifyHostname("203.0.113.34") == nil {
		t.Fatal("wrong certificate scope")
	}
	if st, err := os.Stat(filepath.Join(dir, "server.key")); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0600) {
		t.Fatal("unsafe key permissions", err)
	}
	b, err := Bootstrap(dir, false)
	if err != nil || Fingerprint(a) != Fingerprint(b) {
		t.Fatal("unexpected rotation", err)
	}
	c, err := Reset(dir, []string{"203.0.113.34"})
	if err != nil || Fingerprint(b) == Fingerprint(c) {
		t.Fatal("reset failed", err)
	}
	if _, err := Reset(dir, []string{"not-an-ip"}); err == nil {
		t.Fatal("invalid IP accepted")
	}
	d, err := Bootstrap(dir, false)
	if err != nil || Fingerprint(d) != Fingerprint(c) {
		t.Fatal("bad IP changed certificate", err)
	}
}
func TestFailClosed(t *testing.T) {
	dir := t.TempDir()
	if _, err := Bootstrap(dir, false); err == nil {
		t.Fatal("silently replaced missing cert")
	}
	if _, err := Reset(dir, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server.key"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, first := range []bool{true, false} {
		if _, err := Bootstrap(dir, first); err == nil {
			t.Fatal("corrupt key accepted")
		}
	}
}
func TestRenewOnlyOurOwn(t *testing.T) {
	for _, managed := range []bool{true, false} {
		dir := t.TempDir()
		cert, err := issue(dir, []net.IP{net.ParseIP("203.0.113.33")}, time.Now().AddDate(-1, 0, 5))
		if err != nil {
			t.Fatal(err)
		}
		if !managed {
			if err := os.Remove(filepath.Join(dir, "custom-tls.sha256")); err != nil {
				t.Fatal(err)
			}
		}
		next, err := Bootstrap(dir, false)
		if err != nil || (Fingerprint(cert) != Fingerprint(next)) != managed {
			t.Fatal("unexpected renewal", err)
		}
	}
}
