package xray

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
)

func TestParseSocketsAndOwnership(t *testing.T) {
	raw := []byte("sl local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode ref pointer\n" +
		"0: 0100007F:864B 00000000:0000 0A 00000000:00000000 00:00000000 00:00000000 00000000 0 12345 1 00000000 0\n")
	got := parseSockets(raw, "tcp", map[string]bool{"12345": true})
	if len(got) != 1 || !got[0].address.Equal(net.IPv4(127, 0, 0, 1)) || got[0].port != 34379 || !got[0].owned {
		t.Fatalf("%+v", got)
	}
	s := sockets{known: true, ownership: true, list: got}
	if s.state("127.0.0.1", 34379, "tcp") != "listening" {
		t.Fatal("owned listener not detected")
	}
	if s.state("0.0.0.0", 34379, "tcp") != "occupied" {
		t.Fatal("foreign listener not detected")
	}
	if s.state("127.0.0.1", 34380, "tcp") != "missing" {
		t.Fatal("missing listener")
	}
}

func TestDockerPublishedPorts(t *testing.T) {
	id := strings.Repeat("c", 64)
	raw := []byte(`[{"Id":"` + id + `","Name":"/unrelated","HostConfig":{"NetworkMode":"bridge"},"State":{"Status":"running"},"NetworkSettings":{"Ports":{"8443/tcp":[{"HostIp":"192.0.2.10","HostPort":"443"}],"8443/udp":[{"HostIp":"::","HostPort":"443"}],"8888/tcp":null}}}]`)
	s := Service{run: func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "ps" {
			return []byte(id), nil
		}
		if args[0] == "inspect" {
			return raw, nil
		}
		t.Fatal(args)
		return nil, nil
	}}
	ctx := context.Background()
	other, err := s.containers(ctx, "")
	if err != nil || len(other) != 0 {
		t.Fatal("unrelated containers in selectors", err)
	}
	entry := node{Listen: "0.0.0.0", Port: 443, Transport: "tcp"}
	if s.checkPublished(ctx, entry) == nil {
		t.Fatal("NAT collision missed")
	}
	entry.Listen = "192.0.2.11"
	if err := s.checkPublished(ctx, entry); err != nil {
		t.Fatal("different IPv4 address blocked", err)
	}
	entry.Transport = "udp"
	if err := s.checkPublished(ctx, entry); err == nil {
		t.Fatal("dual stack UDP collision missed")
	}
	entry.Port = 8443
	if err := s.checkPublished(ctx, entry); err != nil {
		t.Fatal("container-internal port counted as published", err)
	}
	var docs []inspected
	if err := json.Unmarshal(raw, &docs); err != nil {
		t.Fatal(err)
	}
	docs[0].State.Status = "exited"
	raw, _ = json.Marshal(docs)
	ports, err := s.mappedPorts(ctx)
	if err != nil || len(ports.list) != 0 {
		t.Fatal("stopped container reserved ports")
	}
}
