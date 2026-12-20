// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	crs "github.com/corazawaf/coraza-coreruleset/v4"
	"github.com/corazawaf/coraza/v3"
	connector "github.com/corazawaf/coraza/v3/http"
	"github.com/corazawaf/coraza/v3/types"
)

type Policy struct {
	Mode    string `json:"mode"`
	Drained []int  `json:"drained"`
}
type RuleEvent struct {
	Time int64  `json:"time"`
	Rule int    `json:"rule"`
	Mode string `json:"mode"`
}
type Backend struct {
	Port     int   `json:"port"`
	Healthy  bool  `json:"healthy"`
	Drained  bool  `json:"drained"`
	Status   int   `json:"status"`
	Latency  int64 `json:"latency"`
	Requests int64 `json:"requests"`
}
type GatewayStatus struct {
	Domain   string      `json:"domain"`
	Port     int         `json:"port"`
	Health   string      `json:"health"`
	Mode     string      `json:"mode"`
	Revision string      `json:"revision"`
	Nodes    []Backend   `json:"nodes"`
	Events   []RuleEvent `json:"events"`
	Requests int64       `json:"requests"`
	Rejected int64       `json:"rejected"`
	Hits     int64       `json:"hits"`
	Failures int64       `json:"failures"`
	Checked  int64       `json:"checked"`
}
type proxyGroup struct {
	mu       sync.Mutex
	changes  sync.Mutex
	config   Gateway
	policy   Policy
	state    GatewayStatus
	path     string
	next     int
	handler  http.Handler
	proxies  map[int]*httputil.ReverseProxy
	capacity chan struct{}
}

