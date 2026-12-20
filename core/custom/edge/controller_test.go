package edge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestConfirmationIsolation(t *testing.T) {
	inv := Inventory{Domain: "admin.test", Reserved: map[int]string{8080: "panel"}}
	h := History{Revision: "r", Desired: true}
	req := Request{Action: "apply", Revision: "r", Config: &Profile{Public: Public{Domain: "www.test", Bind: "public", FrontPort: 443, WebPort: 30443, XHTTPPort: 34081}, VisionID: "hidden-user"}}
	cert := func(string) (*Pair, error) { return &Pair{"bundle", "private-content"}, nil }
	p, err := Prepare(req, h, inv, cert)
	if err != nil || !p.Public || !p.Credentials {
		t.Fatal(p, err)
	}
	var table Confirmations
	now := time.Now()
	if err = table.Check("tab", req, &p, now); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "private-content") || strings.Contains(string(raw), "hidden-user") {
		t.Fatal("plan disclosed private material")
	}
	req.Ticket = p.Ticket
	req.Domain = p.Domain
	req.Saved = true
	if table.Check("another", req, &p, now) == nil {
		t.Fatal("cross-session confirmation")
	}
	if table.Check("tab", req, &p, now) != nil || table.Check("tab", req, &p, now) == nil {
		t.Fatal("incorrect one-time confirmation")
	}
	for _, variant := range []string{"expired", "newCert", "changed", "noDomain", "missingSave"} {
		req.Ticket = ""
		req.Domain = p.Domain
		req.Saved = true
		if e := table.Check("tab", req, &p, now); e != nil {
			t.Fatal(e)
		}
		req.Ticket = p.Ticket
		when := now
		switch variant {
		case "expired":
			when = when.Add(time.Minute)
		case "newCert":
			p.Input.TLS.Chain = "changed bundle"
		case "changed":
			p.Input.Config.Path = "/changed"
		case "noDomain":
			req.Domain = ""
		case "missingSave":
			req.Saved = false
		}
		if table.Check("tab", req, &p, when) == nil {
			t.Fatal(variant)
		}
	}
}
func TestBindingsAndRecovery(t *testing.T) {
	inv := Inventory{Domain: "admin.test", Reserved: map[int]string{443: "existing site"}, Websites: []Website{{ID: "1", Domain: "site.test", Port: 80}}}
	p := Public{Domain: "site.test", OriginSite: "1", FrontPort: 443, WebPort: 30443, XHTTPPort: 34081}
	if _, err := inv.Bind(p); err == nil {
		t.Fatal("overlap")
	}
	p.FrontPort = 8443
	if port, err := inv.Bind(p); port != 80 || err != nil {
		t.Fatal(port, err)
	}
	p.Domain = "another.test"
	if _, err := inv.Bind(p); err == nil {
		t.Fatal("wrong origin")
	}
	h := History{Revision: "abc", ActiveUnavailable: true}
	for _, op := range []string{"stop", "start", "rollback", "execute"} {
		_, err := Prepare(Request{Revision: "abc", Action: op}, h, inv, nil)
		if (op == "stop") != (err == nil) {
			t.Fatal(op, err)
		}
	}
}
