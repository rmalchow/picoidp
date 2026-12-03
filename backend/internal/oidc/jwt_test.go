package oidc

import (
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"testing"
	"time"
)

func TestJWT(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]*rsa.PublicKey{"k1": &key.PublicKey}
	now := time.Unix(1_800_000_000, 0)
	const iss = "https://idp.example.org"
	tok, err := sign(key, "k1", typAccess, claims{Iss: iss, Sub: "alice", Exp: now.Unix() + 300}, map[string]any{"email": "a@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := verify(tok, typAccess, keys, iss, now, false)
	if err != nil || c.Sub != "alice" {
		t.Fatalf("round trip: %+v %v", c, err)
	}
	parts := strings.Split(tok, ".")
	altered := parts[0] + "." + b64.EncodeToString([]byte(`{"iss":"`+iss+`","sub":"mallory","exp":9999999999}`)) + "." + parts[2]
	none := b64.EncodeToString([]byte(`{"alg":"none","kid":"k1","typ":"at+jwt"}`)) + "." + parts[1] + "."
	for name, bad := range map[string]func() error{
		"altered payload": func() error { _, err := verify(altered, typAccess, keys, iss, now, false); return err },
		"alg none":        func() error { _, err := verify(none, typAccess, keys, iss, now, false); return err },
		"wrong typ":       func() error { _, err := verify(tok, typID, keys, iss, now, false); return err },
		"expired":         func() error { _, err := verify(tok, typAccess, keys, iss, now.Add(5*time.Minute), false); return err },
		"wrong issuer":    func() error { _, err := verify(tok, typAccess, keys, "https://other", now, false); return err },
	} {
		if bad() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := verify(tok, typAccess, keys, iss, now.Add(time.Hour), true); err != nil {
		t.Errorf("expired accepted on request: %v", err)
	}
}
