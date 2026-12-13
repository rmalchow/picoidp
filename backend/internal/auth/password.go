package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Argon2id parameters of new hashes (design.md Decision 2).
const (
	argonTime    = 2
	argonMemory  = 19456 // KiB
	argonThreads = 1
	keyLen       = 32
	saltLen      = 16

	MinPasswordLen = 8
	MaxPasswordLen = 1024
)

// cost is an Argon2id cost: passes, memory in KiB, threads.
type cost struct {
	time, memory uint32
	threads      uint8
}

// hashCost is the cost of new hashes: production's, unless a test package lowered it
// (UseTestHashCost).
var hashCost = cost{argonTime, argonMemory, argonThreads}

// UseTestHashCost makes new hashes as cheap as Argon2id allows (one pass over 64 KiB), for the
// test suites only: a test package calls it from an init function in a _test.go file
// (scripts/check.sh refuses any other caller). Stored hashes carry their parameters, so verifying
// them is unaffected; a hash of other parameters still reports needsRehash.
func UseTestHashCost() { hashCost = cost{1, 64, 1} }

// ErrUnknownPepper: the stored hash names a pepper that is neither the current nor the previous.
var ErrUnknownPepper = errors.New("password hash names an unknown pepper")

// PasswordError is a new password refused by the rules: Reason in English (the API's message),
// Rule the rule broken, by which the pages say it in their language (i18n-sign-in design.md
// Decision 3).
type PasswordError struct {
	Reason string
	Rule   string
}

// The rules a new password can break.
const (
	RuleMin  = "min"
	RuleMax  = "max"
	RuleName = "name"
)

func (e *PasswordError) Error() string { return e.Reason }

// Hasher hashes and verifies passwords: Argon2id over HMAC-SHA256(pepper, password), stored in
// PHC format naming the pepper by its id.
type Hasher struct {
	peppers map[string][]byte // pepper id → pepper
	current string            // id of the current pepper
	sem     chan struct{}     // bounds concurrent Argon2id runs
	dummy   string            // verified against when there is no real hash, for equal timing
}

// NewHasher returns a hasher for the current pepper and, when not nil, the previous one.
func NewHasher(current, previous []byte) *Hasher {
	h := &Hasher{
		peppers: map[string][]byte{pepperID(current): current},
		current: pepperID(current),
		sem:     make(chan struct{}, runtime.NumCPU()),
	}
	if previous != nil {
		h.peppers[pepperID(previous)] = previous
	}
	d, err := h.Hash(context.Background(), rand.Text())
	if err != nil {
		panic(err) // only a canceled context fails, and this one is not
	}
	h.dummy = d
	return h
}

func pepperID(p []byte) string {
	m := hmac.New(sha256.New, p)
	m.Write([]byte("idp pepper id"))
	return hex.EncodeToString(m.Sum(nil))[:8]
}

type params struct {
	time, memory uint32
	threads      uint8
	pid          string
	salt, key    []byte
}

// argon runs one Argon2id computation, waiting for a slot of the semaphore or for ctx.
func (h *Hasher) argon(ctx context.Context, pepper []byte, pw string, p params) ([]byte, error) {
	select {
	case h.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-h.sem }()
	m := hmac.New(sha256.New, pepper)
	m.Write([]byte(pw))
	return argon2.IDKey(m.Sum(nil), p.salt, p.time, p.memory, p.threads, keyLen), nil
}

// Hash returns the PHC string of pw under the current pepper and parameters.
func (h *Hasher) Hash(ctx context.Context, pw string) (string, error) {
	p := params{time: hashCost.time, memory: hashCost.memory, threads: hashCost.threads, pid: h.current, salt: make([]byte, saltLen)}
	_, _ = rand.Read(p.salt)
	key, err := h.argon(ctx, h.peppers[h.current], pw, p)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d,pid=%s$%s$%s",
		p.memory, p.time, p.threads, p.pid, b64.EncodeToString(p.salt), b64.EncodeToString(key)), nil
}

// Verify checks pw against stored. An empty or unusable stored value, or one naming an unknown
// pepper, costs one Argon2id run like any other and fails; the unknown pepper is reported as
// ErrUnknownPepper for the caller to log. needsRehash is true when stored was made with other
// parameters or another pepper than the current ones.
func (h *Hasher) Verify(ctx context.Context, pw, stored string) (ok, needsRehash bool, err error) {
	p, perr := parsePHC(stored)
	pepper, known := h.peppers[p.pid]
	if perr != nil || !known {
		dp, _ := parsePHC(h.dummy)
		if _, err := h.argon(ctx, h.peppers[h.current], pw, dp); err != nil {
			return false, false, err
		}
		if perr == nil {
			return false, false, ErrUnknownPepper
		}
		return false, false, nil
	}
	key, err := h.argon(ctx, pepper, pw, p)
	if err != nil {
		return false, false, err
	}
	if subtle.ConstantTimeCompare(key, p.key) != 1 {
		return false, false, nil
	}
	return true, p.pid != h.current || p.time != hashCost.time || p.memory != hashCost.memory || p.threads != hashCost.threads, nil
}

func parsePHC(s string) (params, error) {
	bad := errors.New("not an argon2id PHC string")
	f := strings.Split(s, "$")
	if len(f) != 6 || f[0] != "" || f[1] != "argon2id" || f[2] != "v=19" {
		return params{}, bad
	}
	var p params
	for kv := range strings.SplitSeq(f[3], ",") {
		k, v, _ := strings.Cut(kv, "=")
		n, nerr := strconv.ParseUint(v, 10, 32)
		switch {
		case k == "pid":
			p.pid = v
		case nerr != nil:
			return params{}, bad
		case k == "m":
			p.memory = uint32(n)
		case k == "t":
			p.time = uint32(n)
		case k == "p" && n < 256:
			p.threads = uint8(n)
		default:
			return params{}, bad
		}
	}
	var err1, err2 error
	p.salt, err1 = base64.RawStdEncoding.DecodeString(f[4])
	p.key, err2 = base64.RawStdEncoding.DecodeString(f[5])
	// Bounds keep a corrupted row from costing gigabytes.
	if err1 != nil || err2 != nil || len(p.key) != keyLen || p.time == 0 || p.time > 16 || p.memory < 8 || p.memory > 1<<20 || p.threads == 0 {
		return params{}, bad
	}
	return p, nil
}

// CheckNew applies the rules for a new password of the user named username with the address
// email: 8 to 1024 characters, and not the username, the email or the email's local part,
// compared after NFC and case folding. Existing passwords are never checked against them.
func CheckNew(pw, username, email string) error {
	switch n := utf8.RuneCountInString(pw); {
	case n < MinPasswordLen:
		return &PasswordError{fmt.Sprintf("The password must be at least %d characters long.", MinPasswordLen), RuleMin}
	case n > MaxPasswordLen:
		return &PasswordError{fmt.Sprintf("The password must be at most %d characters long.", MaxPasswordLen), RuleMax}
	}
	local, _, _ := strings.Cut(email, "@")
	k := db.Key(pw)
	for _, v := range []string{username, email, local} {
		if v != "" && k == db.Key(v) {
			return &PasswordError{"The password must not be your name or email.", RuleName}
		}
	}
	return nil
}
