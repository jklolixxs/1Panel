package xray

import (
	"context"
	"errors"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var nginxToken = regexp.MustCompile(`(?m)#[^\n]*|"([^"\\]|\\.)*"|'([^'\\]|\\.)*'|[{};]|[^\s{};#'"]+`)

type siteBlock struct {
	names   []string
	ports   []int
	paths   []string
	complex bool
	tls     map[int]bool
	front   []string
	altSvc  bool
}

// Read literal virtual hosts only. Never put nginx -T output in the response.
// Includes and dynamic locations cannot be resolved from the website DB.
func sourceBlocks(dump string) []siteBlock {
	var result []siteBlock
	var current siteBlock
	var words []string
	depth, start := 0, -1
	managed := false
	for _, token := range nginxToken.FindAllString(dump, -1) {
		if strings.HasPrefix(token, "#") {
			if strings.HasPrefix(token, "# configuration file ") {
				managed = strings.HasSuffix(strings.TrimSpace(token), "/"+gatewayFile+":")
			}
			continue
		}
		switch token {
		case "{":
			if !managed && start < 0 && len(words) == 1 && words[0] == "server" {
				start = depth
				current = siteBlock{tls: map[int]bool{}}
			} else if start >= 0 && len(words) >= 2 && words[0] == "location" {
				loc := words[len(words)-1]
				if strings.HasPrefix(loc, "/") && loc != "/" {
					current.paths = append(current.paths, loc)
				}
				if strings.Contains(words[1], "~") {
					current.complex = true
				}
			}
			depth++
		case "}":
			depth--
			if start >= 0 && start == depth {
				result = append(result, current)
				start = -1
			}
		case ";":
			if start >= 0 && depth == start+1 && len(words) >= 2 {
				switch words[0] {
				case "server_name":
					for _, n := range words[1:] {
						current.names = append(current.names, strings.ToLower(n))
					}
				case "add_header":
					if strings.EqualFold(words[1], "Alt-Svc") {
						current.altSvc = true
					}
				case "listen":
					n := words[1]
					address := "0.0.0.0"
					if h, p, err := net.SplitHostPort(n); err == nil {
						address = h
						if address == "*" {
							address = "0.0.0.0"
						}
						n = p
					}
					if n == "443" && !slices.Contains(words, "quic") && net.ParseIP(address) != nil {
						current.front = append(current.front, address)
					}
					if slices.Contains(words, "quic") || address != "0.0.0.0" && address != "127.0.0.1" {
						break
					}
					if port, err := strconv.Atoi(n); err == nil {
						current.ports = append(current.ports, port)
						current.tls[port] = slices.Contains(words, "ssl")
					}
				case "include":
					current.complex = true
				}
			}
		default:
			words = append(words, strings.Trim(token, "\"'"))
			continue
		}
		words = nil
	}
	return result
}

func (s Service) nginxDump(ctx context.Context, web Container) (string, []byte, error) {
	for _, bin := range []string{"nginx", "openresty"} {
		if data, err := s.run(ctx, "exec", web.ID, bin, "-T"); err == nil {
			return bin, data, nil
		}
	}
	return "", nil, errors.New("OpenResty 校验失败，请检查主配置、已有站点及 HTTP/2 模块。")
}

func (s Service) preflight(ctx context.Context, web Container, w Workspace, p *plan, inv Inventory) (string, error) {
	_, raw, err := s.nginxDump(ctx, web)
	if err != nil {
		return "", err
	}
	blocks := sourceBlocks(string(raw))
	// Include independently managed virtual hosts in the impact list.
	for _, b := range blocks {
		if b.altSvc {
			p.Warnings = append(p.Warnings, "来源网站发布了 Alt-Svc，请核对 HTTP/3 和 UDP 443 的可用性。")
		}
		for _, addr := range b.front {
			if !overlap(net.ParseIP(addr), net.ParseIP(p.Listen)) {
				continue
			}
			named := false
			for _, name := range b.names {
				if domainOK(name) || strings.HasPrefix(name, "*.") && domainOK(strings.TrimPrefix(name, "*.")) {
					p.Affected = append(p.Affected, name)
					named = true
				}
			}
			if !named {
				p.Affected = append(p.Affected, "未命名或默认站点 "+net.JoinHostPort(addr, "443"))
			}
		}
	}
	slices.Sort(p.Affected)
	p.Affected = slices.Compact(p.Affected)
	for _, v := range p.Hosts {
		if v.Origin == 0 {
			continue
		}
		found := 0
		for _, block := range blocks {
			if !slices.Contains(block.names, v.Domain) || !slices.Contains(block.ports, v.Origin) {
				continue
			}
			found++
			if block.tls[v.Origin] != v.HTTPS {
				p.Conflict += v.Domain + " 的 HTTP / HTTPS 与来源监听不匹配。"
			}
			for _, route := range v.Routes {
				for _, loc := range block.paths {
					if pathOverlap(route.Path, loc) {
						p.Conflict += v.Domain + " 的 " + route.Path + " 与原网站路径 " + loc + " 重叠。"
					}
				}
			}
			if len(v.Routes) > 0 && block.complex {
				p.Warnings = append(p.Warnings, v.Domain+" 含 include 或正则路径，请核对业务路径无冲突。")
			}
		}
		if found != 1 {
			p.Conflict += v.Domain + " 未能在 OpenResty 中确认唯一的来源监听。"
		}
	}
	table := inspectSockets(w.container.pid)
	if w.container.State != "running" {
		table = inspectSockets(os.Getpid())
	}
	mapped, err := s.mappedPorts(ctx)
	if err != nil {
		return "", err
	}
	for _, v := range p.Hosts {
		for _, n := range v.Routes {
			state := table.state(n.Listen, n.Port, "tcp")
			switch {
			case mapped.state(n.Listen, n.Port, "tcp") == "occupied" || state == "occupied":
				p.Conflict += v.Domain + " 的后端 " + n.Tag + " 端口被其他进程或容器占用。"
			case state == "unknown":
				p.Conflict += v.Domain + " 的后端 " + n.Tag + " 监听归属未确认。"
			case state == "missing":
				p.Warnings = append(p.Warnings, v.Domain+" 的后端 "+n.Tag+" 尚未监听，请先确认入站已加载再使用此路径。")
			}
		}
	}
	p.CanPrepare = p.CanPrepare && p.Conflict == ""
	if mapped.state(p.Listen, 443, "tcp") == "occupied" {
		p.Conflict += " 目标地址的 TCP 443 已由其他容器发布，请先核对 Docker 端口映射。"
	}
	if mapped.state(p.Listen, 443, "udp") == "occupied" {
		p.Warnings = append(p.Warnings, "Docker 已发布 UDP 443，请核对 HTTP/3 和 Alt-Svc。")
	}
	if mapped.state("127.0.0.1", p.Mapping.WebPort, "tcp") == "occupied" {
		p.CanPrepare = false
		p.Conflict += " 本机回落端口与 Docker 端口映射冲突。"
	}
	tcp := table.state(p.Listen, 443, "tcp")
	if tcp == "occupied" || tcp == "unknown" {
		p.Conflict += " 无法确认 TCP 443 可用或属于所选 Xray，请先核对占用及网站迁移。"
	}
	if tcp == "missing" {
		p.Warnings = append(p.Warnings, "TCP 443 尚未由 Xray 监听。请先应用网站配置，再单独确认启动或重启容器。")
	}
	if status := table.state(p.Listen, 443, "udp"); status == "occupied" || status == "listening" {
		p.Warnings = append(p.Warnings, "UDP 443 正在使用，HTTP/3 不经过此 TCP 入口，请核对 Alt-Svc。")
	}
	if len(p.Affected) > 0 {
		p.Conflict += " 存在使用 443 的网站，请先在网站板块调整监听并确认替代入口。"
	}
	slices.Sort(p.Warnings)
	p.Warnings = slices.Compact(p.Warnings)
	return hash(raw), nil
}
