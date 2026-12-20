// SPDX-License-Identifier: GPL-3.0-only
package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

type Request struct {
	Op       string `json:"op"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Port     int    `json:"port"`
	Revision string `json:"revision"`
}

const Socket = "/run/1panel-personal/control.sock"

func Service(ctx context.Context, cmd Request) (json.RawMessage, error) {
	switch cmd.Op {
	case "status", "peers", "preview", "preview-revert", "pull", "revert", "policy", "drain", "resume":
	default:
		return nil, errors.New("不支持的服务操作")
	}
	raw, err := json.Marshal(cmd)
	if err != nil || len(raw) > 4096 {
		return nil, errors.New("请求无效")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://personal/panel", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", Socket)
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 35 * time.Second,
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("增强服务未响应，请检查 1pctl personal status")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err != nil || !json.Valid(body) {
		return nil, errors.New("无法读取增强服务响应")
	}
	if res.StatusCode != 200 {
		var msg struct{ Error string }
		if json.Unmarshal(body, &msg) == nil && len(msg.Error) > 0 && len(msg.Error) < 300 {
			return nil, errors.New(msg.Error)
		}
		return nil, errors.New("增强服务拒绝了该请求")
	}
	return body, nil
}
