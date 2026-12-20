// Package edge exposes a small, typed protocol to the isolated MyPanel worker.
// It accepts no executable, file path, socket path, origin address, or raw server configuration.
package edge

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const Socket = "/run/1panel-edge/control.sock"
const Authorization = "/etc/1panel/edge.env"

var client = &http.Client{
	Timeout:       140 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", Socket)
		},
	},
}

func Call(ctx context.Context, op string, input, result any) error {
	raw, err := json.Marshal(map[string]any{"op": op, "input": input})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://local/run", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("联动服务未响应，请检查 1pctl edge status 并刷新状态。")
	}
	defer res.Body.Close()
	reader := json.NewDecoder(io.LimitReader(res.Body, 256<<10))
	if res.StatusCode != 200 {
		var msg struct{ Error string }
		if reader.Decode(&msg) == nil && len(msg.Error) > 0 && len(msg.Error) < 512 {
			return errors.New(msg.Error)
		}
		return errors.New("联动服务拒绝了请求。")
	}
	if err = reader.Decode(result); err != nil {
		return errors.New("无法读取联动服务响应。")
	}
	return nil
}

type Public struct {
	Domain     string `json:"domain"`
	Bind       string `json:"bind"`
	FrontPort  int    `json:"frontPort"`
	WebPort    int    `json:"webPort"`
	XHTTPPort  int    `json:"xhttpPort"`
	CertID     string `json:"certId"`
	OriginSite string `json:"originSite"`
	LogLevel   string `json:"loglevel"`
}
type Profile struct {
	Public
	VisionID   string `json:"visionId,omitempty"`
	XHTTPID    string `json:"xhttpId,omitempty"`
	ShortID    string `json:"shortId,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	Decryption string `json:"decryption,omitempty"`
	Path       string `json:"path,omitempty"`
}
type Request struct {
	Action   string   `json:"action"`
	Revision string   `json:"revision"`
	Config   *Profile `json:"config,omitempty"`
	Ticket   string   `json:"ticket,omitempty"`
	Domain   string   `json:"confirmDomain,omitempty"`
	Saved    bool     `json:"saved,omitempty"`
}
type Snapshot struct {
	Version string `json:"version"`
	Created int64  `json:"created"`
	Config  struct {
		Public
		PublicKey        string `json:"publicKey"`
		CustomDecryption bool   `json:"customDecryption"`
	} `json:"config"`
	Fingerprint string `json:"fingerprint"`
	Until       int64  `json:"until"`
	OriginPort  int    `json:"originPort"`
}
type History struct {
	Revision            string    `json:"revision"`
	Desired             bool      `json:"desired"`
	Active              *Snapshot `json:"active"`
	Previous            *Snapshot `json:"previous"`
	ActiveUnavailable   bool      `json:"activeUnavailable"`
	PreviousUnavailable bool      `json:"previousUnavailable"`
}
type Website struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	Port   int    `json:"port"`
}
type Certificate struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Until int64  `json:"until"`
}
type Inventory struct {
	Websites     []Website      `json:"websites"`
	Certificates []Certificate  `json:"certificates"`
	Reserved     map[int]string `json:"-"`
	Domain       string         `json:"-"`
}
type Pair struct {
	Chain string `json:"chain"`
	Key   string `json:"key"`
}
type Input struct {
	Revision string   `json:"revision"`
	Config   *Profile `json:"config,omitempty"`
	TLS      *Pair    `json:"tls,omitempty"`
	Port     int      `json:"originPort,omitempty"`
}
type Plan struct {
	Input       Input  `json:"-"`
	Action      string `json:"action"`
	Domain      string `json:"domain"`
	FrontPort   int    `json:"frontPort"`
	Public      bool   `json:"public"`
	Credentials bool   `json:"credentials"`
	Ticket      string `json:"ticket"`
}

func Enabled() bool {
	s, err := os.Lstat(Authorization)
	return err == nil && s.Mode().IsRegular() && s.Mode().Perm()&0077 == 0
}
func ID(id uint) string { return fmt.Sprintf("%024x", id) }
func (inv Inventory) Bind(p Public) (int, error) {
	if p.Domain == "" || strings.EqualFold(p.Domain, inv.Domain) {
		return 0, errors.New("业务域名须独立于管理域名。")
	}
	for _, port := range []int{p.FrontPort, p.WebPort, p.XHTTPPort} {
		if name, ok := inv.Reserved[port]; ok {
			return 0, fmt.Errorf("端口 %d 已由%s使用，请选择其他端口。", port, name)
		}
	}
	if p.OriginSite == "" {
		return 0, nil
	}
	for _, s := range inv.Websites {
		if s.ID == p.OriginSite && strings.EqualFold(s.Domain, p.Domain) && (s.Port == 80 || s.Port >= 1024) {
			return s.Port, nil
		}
	}
	return 0, errors.New("来源站点必须为已启用且绑定相同域名的 HTTP 站点。")
}

func Prepare(req Request, h History, inv Inventory, cert func(string) (*Pair, error)) (Plan, error) {
	plan := Plan{Action: req.Action, Input: Input{Revision: req.Revision, Config: req.Config}}
	if h.Revision == "" || req.Revision != h.Revision {
		return plan, errors.New("状态已变更，请刷新后重试。")
	}
	if req.Action != "apply" && req.Config != nil {
		return plan, errors.New("此操作不接受配置。")
	}
	var p Public
	switch req.Action {
	case "stop":
		// Stopping is always possible even if the certificate, profile or site is gone.
		return plan, nil
	case "apply":
		if req.Config == nil {
			return plan, errors.New("请填写联动配置。")
		}
		p = req.Config.Public
		var err error
		plan.Input.TLS, err = cert(p.CertID)
		if err != nil {
			return plan, err
		}
		plan.Credentials = h.Active == nil || req.Config.VisionID != "" || req.Config.XHTTPID != "" ||
			req.Config.ShortID != "" || req.Config.Path != "" || req.Config.Decryption != "" || req.Config.PrivateKey != ""
	case "start", "restart", "rollback":
		current := h.Active
		if req.Action == "rollback" {
			current = h.Previous
		}
		if current == nil {
			return plan, errors.New("目标版本不可用，请刷新后重试。")
		}
		p = current.Config.Public
		port, err := inv.Bind(p)
		if err != nil {
			return plan, err
		}
		if port != current.OriginPort {
			return plan, errors.New("来源站点端口已改变，请重新保存配置。")
		}
	default:
		return plan, errors.New("不支持该联动操作。")
	}
	if req.Action == "apply" {
		port, err := inv.Bind(p)
		if err != nil {
			return plan, err
		}
		plan.Input.Port = port
	}
	plan.Domain = p.Domain
	plan.FrontPort = p.FrontPort
	plan.Public = p.Bind == "public" && (h.Desired || req.Action == "start" || req.Action == "restart")
	return plan, nil
}

// Only a digest is held for one minute. The second request re-resolves site
// bindings and certificates. Concurrent tabs and certificate changes fail closed.
type pending struct {
	Token  string
	Digest [32]byte
	Until  time.Time
}
type Confirmations struct {
	mu      sync.Mutex
	entries map[[32]byte]pending
}

func (table *Confirmations) Check(session string, req Request, p *Plan, now time.Time) error {
	if session == "" {
		return errors.New("请重新登录。")
	}
	owner := sha256.Sum256([]byte(session))
	body, err := json.Marshal([]any{p.Action, p.Input, p.Domain, p.Public, p.FrontPort})
	if err != nil {
		return err
	}
	digest := sha256.Sum256(body)
	table.mu.Lock()
	defer table.mu.Unlock()
	if table.entries == nil {
		table.entries = make(map[[32]byte]pending)
	}
	for k, v := range table.entries {
		if !now.Before(v.Until) {
			delete(table.entries, k)
		}
	}
	if req.Ticket == "" {
		if len(table.entries) >= 128 {
			return errors.New("待确认操作过多，请稍后重试。")
		}
		var token [24]byte
		if _, err = rand.Read(token[:]); err != nil {
			return err
		}
		p.Ticket = hex.EncodeToString(token[:])
		table.entries[owner] = pending{p.Ticket, digest, now.Add(time.Minute)}
		return nil
	}
	item, ok := table.entries[owner]
	delete(table.entries, owner)
	if !ok || item.Token != req.Ticket || item.Digest != digest {
		return errors.New("确认已过期或配置已变化，请重新校验。")
	}
	if p.Public && req.Domain != p.Domain {
		return errors.New("请输入完整业务域名确认开放。")
	}
	if p.Credentials && !req.Saved {
		return errors.New("请先保存新凭据。")
	}
	return nil
}
