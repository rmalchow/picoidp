package auth

import (
	"errors"
	"net/netip"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for i := range 5 {
		if w, _, _ := th.Attempt("login:alice", "198.51.100.9", now); w != 0 {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if w, _, _ := th.Attempt("login:alice", "198.51.100.10", now.Add(500*time.Millisecond)); w <= 0 || w > time.Second {
		t.Errorf("sixth within 1 s: wait %v", w)
	}
	after := now.Add(time.Second)
	if w, _, _ := th.Attempt("login:alice", "198.51.100.10", after); w != 0 {
		t.Errorf("after the delay: wait %v", w)
	}
	if w, _, _ := th.Attempt("login:alice", "198.51.100.11", after); w == 0 {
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
	if w, _, _ := th.Attempt("mfa:alice", "", now.Add(-time.Hour+10*time.Minute)); w <= 0 || w > 15*time.Minute {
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

// TestThrottleEpisode: the first refusal after an admitted attempt is reported, the rest are not
// (sign-in-statistics design.md Decision 4, first table).
func TestThrottleEpisode(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 5, 3, 12, 0, 0, time.UTC)
	ms := func(n int) time.Time { return now.Add(time.Duration(n) * time.Millisecond) }
	addr := func(i int) string { return "198.51.100." + string(rune('0'+i)) }
	for i := range 5 {
		th.Attempt("login:alice", addr(i), now)
	}
	if w, first, acct := th.Attempt("login:alice", "203.0.113.7", ms(300)); w <= 0 || !first || !acct {
		t.Errorf("sixth: wait %v first %v account %v", w, first, acct)
	}
	for i := range 40 {
		if w, first, _ := th.Attempt("login:alice", "203.0.113.7", ms(500+i)); w <= 0 || first {
			t.Fatalf("refusal %d: wait %v first %v", i, w, first)
		}
	}
	if w, _, _ := th.Attempt("login:alice", "203.0.113.7", ms(1100)); w != 0 {
		t.Fatalf("after the delay: wait %v", w)
	}
	if w, first, _ := th.Attempt("login:alice", "203.0.113.7", ms(1200)); w <= 0 || !first {
		t.Errorf("next episode: wait %v first %v", w, first)
	}
}

// TestThrottleTwoKeys: which of two refusing keys makes a refusal the first, and by which key
// (design Decision 4, second table).
func TestThrottleTwoKeys(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 5, 3, 12, 0, 0, time.UTC)
	ms := func(n int) time.Time { return now.Add(time.Duration(n) * time.Millisecond) }
	for i := range 5 {
		th.Attempt("login:alice", "198.51.100."+string(rune('0'+i)), now)
	}
	check := func(name, acct, addr string, at time.Time, wantFirst, wantAccount bool) {
		t.Helper()
		w, first, byAccount := th.Attempt(acct, addr, at)
		if w <= 0 || first != wantFirst || (first && byAccount != wantAccount) {
			t.Errorf("%s: wait %v first %v account %v", name, w, first, byAccount)
		}
	}
	check("account only", "login:alice", "192.0.2.1", ms(100), true, true)
	check("same delay", "login:alice", "192.0.2.2", ms(200), false, false)
	// A script from one address cycles through names.
	for i := range 5 {
		th.Attempt("login:u"+string(rune('0'+i)), "203.0.113.7", now)
	}
	check("address only", "login:u5", "203.0.113.7", ms(100), true, false)
	check("then bob", "login:bob", "203.0.113.7", ms(150), false, false)
	// Both waiting, only the address reported.
	for i := range 5 {
		th.Attempt("login:carol", "198.51.100."+string(rune('5'+i)), now)
	}
	check("both, account new", "login:carol", "203.0.113.7", ms(200), true, true)
}

func TestRate(t *testing.T) {
	th := NewThrottle()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	for i := range 30 {
		if w, _ := th.Rate("name:198.51.100.9", 30, time.Minute, now.Add(time.Duration(i)*time.Second)); w != 0 {
			t.Fatalf("post %d refused", i+1)
		}
	}
	w, first := th.Rate("name:198.51.100.9", 30, time.Minute, now.Add(40*time.Second))
	if w != 20*time.Second || !first {
		t.Errorf("31st: wait %v, first %v", w, first)
	}
	if _, first := th.Rate("name:198.51.100.9", 30, time.Minute, now.Add(41*time.Second)); first {
		t.Error("second refusal reported as first")
	}
	if w, _ := th.Rate("name:198.51.100.10", 30, time.Minute, now.Add(41*time.Second)); w != 0 {
		t.Error("another address refused")
	}
	if w, _ := th.Rate("name:198.51.100.9", 30, time.Minute, now.Add(time.Minute)); w != 0 {
		t.Errorf("next window: wait %v", w)
	}
	// Attempt's counters are untouched.
	if len(th.accounts) != 0 || len(th.addresses) != 0 {
		t.Errorf("Rate counted on Attempt's keys")
	}
}

// TestDeviceCodeThrottle: user-code entries count per address apart from sign-in, are kept an hour
// later and forgotten a day after the last; a right code takes back only its own entry, so an own
// right code after five wrong ones does not reset the count (device-code design.md Decision 3).
func TestDeviceCodeThrottle(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	s := &Service{throttle: NewThrottle(), now: func() time.Time { return now }}
	addr := netip.MustParseAddr("198.51.100.9")
	for i := range 5 {
		if err := s.DeviceCodeAttempt(addr); err != nil {
			t.Fatalf("entry %d refused: %v", i+1, err)
		}
	}
	s.DeviceCodeRight(addr) // the fifth was right: four wrong ones stay
	if err := s.DeviceCodeAttempt(addr); err != nil {
		t.Fatalf("fifth counted entry refused: %v", err)
	}
	var th *ThrottledError
	if err := s.DeviceCodeAttempt(addr); !errors.As(err, &th) || th.RetryAfter <= 0 {
		t.Errorf("sixth counted entry at once: %v", err)
	}
	// Apart from sign-in: the same address signs in unslowed.
	if w, _, _ := s.throttle.Attempt("login:alice", AddrKey(addr), now); w != 0 {
		t.Errorf("sign-in slowed by device codes: %v", w)
	}
	now = now.Add(time.Hour)
	s.throttle.Attempt("other", "", now) // sweeps
	if c := s.throttle.accounts["device:198.51.100.9"]; c == nil || c.n != 5 {
		t.Errorf("count an hour later: %+v", c)
	}
	now = now.Add(24 * time.Hour)
	s.throttle.Attempt("other2", "", now)
	if _, ok := s.throttle.accounts["device:198.51.100.9"]; ok {
		t.Error("count kept a day after the last entry")
	}
	// Creating authorizations: 30 a minute per address.
	for i := range DeviceAuthorizationRate {
		if w, _ := s.DeviceAuthorizationAdmitted(addr); w != 0 {
			t.Fatalf("authorization %d refused", i+1)
		}
	}
	if w, first := s.DeviceAuthorizationAdmitted(addr); w <= 0 || !first {
		t.Errorf("31st: %v %v", w, first)
	}
	if _, first := s.DeviceAuthorizationAdmitted(addr); first {
		t.Error("second refusal reported as first")
	}
}
