package xray

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type HostCheck struct {
	Domain string `json:"domain"`
	Status int    `json:"status"`
	Error  string `json:"error,omitempty"`
}

// Check a website only, with an exact certificate pin and a fixed local TCP
// address. Do not resolve the public DNS name, follow a redirect, or send any
// application credentials. No requests go to optional proxy backends.
func websiteCheck(ctx context.Context, a Active, v virtualHost, address string, direct bool) HostCheck {
	result := HostCheck{Domain: v.Domain}
	transport := &http.Transport{
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      true,
		MaxResponseHeaderBytes: 64 << 10,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := (&net.Dialer{Timeout: 900 * time.Millisecond}).DialContext(ctx, "tcp", address)
			if err == nil && direct && a.Mapping.ProxyVersion != 0 {
				conn.SetWriteDeadline(time.Now().Add(time.Second))
				if _, err = fmt.Fprintf(conn, "PROXY TCP4 127.0.0.1 127.0.0.1 55555 %d\r\n", a.Mapping.WebPort); err != nil {
					conn.Close()
					return nil, err
				}
				conn.SetWriteDeadline(time.Time{})
			}
			return conn, err
		},
		TLSClientConfig: &tls.Config{
			ServerName: v.Domain, MinVersion: tls.VersionTLS13,
			// The administrator explicitly selected this local leaf. Public
			// trust is separate and is never asserted by this check.
			InsecureSkipVerify: true,
			VerifyConnection: func(cs tls.ConnectionState) error {
				if cs.NegotiatedProtocol != "h2" || len(cs.PeerCertificates) == 0 {
					return errWeb
				}
				leaf := cs.PeerCertificates[0]
				if hash(leaf.Raw) != v.Fingerprint || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
					return errWeb
				}
				return leaf.VerifyHostname(v.Domain)
			},
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 4 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+v.Domain+"/", nil)
	if err != nil {
		result.Error = "网站域名无效"
		return result
	}
	if a.Probe {
		if len(a.Revision) != 64 {
			result.Error = "缺少已确认的联动版本"
			return result
		}
		req.Header.Set("X-Fallback-Check", a.Revision[:24])
	}
	resp, err := client.Do(req)
	if err != nil {
		result.Error = "证书、TLS 1.3、HTTP/2 或页面响应未通过检查"
		return result
	}
	defer resp.Body.Close()
	if a.Probe && resp.Header.Get("X-Fallback-Generation") != a.Revision[24:48] {
		// Leave Status unset so checkWebsites retries a stale worker.
		result.Error = "尚未确认 OpenResty 已加载当前版本"
		return result
	}
	result.Status = resp.StatusCode
	if resp.StatusCode >= 500 || resp.StatusCode == 421 || resp.StatusCode == 400 {
		result.Error = "来源返回 HTTP " + strconv.Itoa(resp.StatusCode)
	} else if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc, err := resp.Location(); err == nil && strings.EqualFold(loc.Hostname(), v.Domain) && (loc.Path == "" || loc.Path == "/") && loc.RawQuery == "" {
			result.Error = "来源重定向回同一地址，可能存在循环"
		}
	}
	return result
}

func checkWebsites(ctx context.Context, a Active, addr string, direct bool) []HostCheck {
	results := make([]HostCheck, len(a.Hosts))
	var group sync.WaitGroup
	semaphore := make(chan struct{}, 8)
	for i, v := range a.Hosts {
		semaphore <- struct{}{}
		group.Go(func() {
			defer func() { <-semaphore }()
			for attempt := 0; attempt < 8; attempt++ {
				if err := ctx.Err(); err != nil {
					results[i] = HostCheck{Domain: v.Domain, Error: "检查超时"}
					return
				}
				if direct || attempt > 0 {
					time.Sleep(180 * time.Millisecond)
				}
				results[i] = websiteCheck(ctx, a, v, addr, direct)
				if results[i].Error == "" || results[i].Status != 0 || !direct {
					return
				}
			}
		})
	}
	group.Wait()
	return results
}

func firstFailure(results []HostCheck) error {
	for _, v := range results {
		if v.Error != "" {
			return errors.New(v.Domain + " · " + v.Error)
		}
	}
	return nil
}

func verifyLive(ctx context.Context, a Active) error {
	return firstFailure(checkWebsites(ctx, a, "127.0.0.1:"+strconv.Itoa(a.Mapping.WebPort), true))
}

// Only a confirmed, current, non-encrypted REALITY entry owned by this
// container may be checked. Unrelated listeners and remote IPs are excluded.
func (s Service) verifyEntry(ctx context.Context, w Workspace, a *Active) error {
	if a == nil || a.Prepared || a.Handoff || len(a.Hosts) == 0 || a.Token != w.Token || w.container.State != "running" || w.container.Network != "host" {
		return errChanged
	}
	snapshot := w.scan()
	n, err := snapshot.find(a.Entry, "entry")
	if err != nil || n.Offline || n.Port != 443 || len(snapshot.Errors) > 0 || selectedHash(a.Link, snapshot) != a.SourceHash {
		return errChanged
	}
	if snapshot.Changed {
		return errors.New("配置文件在启动后发生过变化，请先确认重启容器。")
	}
	ip := net.ParseIP(n.Listen)
	if ip == nil || inspectSockets(w.container.pid).state(n.Listen, 443, "tcp") != "listening" {
		return errors.New("尚未确认所选 Xray 正在监听 TCP 443。")
	}
	if ip.IsUnspecified() {
		if ip.To4() != nil {
			ip = net.IPv4(127, 0, 0, 1)
		} else {
			ip = net.IPv6loopback
		}
	} else {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return errChanged
		}
		local := false
		for _, addr := range addrs {
			if x, ok := addr.(*net.IPNet); ok && x.IP.Equal(ip) {
				local = true
			}
		}
		if !local {
			return errors.New("仅能核对本机监听地址。")
		}
	}
	a.Checks = checkWebsites(ctx, *a, net.JoinHostPort(ip.String(), "443"), false)
	a.Verified = time.Now().UnixMilli()
	return nil
}
