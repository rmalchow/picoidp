package auth

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

var (
	pepperA = bytes.Repeat([]byte("a"), 32)
	pepperB = bytes.Repeat([]byte("b"), 32)
)

func TestHasher(t *testing.T) {
	// The production cost, which the rest of the package's tests lower (hashcost_test.go).
	defer func(c cost) { hashCost = c }(hashCost)
	hashCost = cost{argonTime, argonMemory, argonThreads}
	ctx := context.Background()
	old := NewHasher(pepperA, nil)
	h, err := old.Hash(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1,pid=") || strings.Contains(h, "correct") {
		t.Errorf("stored form %q", h)
	}
	if ok, rehash, err := old.Verify(ctx, "correct horse battery", h); !ok || rehash || err != nil {
		t.Errorf("round trip: %v %v %v", ok, rehash, err)
	}
	if ok, _, _ := old.Verify(ctx, "wrong horse battery", h); ok {
		t.Error("wrong password accepted")
	}
	rotated := NewHasher(pepperB, pepperA)
	if ok, rehash, err := rotated.Verify(ctx, "correct horse battery", h); !ok || !rehash || err != nil {
		t.Errorf("after rotation: %v %v %v", ok, rehash, err)
	}
	other := NewHasher(pepperB, nil)
	if ok, _, err := other.Verify(ctx, "correct horse battery", h); ok || !errors.Is(err, ErrUnknownPepper) {
		t.Errorf("unknown pepper: %v %v", ok, err)
	}
	if ok, _, err := old.Verify(ctx, "anything", ""); ok || err != nil {
		t.Errorf("no hash: %v %v", ok, err)
	}
}

func TestCheckNew(t *testing.T) {
	const name, email = "alice", "Alice.Smith@example.org"
	for _, c := range []struct{ pw, want string }{
		{"horse12", "8"},                 // 7 characters
		{"horse123", ""},                 // 8 characters
		{"ALICE", "8"},                   // short first
		{"ALICEALICE", ""},               // not the name
		{"alice.smith", "name or email"}, // the local part, case-insensitive
		{"alice.smith@EXAMPLE.org", "name or email"},
	} {
		err := CheckNew(c.pw, name, email)
		if (err == nil) != (c.want == "") || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%q: %v, want %q", c.pw, err, c.want)
		}
	}
	if err := CheckNew("alicealice", "alicealice", email); err == nil {
		t.Errorf("the username: accepted")
	}
	// NFC: a decomposed é equals the composed one.
	if err := CheckNew("re\u0301mi-dupont", "rémi-dupont", "r@example.org"); err == nil {
		t.Errorf("the username, decomposed: accepted")
	}
}
