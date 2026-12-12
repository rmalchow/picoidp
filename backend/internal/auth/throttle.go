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
	if dayKey(key) {
		return mfaCap, mfaForget
	}
	return accountCap, accountCap + forgetAfter
}

// dayKey reports a key forgotten only a day after its last attempt: a user's second-factor count
// ("mfa:…") and an address's user-code count ("device:…", device-code design.md Decision 3).
func dayKey(key string) bool {
	return strings.HasPrefix(key, "mfa:") || strings.HasPrefix(key, "device:")
}

// Throttle counts sign-in attempts in memory, per account name as typed and per client address.
type Throttle struct {
	mu        sync.Mutex
	accounts  map[string]*counter
	addresses map[string]*counter
	windows   map[string]*window
	swept     time.Time
}

// window counts the attempts of a key that Rate limits in one fixed window.
type window struct {
	n        int
	until    time.Time // the window's end
	reported bool      // a refusal in this window has been reported
}

type counter struct {
	n    int
	last time.Time
	// reported: a refusal of this key since its last admitted attempt has been reported as the
	// first of an episode (sign-in-statistics design.md Decision 4).
	reported bool
}

func NewThrottle() *Throttle {
	return &Throttle{accounts: map[string]*counter{}, addresses: map[string]*counter{}, windows: map[string]*window{}}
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
//
// On a refusal, first is true when a key among those refusing had not been refused since its
// last admitted attempt (each refusing key is then marked so), and byAccount when the account key
// is among those refusing.
func (t *Throttle) Attempt(account, addr string, now time.Time) (retryAfter time.Duration, first, byAccount bool) {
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
	for i, k := range keys {
		c := k.m[k.key]
		if k.key == "" || c == nil {
			continue
		}
		if wait := c.last.Add(delay(c.n, k.limit)).Sub(now); wait > 0 {
			retryAfter = max(retryAfter, wait)
			first = first || !c.reported
			c.reported = true
			byAccount = byAccount || i == 0
		}
	}
	if retryAfter > 0 {
		return retryAfter, first, byAccount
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
		c.reported = false
	}
	return 0, false, false
}

// Rate admits at most limit attempts of key per fixed window of length per, counting each
// admitted one at once; a refused one waits for the window's end. first is true for the first
// refusal of a window. Unlike Attempt, a success takes nothing back.
func (t *Throttle) Rate(key string, limit int, per time.Duration, now time.Time) (retryAfter time.Duration, first bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.swept) >= time.Minute {
		t.sweep(now)
	}
	w := t.windows[key]
	if w == nil || !now.Before(w.until) {
		w = &window{until: now.Add(per)}
		t.windows[key] = w
	}
	if w.n >= limit {
		first = !w.reported
		w.reported = true
		return w.until.Sub(now), first
	}
	w.n++
	return 0, false
}

// Exhausted reports whether key has used up its limit in its current window of Rate, counting
// nothing.
func (t *Throttle) Exhausted(key string, limit int, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.windows[key]
	return w != nil && now.Before(w.until) && w.n >= limit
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

// Undo takes back the admitted attempt of an account key without clearing its count: the right
// user code of a device authorization, which anyone can hold for a code of their own, so it must not
// reset the guesses before it (device-code design.md Decision 3).
func (t *Throttle) Undo(account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c := t.accounts[account]; c != nil && c.n > 0 {
		c.n--
	}
}

// sweep forgets counters whose delay ran out more than 15 minutes ago, and second-factor
// counts a day after their last attempt.
func (t *Throttle) sweep(now time.Time) {
	t.swept = now
	for k, c := range t.accounts {
		limit, forget := limitsFor(k)
		if dayKey(k) {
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
	for k, w := range t.windows {
		if !now.Before(w.until) {
			delete(t.windows, k)
		}
	}
}

// RateKey is one fixed-window limit of RateAll: at most Limit per window of length Per.
type RateKey struct {
	Key   string
	Limit int
	Per   time.Duration
}

// RateAll admits an event only when every key is under its limit, and then counts it on every
// key; a refusal counts on none. It reports whether the event was admitted.
func (t *Throttle) RateAll(keys []RateKey, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.swept) >= time.Minute {
		t.sweep(now)
	}
	ws := make([]*window, len(keys))
	for i, k := range keys {
		w := t.windows[k.Key]
		if w == nil || !now.Before(w.until) {
			w = &window{until: now.Add(k.Per)}
		}
		if w.n >= k.Limit {
			return false
		}
		ws[i] = w
	}
	for i, k := range keys {
		ws[i].n++
		t.windows[k.Key] = ws[i]
	}
	return true
}
