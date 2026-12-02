package auth

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Caps of the delay between attempts once five have failed (design.md Decision 7).
const (
	freeAttempts = 5
	accountCap   = time.Minute
	addressCap   = 15 * time.Minute
	forgetAfter  = 15 * time.Minute
	// A user's second-factor count (keys "mfa:…", design.md Decision 10): capped like an
	// address, and forgotten only on a success or a day after its last attempt.
	mfaCap    = 15 * time.Minute
	mfaForget = 24 * time.Hour
)

// limitsFor is an account key's delay cap and how long after its last attempt it is forgotten.
func limitsFor(key string) (limit, forget time.Duration) {
	if strings.HasPrefix(key, "mfa:") {
		return mfaCap, mfaForget
	}
	return accountCap, accountCap + forgetAfter
}

// Throttle counts sign-in attempts in memory, per account name as typed and per client address.
type Throttle struct {
	mu        sync.Mutex
	accounts  map[string]*counter
	addresses map[string]*counter
	swept     time.Time
}

type counter struct {
	n    int
	last time.Time
}

func NewThrottle() *Throttle {
	return &Throttle{accounts: map[string]*counter{}, addresses: map[string]*counter{}}
}

func delay(n int, limit time.Duration) time.Duration {
	if n < freeAttempts {
		return 0
	}
	if n-freeAttempts >= 20 {
		return limit
	}
	return min(time.Duration(1<<(n-freeAttempts))*time.Second, limit)
}

// AddrKey is the address counter's key: IPv4 (also when mapped into IPv6) alone, IPv6 by its /64.
func AddrKey(a netip.Addr) string {
	a = a.Unmap().WithZone("")
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}

// Attempt admits an attempt or returns how long to wait. An admitted attempt is counted at
// once, as if it failed, on both counters. An empty key is not counted.
func (t *Throttle) Attempt(account, addr string, now time.Time) (retryAfter time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.swept) >= time.Minute {
		t.sweep(now)
	}
	limit, _ := limitsFor(account)
	keys := []struct {
		m     map[string]*counter
		key   string
		limit time.Duration
	}{{t.accounts, account, limit}, {t.addresses, addr, addressCap}}
	for _, k := range keys {
		if c := k.m[k.key]; k.key != "" && c != nil {
			retryAfter = max(retryAfter, c.last.Add(delay(c.n, k.limit)).Sub(now))
		}
	}
	if retryAfter > 0 {
		return retryAfter
	}
	for _, k := range keys {
		if k.key == "" {
			continue
		}
		c := k.m[k.key]
		if c == nil {
			c = &counter{}
			k.m[k.key] = c
		}
		c.n++
		c.last = now
	}
	return 0
}

// Succeeded takes an admitted attempt back: the account counter is deleted, the address
// counter's increment undone.
func (t *Throttle) Succeeded(account, addr string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.accounts, account)
	if c := t.addresses[addr]; c != nil && c.n > 0 {
		c.n--
	}
}

// sweep forgets counters whose delay ran out more than 15 minutes ago, and second-factor
// counts a day after their last attempt.
func (t *Throttle) sweep(now time.Time) {
	t.swept = now
	for k, c := range t.accounts {
		limit, forget := limitsFor(k)
		if strings.HasPrefix(k, "mfa:") {
			if now.After(c.last.Add(forget)) {
				delete(t.accounts, k)
			}
		} else if now.After(c.last.Add(delay(c.n, limit) + forgetAfter)) {
			delete(t.accounts, k)
		}
	}
	for k, c := range t.addresses {
		if now.After(c.last.Add(delay(c.n, addressCap) + forgetAfter)) {
			delete(t.addresses, k)
		}
	}
}
