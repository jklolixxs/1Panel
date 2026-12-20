// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const peerDNS = "personal-peer.invalid"

func identity(dir string) (tls.Certificate, error) {
	file := filepath.Join(dir, "identity.pem")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return tls.Certificate{}, e
		}
		number, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if e != nil {
			return tls.Certificate{}, e
		}
		tmpl := &x509.Certificate{SerialNumber: number, Subject: pkix.Name{CommonName: "Personal 1Panel node"}, DNSNames: []string{peerDNS},
			NotBefore: time.Now().Add(-5 * time.Minute), NotAfter: time.Now().AddDate(3, 0, 0),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
		der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
		if e != nil {
			return tls.Certificate{}, e
		}
		pk, e := x509.MarshalPKCS8PrivateKey(key)
		if e != nil {
			return tls.Certificate{}, e
		}
		data = append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})...)
		if err = writePrivate(file, data); err != nil {
			return tls.Certificate{}, err
		}
	} else if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}
func encodeCert(id tls.Certificate) string {
	return base64.StdEncoding.EncodeToString(id.Certificate[0])
}
func decodeCert(b string) (*x509.Certificate, error) {
	der, err := base64.StdEncoding.DecodeString(b)
	if err != nil || len(der) > 2048 || base64.StdEncoding.EncodeToString(der) != b {
		return nil, errors.New("无效的节点证书")
	}
	c, err := x509.ParseCertificate(der)
	if err != nil || c.IsCA || c.VerifyHostname(peerDNS) != nil || c.PublicKeyAlgorithm != x509.Ed25519 || c.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature) != nil {
		return nil, errors.New("节点证书不匹配")
	}
	return c, nil
}

type link struct {
	peer        Peer
	fingerprint string
	tls         *tls.Config
}

func (a *app) trust() (*tls.Config, error) {
	pool := x509.NewCertPool()
	a.links = make(map[string]*link)
	allowed := map[string]bool{}
	for _, p := range a.cfg.Peers {
		cert, err := decodeCert(p.Certificate)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(cert.Raw, a.id.Certificate[0]) {
			return nil, errors.New("不能配对自身")
		}
		pool.AddCert(cert)
		roots := x509.NewCertPool()
		roots.AddCert(cert)
		fingerprint := digest(cert.Raw)
		allowed[fingerprint] = true
		client := &tls.Config{MinVersion: tls.VersionTLS13, ServerName: peerDNS, RootCAs: roots, Certificates: []tls.Certificate{a.id}, VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || !bytes.Equal(cert.Raw, cs.PeerCertificates[0].Raw) {
				return errors.New("节点身份已变化")
			}
			return nil
		}}
		a.links[p.Name] = &link{p, fingerprint, client}
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{a.id}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || !allowed[digest(cs.PeerCertificates[0].Raw)] {
				return errors.New("未配对的节点")
			}
			return nil
		}}, nil
}
func (l *link) get(ctx context.Context, path string, value any) error {
	tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: l.tls}
	client := &http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: noRedirect}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+l.peer.Address+path, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("节点无法访问，请核对地址、证书、授权与时间")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("对方尚未发布资源，或未授权本机读取")
	}
	if err = decode(io.LimitReader(resp.Body, wireLimit), value); err != nil {
		return errors.New("节点响应格式无效")
	}
	return nil
}

type health struct {
	Time   int64   `json:"time"`
	Uptime int64   `json:"uptime"`
	Load   float64 `json:"load"`
	Memory int64   `json:"memory"`
	Used   int64   `json:"used"`
	Disk   int64   `json:"disk"`
	Free   int64   `json:"free"`
	Ready  int     `json:"ready"`
	Total  int     `json:"total"`
}

func (a *app) health() health {
	h := health{Time: time.Now().UnixMilli()}
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		_, _ = fmt.Sscan(string(raw), &h.Load)
	}
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		var up float64
		_, _ = fmt.Sscan(string(raw), &up)
		h.Uptime = int64(up)
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		var available int64
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			n, _ := strconv.ParseInt(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				h.Memory = n * 1024
			case "MemAvailable:":
				available = n * 1024
			}
		}
		h.Used = h.Memory - available
	}
	diskHealth(&h)
	for _, g := range a.groups {
		for _, n := range g.snapshot().Nodes {
			h.Total++
			if n.Healthy && !n.Drained {
				h.Ready++
			}
		}
	}
	return h
}

type peerStatus struct {
	Name        string  `json:"name"`
	Group       string  `json:"group"`
	Address     string  `json:"address"`
	Fingerprint string  `json:"fingerprint"`
	Share       bool    `json:"share"`
	Health      *health `json:"health"`
	Error       string  `json:"error,omitempty"`
}

func (a *app) peers(ctx context.Context) []peerStatus {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	result := make([]peerStatus, len(a.cfg.Peers))
	for i, p := range a.cfg.Peers {
		wg.Go(func() {
			l := a.links[p.Name]
			row := peerStatus{Name: p.Name, Group: p.Group, Address: p.Address, Share: p.Share, Fingerprint: l.fingerprint}
			var h health
			if err := l.get(ctx, "/status", &h); err != nil {
				row.Error = err.Error()
			} else {
				row.Health = &h
			}
			result[i] = row
		})
	}
	wg.Wait()
	return result
}

// Only read-only health and explicitly published static resources are reachable
// over the mutually authenticated listener. The local control API is Unix-only.
func (a *app) servePeer(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
		http.NotFound(w, r)
		return
	}
	fp := digest(r.TLS.PeerCertificates[0].Raw)
	for _, l := range a.links {
		if l.fingerprint != fp {
			continue
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/status" {
			_ = json.NewEncoder(w).Encode(a.health())
			return
		}
		if l.peer.Share && (r.URL.Path == "/manifest" || r.URL.Path == "/bundle") {
			b := a.export.Load()
			if b == nil {
				break
			}
			if r.URL.Path == "/manifest" {
				_ = json.NewEncoder(w).Encode(b.manifest())
			} else {
				_ = json.NewEncoder(w).Encode(b)
			}
			return
		}
	}
	http.NotFound(w, r)
}