func (p *proxyGroup) snapshot() GatewayStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state
	s.Nodes = slices.Clone(s.Nodes)
	s.Events = slices.Clone(s.Events)
	return s
}
func address(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }
func newGroup(dir string, g Gateway) (*proxyGroup, error) {
	p := &proxyGroup{config: g, path: filepath.Join(dir, "policy-"+g.Domain+".json"), capacity: make(chan struct{}, 32),
		state: GatewayStatus{Domain: g.Domain, Port: g.Port, Health: g.Health, Events: []RuleEvent{}}, proxies: map[int]*httputil.ReverseProxy{}}
	for _, port := range g.Backends {
		p.state.Nodes = append(p.state.Nodes, Backend{Port: port})
		upstream := &url.URL{Scheme: "http", Host: address(port)}
		p.proxies[port] = &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(upstream)
				r.Out.Host = g.Domain
				r.Out.Header.Del("X-Real-IP")
				r.Out.Header.Del("X-Forwarded-Server")
				r.Out.Header.Del("Proxy")
				r.SetXForwarded()
				if proto := r.In.Header.Get("X-Forwarded-Proto"); proto == "https" {
					r.Out.Header.Set("X-Forwarded-Proto", "https")
				}
			},
			Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: 35 * time.Second, MaxIdleConnsPerHost: 8, MaxConnsPerHost: 32},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
				p.mu.Lock()
				for i := range p.state.Nodes {
					if p.state.Nodes[i].Port == port {
						p.state.Nodes[i].Healthy = false
					}
				}
				p.state.Failures++
				p.mu.Unlock()
				http.Error(w, "Backend unavailable", http.StatusBadGateway)
			},
		}
	}
	policy := Policy{Mode: "observe"}
	f, err := os.Open(p.path)
	if err == nil {
		defer f.Close()
		if err = decode(f, &policy); err != nil {
			return nil, err
		}
		// A changed terminal configuration may have retired a backend.
		policy.Drained = slices.DeleteFunc(policy.Drained, func(i int) bool { return !slices.Contains(g.Backends, i) })
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(policy.Drained) >= len(g.Backends) {
		return nil, errors.New("所有后端都处于维护状态，请先检查策略")
	}
	if err = p.apply(policy, false); err != nil {
		return nil, err
	}
	return p, nil
}
func (p *proxyGroup) build(mode string) (http.Handler, error) {
	switch mode {
	case "off":
		return http.HandlerFunc(p.proxy), nil
	case "observe", "block":
	default:
		return nil, errors.New("不支持该防护模式")
	}
	engine := "DetectionOnly"
	if mode == "block" {
		engine = "On"
	}
	rules := fmt.Sprintf(`
Include @coraza.conf-recommended
SecRuleEngine %s
SecAuditEngine Off
SecResponseBodyAccess Off
SecRequestBodyLimit 8388608
SecRequestBodyInMemoryLimit 131072
SecRequestBodyLimitAction Reject
Include @crs-setup.conf.example
Include @owasp_crs/*.conf
`, engine)
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithRootFS(crs.FS).WithDirectives(rules).WithErrorCallback(func(rule types.MatchedRule) {
		// No raw headers, query strings, bodies, source IPs, cookies or rule data in the panel.
		p.mu.Lock()
		defer p.mu.Unlock()
		p.state.Hits++
		p.state.Events = append([]RuleEvent{{time.Now().UnixMilli(), rule.Rule().ID(), mode}}, p.state.Events...)
		if len(p.state.Events) > 30 {
			p.state.Events = p.state.Events[:30]
		}
	}))
	if err != nil {
		return nil, fmt.Errorf("加载规则集失败: %w", err)
	}
	return connector.WrapHandler(waf, http.HandlerFunc(p.proxy)), nil
}
func (p *proxyGroup) apply(policy Policy, persist bool) error {
	handler := p.handler
	var err error
	if handler == nil || policy.Mode != p.policy.Mode {
		if handler, err = p.build(policy.Mode); err != nil {
			return err
		}
	}
	if persist {
		if err = writePrivate(p.path, asJSON(policy)); err != nil {
			return err
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handler, p.policy = handler, policy
	p.state.Mode = policy.Mode
	p.state.Revision = digest(asJSON([]any{p.config, policy}))
	for i, n := range p.state.Nodes {
		p.state.Nodes[i].Drained = slices.Contains(policy.Drained, n.Port)
	}
	return nil
}
func (p *proxyGroup) change(req command) error {
	p.changes.Lock()
	defer p.changes.Unlock()
	s := p.snapshot()
	if req.Revision != s.Revision {
		return errors.New("策略已变化，请刷新")
	}
	next := p.policy
	next.Drained = slices.Clone(next.Drained)
	switch req.Op {
	case "policy":
		next.Mode = req.Mode
	case "drain", "resume":
		if !slices.Contains(p.config.Backends, req.Port) {
			return errors.New("没有此后端")
		}
		next.Drained = slices.DeleteFunc(next.Drained, func(i int) bool { return i == req.Port })
		if req.Op == "drain" {
			if !slices.ContainsFunc(s.Nodes, func(n Backend) bool { return n.Port != req.Port && n.Healthy && !n.Drained }) {
				return errors.New("至少需要保留一个健康后端")
			}
			next.Drained = append(next.Drained, req.Port)
		}
	default:
		return errors.New("操作无效")
	}
	return p.apply(next, true)
}

type sentKey struct{}

func (p *proxyGroup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	if !strings.EqualFold(host, p.config.Domain) || r.URL.IsAbs() || r.Method == http.MethodConnect {
		http.Error(w, "Wrong host", http.StatusMisdirectedRequest)
		return
	}
	select {
	case p.capacity <- struct{}{}:
		defer func() { <-p.capacity }()
	default:
		http.Error(w, "Busy", 503)
		return
	}
	p.mu.Lock()
	h := p.handler
	p.state.Requests++
	p.mu.Unlock()
	var reached atomic.Bool
	if r.ContentLength > 8<<20 {
		http.Error(w, "Request too large", 413)
	} else {
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sentKey{}, &reached)))
	}
	if !reached.Load() {
		p.mu.Lock()
		p.state.Rejected++
		p.mu.Unlock()
	}
}
func (p *proxyGroup) proxy(w http.ResponseWriter, r *http.Request) {
	r.Context().Value(sentKey{}).(*atomic.Bool).Store(true)
	p.mu.Lock()
	var target *httputil.ReverseProxy
	for range p.state.Nodes {
		n := &p.state.Nodes[p.next]
		p.next = (p.next + 1) % len(p.state.Nodes)
		if n.Healthy && !n.Drained {
			target = p.proxies[n.Port]
			n.Requests++
			break
		}
	}
	if target == nil {
		p.state.Failures++
	}
	p.mu.Unlock()
	if target == nil {
		http.Error(w, "No healthy backend", http.StatusServiceUnavailable)
		return
	}
	// Never replay a request on connection failure. The next request can use a healthy peer.
	target.ServeHTTP(w, r)
}
func noRedirect(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
func (p *proxyGroup) probe(ctx context.Context) {
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: noRedirect, Transport: &http.Transport{DisableKeepAlives: true}}
	var wg sync.WaitGroup
	for i, port := range p.config.Backends {
		wg.Go(func() {
			req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+address(port)+p.config.Health, nil)
			req.Host = p.config.Domain
			start := time.Now()
			res, err := client.Do(req)
			code := 0
			if err == nil {
				code = res.StatusCode
				_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 2048))
				res.Body.Close()
			}
			p.mu.Lock()
			n := &p.state.Nodes[i]
			n.Status = code
			n.Latency = time.Since(start).Milliseconds()
			n.Healthy = code >= 200 && code < 300
			p.mu.Unlock()
		})
	}
	wg.Wait()
	p.mu.Lock()
	p.state.Checked = time.Now().UnixMilli()
	p.mu.Unlock()
}
func (p *proxyGroup) monitor(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		p.probe(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
