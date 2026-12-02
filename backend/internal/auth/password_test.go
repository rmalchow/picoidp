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
	if err := CheckNew("horse"); err == nil || !strings.Contains(err.Error(), "6") {
		t.Errorf("5 characters: %v", err)
	}
	if err := CheckNew("horses"); err != nil {
		t.Errorf("6 characters: %v", err)
	}
}
