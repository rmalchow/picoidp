package kek

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func ring(b byte) *Keyring { return New(bytes.Repeat([]byte{b}, 32)) }

func TestEncrypt(t *testing.T) {
	k := ring(1)
	v := k.Encrypt(TOTPSeed, []byte("seed"), []byte("totp:alice"))
	if !strings.HasPrefix(v, k.kid+".") || strings.Contains(v, "seed") {
		t.Fatalf("format: %s", v)
	}
	if b, err := k.Decrypt(TOTPSeed, v, []byte("totp:alice")); err != nil || string(b) != "seed" {
		t.Fatalf("round trip: %q %v", b, err)
	}
	if _, err := k.Decrypt(TOTPSeed, v, []byte("totp:bob")); !errors.Is(err, ErrInvalid) {
		t.Errorf("other aad: %v", err)
	}
	if _, err := k.Decrypt(RecoveryCode, v, []byte("totp:alice")); !errors.Is(err, ErrInvalid) {
		t.Errorf("other purpose: %v", err)
	}
	alt := []byte(v)
	alt[len(alt)-2] ^= 1
	if _, err := k.Decrypt(TOTPSeed, string(alt), []byte("totp:alice")); err == nil {
		t.Error("altered value decrypted")
	}
	other := ring(2)
	_, err := other.Decrypt(TOTPSeed, v, []byte("totp:alice"))
	if err == nil || !strings.Contains(err.Error(), k.kid) {
		t.Errorf("other key: %v", err)
	}
}

func TestSeal(t *testing.T) {
	k := ring(1)
	type state struct{ User string }
	tok, err := k.Seal("mfa-pending", state{"alice"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var got state
	if err := k.Open("mfa-pending", tok, &got); err != nil || got.User != "alice" {
		t.Fatalf("open: %+v %v", got, err)
	}
	if err := k.Open("passkey-register", tok, &got); !errors.Is(err, ErrInvalid) {
		t.Errorf("other purpose: %v", err)
	}
	k.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if err := k.Open("mfa-pending", tok, &got); !errors.Is(err, ErrInvalid) {
		t.Errorf("expired: %v", err)
	}
}

func TestHMAC(t *testing.T) {
	a, b := ring(1), ring(2)
	if bytes.Equal(a.HMAC(RecoveryCode, []byte("x")), b.HMAC(RecoveryCode, []byte("x"))) ||
		!bytes.Equal(a.HMAC(RecoveryCode, []byte("x")), a.HMAC(RecoveryCode, []byte("x"))) {
		t.Error("hmac not keyed")
	}
}

// TestHash: the hex SHA-256 every stored token, code and client secret hash already has.
func TestHash(t *testing.T) {
	for in, want := range map[string]string{
		"":    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	} {
		if got := Hash(in); got != want {
			t.Errorf("Hash(%q) = %s", in, got)
		}
	}
}
