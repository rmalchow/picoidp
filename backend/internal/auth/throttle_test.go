package auth

import (
	"net/netip"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for i := range 5 {
		if w := th.Attempt("login:alice", "198.51.100.9", now); w != 0 {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if w := th.Attempt("login:alice", "198.51.100.10", now.Add(500*time.Millisecond)); w <= 0 || w > time.Second {
		t.Errorf("sixth within 1 s: wait %v", w)
	}
	after := now.Add(time.Second)
	if w := th.Attempt("login:alice", "198.51.100.10", after); w != 0 {
		t.Errorf("after the delay: wait %v", w)
	}
	if w := th.Attempt("login:alice", "198.51.100.11", after); w == 0 {
		t.Error("a second attempt at the same instant was admitted")
	}
	th.Succeeded("login:alice", "198.51.100.10")
	if _, ok := th.accounts["login:alice"]; ok {
		t.Error("success left the account counter")
	}
	if c := th.addresses["198.51.100.9"]; c == nil || c.n != 5 {
		t.Errorf("address counter changed: %+v", c)
	}
}

func TestAddrKey(t *testing.T) {
	for in, want := range map[string]string{
		"::ffff:198.51.100.9":  "198.51.100.9",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"198.51.100.9":         "198.51.100.9",
	} {
		if got := AddrKey(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestThrottleSecondFactor(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for range 30 {
		th.Attempt("mfa:alice", "", now)
		now = now.Add(time.Hour)
	}
	// 30 failures: the delay is capped at 15 minutes, not one.
	if w := th.Attempt("mfa:alice", "", now.Add(-time.Hour+10*time.Minute)); w <= 0 || w > 15*time.Minute {
		t.Errorf("cap: wait %v", w)
	}
	last := now.Add(-time.Hour)
	th.Attempt("other", "", last.Add(31*time.Minute)) // sweeps
	if _, ok := th.accounts["mfa:alice"]; !ok {
		t.Error("mfa count forgotten after cap + 16 minutes")
	}
	th.Attempt("other2", "", last.Add(25*time.Hour))
	if _, ok := th.accounts["mfa:alice"]; ok {
		t.Error("mfa count kept after 24 h")
	}
}
