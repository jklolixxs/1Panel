package xray

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

func (r GenerateRequest) renderTUICPasswords(g Generated) (Generated, error) {
	var cfg struct {
		Inbounds []json.RawMessage `json:"inbounds"`
	}
	if err := json.Unmarshal([]byte(g.Content), &cfg); err != nil {
		return Generated{}, err
	}
	var inbound map[string]json.RawMessage
	if err := json.Unmarshal(cfg.Inbounds[0], &inbound); err != nil {
		return Generated{}, err
	}
	var users []map[string]string
	if err := json.Unmarshal(inbound["users"], &users); err != nil {
		return Generated{}, err
	}
	changed := false
	for i, c := range r.Clients {
		if c.Password != "" {
			users[i]["password"] = c.Password
			changed = true
		}
	}
	if !changed {
		return g, nil
	}
	data, err := json.Marshal(users)
	if err != nil {
		return Generated{}, err
	}
	inbound["users"] = data
	return g.withJSON(object{"inbounds": []any{inbound}})
}

// All variable components below are validated literals: IP ports, exact
// DNS names, restricted URI paths, a mounted directory and digest-based stems.
func render(a Active) string {
	var b strings.Builder
	listen := fmt.Sprintf("listen 127.0.0.1:%d ssl", a.Mapping.WebPort)

	http2 := ""
	if atLeast(a.WebVersion, 25, 1) {
		http2 = "\n    http2 on;"
	} else {
		listen += " http2"
	}
	if a.Mapping.ProxyVersion > 0 {
		listen += " proxy_protocol"
	}
	fmt.Fprintf(&b, `# Managed by 1Panel Xray. Edit the binding in the panel.
server {
    %s default_server;%s
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_reject_handshake on;
    return 421;
}
`, listen, http2)
	for i, v := range a.Hosts {
		stem := path.Join(a.ConfDir, a.certBase(i))
		fmt.Fprintf(&b, `server {
    %s;%s
    server_name %s;
    ssl_certificate %s.crt;
    ssl_certificate_key %s.key;
    ssl_protocols TLSv1.2 TLSv1.3;
`, listen, http2, v.Domain, stem, stem)
		if a.Mapping.ProxyVersion > 0 {
			b.WriteString("    set_real_ip_from 127.0.0.1;\n    real_ip_header proxy_protocol;\n")
		}
		fmt.Fprintf(&b, "    if ($ssl_server_name != %s) { return 421; }\n    if ($host != %s) { return 421; }\n", v.Domain, v.Domain)
		for _, n := range v.Routes {
			renderNode(&b, n, a.Upstream)
		}
		b.WriteString("    location / {\n")
		// A graceful reload can still serve a request from the previous
		// generation. Only a management probe receives a version marker.
		if a.Probe {
			fmt.Fprintf(&b, `        if ($http_x_fallback_check = "%s") {
            add_header X-Fallback-Generation "%s" always;
        }
`, a.Revision[:24], a.Revision[24:48])
		}
		switch {
		case v.Origin == 0:
			fmt.Fprintf(&b, "        default_type text/html;\n        return 200 \"<!doctype html><title>%s</title><h1>%s</h1>\";\n", v.Domain, v.Domain)
		default:
			scheme := "http"
			if v.HTTPS {
				scheme = "https"
				b.WriteString(`        proxy_ssl_server_name on;
        proxy_ssl_name $host;
        proxy_ssl_verify on;
        proxy_ssl_verify_depth 5;
        proxy_ssl_trusted_certificate /etc/ssl/certs/ca-certificates.crt;
`)
			}
			fmt.Fprintf(&b, `        proxy_pass %s://127.0.0.1:%d;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Fallback-Check "";
        proxy_hide_header X-Fallback-Generation;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-Port 443;
        proxy_set_header Forwarded "";
        proxy_redirect off;
`, scheme, v.Origin)
		}
		b.WriteString("    }\n}\n")
	}
	return b.String()
}

func renderNode(b *strings.Builder, n node, upstream string) {
	switch n.Network {
	case "grpc", "xhttp":
		fmt.Fprintf(b, "    location ~ ^%s(/|$) {\n", regexp.QuoteMeta(strings.TrimSuffix(n.Path, "/")))
	default:
		fmt.Fprintf(b, "    location = %s {\n", n.Path)
	}
	b.WriteString("        access_log off;\n")
	if n.Network == "grpc" {
		fmt.Fprintf(b, `        grpc_pass grpc://127.0.0.1:%d;
        grpc_set_header Host $host;
        grpc_set_header X-Forwarded-For "";
        grpc_set_header X-Real-IP "";
        grpc_set_header Forwarded "";
        grpc_read_timeout 300s;
        grpc_send_timeout 300s;
    }
`, n.Port)
		return
	}
	connection := `""`
	version := "1.1"
	xff := `""`
	if n.Network == "xhttp" {
		version = upstream
		if n.ForwardIP {
			xff = "$remote_addr"
		}
	} else {
		connection = "upgrade"
		b.WriteString("        proxy_set_header Upgrade $http_upgrade;\n")
	}
	fmt.Fprintf(b, `        proxy_pass http://127.0.0.1:%d;
        proxy_http_version %s;
        proxy_set_header Connection %s;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP "";
        proxy_set_header X-Forwarded-For %s;
        proxy_set_header Forwarded "";
        proxy_set_header Accept-Encoding identity;
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
`, n.Port, version, connection, xff)
}
