package xray

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
)

// A host-network container shares the socket table with other processes.
// Only an inode owned by the selected process proves the listener is its own.
type socket struct {
	address   net.IP
	port      int
	transport string
	owned     bool
}
type sockets struct {
	list      []socket
	known     bool
	ownership bool
}

func parseSockets(text []byte, transport string, owned map[string]bool) []socket {
	var result []socket
	scanner := bufio.NewScanner(strings.NewReader(string(text)))
	for scanner.Scan() {
		row := strings.Fields(scanner.Text())
		if len(row) < 10 || transport == "tcp" && row[3] != "0A" || transport == "udp" && row[3] != "07" {
			continue
		}
		raw, n, ok := strings.Cut(row[1], ":")
		if !ok {
			continue
		}
		addr, err := hex.DecodeString(raw)
		if err != nil || len(addr) != 4 && len(addr) != 16 {
			continue
		}
		// Linux procfs uses native endian 32-bit words on the supported hosts.
		for k := 0; k < len(addr); k += 4 {
			slices.Reverse(addr[k : k+4])
		}
		port, err := strconv.ParseUint(n, 16, 16)
		if err != nil {
			continue
		}
		result = append(result, socket{net.IP(addr), int(port), transport, owned[row[9]]})
	}
	return result
}

func inspectSockets(pid int) sockets {
	var s sockets
	if pid <= 0 {
		return s
	}
	proc := fmt.Sprintf("/proc/%d/", pid)
	own := map[string]bool{}
	if files, err := os.ReadDir(proc + "fd"); err == nil {
		s.ownership = true
		for _, file := range files {
			target, err := os.Readlink(proc + "fd/" + file.Name())
			if os.IsPermission(err) {
				s.ownership = false
			}
			if strings.HasPrefix(target, "socket:[") {
				own[strings.TrimSuffix(target[8:], "]")] = true
			}
		}
	}
	for _, kind := range []string{"tcp", "tcp6", "udp", "udp6"} {
		data, err := os.ReadFile(proc + "net/" + kind)
		if err != nil {
			if strings.HasSuffix(kind, "6") && os.IsNotExist(err) {
				continue
			}
			return sockets{}
		}
		s.list = append(s.list, parseSockets(data, strings.TrimSuffix(kind, "6"), own)...)
	}
	s.known = true
	return s
}

func overlap(a, b net.IP) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Equal(b) || a.IsUnspecified() && (a.To4() == nil || b.To4() != nil) || b.IsUnspecified() && (b.To4() == nil || a.To4() != nil)
}

func (s sockets) state(addr string, port int, transport string) string {
	ip := net.ParseIP(addr)
	if ip == nil || !s.known || port == 0 {
		return "unknown"
	}
	status := "missing"
	for _, l := range s.list {
		if l.port != port || transport != l.transport || !overlap(ip, l.address) {
			continue
		}
		if l.owned && (l.address.Equal(ip) || l.address.IsUnspecified() && (l.address.To4() == nil || ip.To4() != nil)) {
			return "listening"
		}
		status = "occupied"
		if !s.ownership {
			status = "unknown"
		}
	}
	return status
}

// With Docker's userland proxy disabled a published host port can be taken
// via NAT without a corresponding listening socket in the host namespace.
// Inspect the live port bindings of all running containers, including services
// that are intentionally omitted from the Xray and OpenResty selectors.
func (s Service) mappedPorts(ctx context.Context) (sockets, error) {
	t := sockets{known: true, ownership: true}
	err := s.inspectDocker(ctx, "", func(d inspected) {
		if d.State.Status != "running" || d.HostConfig.NetworkMode == "host" {
			return
		}
		for internal, bindings := range d.NetworkSettings.Ports {
			_, transport, ok := strings.Cut(internal, "/")
			if !ok || transport != "tcp" && transport != "udp" {
				continue
			}
			for _, b := range bindings {
				port, err := strconv.Atoi(b.HostPort)
				if err != nil || !portOK(port) {
					continue
				}
				ip := net.ParseIP(b.HostIP)
				if b.HostIP == "" {
					ip = net.IPv6unspecified
				}
				if ip != nil {
					t.list = append(t.list, socket{address: ip, port: port, transport: transport})
				}
			}
		}
	})
	return t, err
}
func (s Service) checkPublished(ctx context.Context, n node) error {
	ports, err := s.mappedPorts(ctx)
	if err != nil {
		return err
	}
	for _, kind := range strings.Split(n.Transport, ",") {
		if ports.state(n.Listen, n.Port, kind) == "occupied" {
			return fmt.Errorf("其他容器已发布 %s %d，和所选监听地址冲突。请先核对 Docker 端口映射。", strings.ToUpper(kind), n.Port)
		}
	}
	return nil
}
