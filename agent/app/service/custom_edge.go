package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Consult only the isolated supervisor's redacted snapshot. This also works
// when the panel has been installed under a nondefault directory.
func guardEdge(ports map[int]struct{}, site uint, certs []uint) error {
	if _, err := os.Lstat("/etc/1panel/edge.env"); os.IsNotExist(err) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client := http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(c, "unix", "/run/1panel-edge/control.sock")
		},
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://local/run", strings.NewReader(`{"op":"config","input":{}}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	unavailable := fmt.Errorf("无法核对 Xray 联动占用，请先检查 1pctl edge status 或撤销授权")
	if err != nil {
		return unavailable
	}
	defer res.Body.Close()
	var info struct {
		Revision          string
		ActiveUnavailable bool
		Active            *struct {
			Config struct {
				FrontPort, WebPort, XHTTPPort int
				CertID, OriginSite            string
			}
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&info) != nil ||
		info.Revision == "" || info.ActiveUnavailable {
		return unavailable
	}
	if info.Active == nil {
		return nil
	}
	p := info.Active.Config
	for _, port := range []int{p.FrontPort, p.WebPort, p.XHTTPPort} {
		if _, ok := ports[port]; ok {
			return fmt.Errorf("端口 %d 已由 Xray 联动保留，请选择其他端口", port)
		}
	}
	if site > 0 && fmt.Sprintf("%024x", site) == p.OriginSite {
		return fmt.Errorf("请先在 Xray 联动中解除网站关联")
	}
	for _, id := range certs {
		if fmt.Sprintf("%024x", id) == p.CertID {
			return fmt.Errorf("请先在 Xray 联动中更换证书")
		}
	}
	return nil
}
