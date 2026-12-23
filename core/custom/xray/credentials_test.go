package xray

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeygenIsStateless(t *testing.T) {
	s := Service{Dir: filepath.Join(t.TempDir(), "missing", "nested")}
	for _, kind := range []string{"x25519", "wireguard", "amneziawg", "vless-encryption"} {
		t.Run(kind, func(t *testing.T) {
			data, err := s.Handle(context.Background(), "keygen", Request{Kind: kind})
			if err != nil {
				t.Fatal(err)
			}
			keys := data.(generatedKeys)
			enc, private, public := base64.RawURLEncoding, keys.PrivateKey, keys.PublicKey
			switch kind {
			case "wireguard", "amneziawg":
				enc = base64.StdEncoding
			case "vless-encryption":
				if !strings.HasPrefix(keys.Decryption, vlessDecryption) || !strings.HasPrefix(keys.Encryption, vlessEncryption) || private != "" || public != "" {
					t.Fatal("wrong VLESS keygen fields")
				}
				private = strings.TrimPrefix(keys.Decryption, vlessDecryption)
				public = strings.TrimPrefix(keys.Encryption, vlessEncryption)
			}
			raw, err := enc.DecodeString(private)
			if err != nil {
				t.Fatal(err)
			}
			key, err := ecdh.X25519().NewPrivateKey(raw)
			if err != nil || enc.EncodeToString(key.PublicKey().Bytes()) != public {
				t.Fatal("keys do not match")
			}
		})
	}
	if _, err := s.Handle(context.Background(), "keygen", Request{Kind: "unknown"}); err == nil {
		t.Fatal("unknown key kind accepted")
	}
	if _, err := s.Handle(context.Background(), "generate", Request{Kind: "x25519"}); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateWithExistingCredentials(t *testing.T) {
	reality, err := keygen("x25519")
	if err != nil {
		t.Fatal(err)
	}
	vless, err := keygen("vless-encryption")
	if err != nil {
		t.Fatal(err)
	}
	r := entryForm()
	r.PrivateKey, r.ShortID = reality.PrivateKey, "a012"
	r.Decryption, r.ClientEncryption = vless.Decryption, vless.Encryption
	wire, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	r = GenerateRequest{}
	if err = json.Unmarshal(wire, &r); err != nil {
		t.Fatal(err)
	}
	g, err := Generate(r, 28443)
	if err != nil {
		t.Fatal(err)
	}
	if g.PublicKey != reality.PublicKey || g.ShortID != r.ShortID || g.Encryption != vless.Encryption ||
		!strings.Contains(g.Content, reality.PrivateKey) || !strings.Contains(g.Content, vless.Decryption) {
		t.Fatal("generated configuration did not retain the supplied credentials")
	}
	r.ClientEncryption = ""
	g, err = Generate(r, 28443)
	if err != nil || g.Encryption != vless.Encryption {
		t.Fatal("could not derive client encryption from decryption")
	}
	for _, mutate := range []func(*GenerateRequest){
		func(r *GenerateRequest) { r.ShortID = "f" },
		func(r *GenerateRequest) { r.ShortID = "ffffffffffffffff00" },
		func(r *GenerateRequest) { r.ShortID = "g0" },
		func(r *GenerateRequest) { r.PrivateKey += "\n" },
		func(r *GenerateRequest) { r.ClientEncryption = vless.Encryption + "x" },
		func(r *GenerateRequest) { r.ClientEncryption, r.Decryption = vless.Encryption, "" },
	} {
		bad := r
		mutate(&bad)
		if _, err := Generate(bad, 28443); err == nil {
			t.Fatal("accepted invalid credentials")
		}
	}
	if err := json.Unmarshal([]byte("{\"encryption\":true}"), &r); err != nil || !r.Encryption {
		t.Fatal("legacy boolean input was not preserved")
	}
	for _, bad := range []string{"{\"encryption\":17}", "{\"unexpected\":true}"} {
		if err := json.Unmarshal([]byte(bad), &r); err == nil {
			t.Fatal("accepted invalid JSON input")
		}
	}
}

func TestGenerateWithExistingWireGuardCredentials(t *testing.T) {
	for _, kind := range []string{"wireguard", "amneziawg"} {
		t.Run(kind, func(t *testing.T) {
			server, err := keygen(kind)
			if err != nil {
				t.Fatal(err)
			}
			r := sampleRequest(t, Protocol{ID: kind}, Transport{}, "none")
			r.PrivateKey = server.PrivateKey
			g, err := Generate(r, 28443)
			if err != nil || !strings.Contains(g.Content, server.PrivateKey) || g.PublicKey != server.PublicKey {
				t.Fatal("generated configuration did not retain the supplied key pair", err)
			}
			r.PrivateKey = strings.TrimSuffix(r.PrivateKey, "=")
			if _, err := Generate(r, 28443); err == nil {
				t.Fatal("accepted an unpadded WireGuard key")
			}
		})
	}
}

func TestGenerateWithExistingServiceCredentials(t *testing.T) {
	t.Run("TUIC", func(t *testing.T) {
		r := sampleRequest(t, Protocol{ID: "tuic"}, Transport{}, "tls")
		r.Clients[0].Password = "retain-tuic-password"
		g, err := Generate(r, 28443)
		if err != nil || !strings.Contains(g.Content, r.Clients[0].Password) {
			t.Fatal("did not retain TUIC password", err)
		}
		r.Clients[0].Password = "invalid\npassword"
		if _, err := Generate(r, 28443); err == nil {
			t.Fatal("accepted invalid TUIC password")
		}
	})
	t.Run("MTProto", func(t *testing.T) {
		r := sampleRequest(t, Protocol{ID: "mtproto"}, Transport{}, "none")
		r.ServiceSecret = strings.Repeat("ad", 16)
		g, err := Generate(r, 28443)
		if err != nil || !strings.Contains(g.Content, "ee"+r.ServiceSecret) {
			t.Fatal("did not retain MTProto server key", err)
		}
	})
	t.Run("Shadowsocks 2022", func(t *testing.T) {
		r := sampleRequest(t, Protocol{ID: "shadowsocks"}, Transport{Network: "raw"}, "none")
		r.Clients = append(r.Clients, Identity{Name: "two"})
		r.ServiceSecret = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 16)))
		g, err := Generate(r, 28443)
		if err != nil || !strings.Contains(g.Content, r.ServiceSecret) {
			t.Fatal("did not retain Shadowsocks server key", err)
		}
		r.ServiceSecret = strings.TrimSuffix(r.ServiceSecret, "=")
		if _, err := Generate(r, 28443); err == nil {
			t.Fatal("accepted invalid Shadowsocks server key")
		}
	})
}
