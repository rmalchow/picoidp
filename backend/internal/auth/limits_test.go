package auth

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Input maxima of the sign-in paths (request-limits design Decisions 3, 4 and 8).

// statements counts the statements on each table from now on.
func statements(t *testing.T, gdb *gorm.DB) func(table string) int64 {
	t.Helper()
	var mu = map[string]*atomic.Int64{}
	for _, tbl := range []string{"users", "totp_secrets", "recovery_codes", "email_verifications", "passkeys"} {
		mu[tbl] = &atomic.Int64{}
	}
	name := "test:statements_" + uuid.NewString()
	count := func(db *gorm.DB) {
		if n := mu[db.Statement.Table]; n != nil {
			n.Add(1)
		}
	}
	cb := gdb.Callback()
	for _, err := range []error{
		cb.Query().After("gorm:query").Register(name, count),
		cb.Update().After("gorm:update").Register(name, count),
		cb.Delete().After("gorm:delete").Register(name, count),
		cb.Row().After("gorm:row").Register(name, count),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_ = cb.Query().Remove(name)
		_ = cb.Update().Remove(name)
		_ = cb.Delete().Remove(name)
		_ = cb.Row().Remove(name)
	})
	return func(table string) int64 { return mu[table].Load() }
}

// accountKeys are the account counters the throttle holds.
func (f *fixture) accountKeys() map[string]int {
	f.s.throttle.mu.Lock()
	defer f.s.throttle.mu.Unlock()
	out := map[string]int{}
	for k, c := range f.s.throttle.accounts {
		out[k] = c.n
	}
	return out
}

func (f *fixture) addressCount(key string) int {
	f.s.throttle.mu.Lock()
	defer f.s.throttle.mu.Unlock()
	if c := f.s.throttle.addresses[key]; c != nil {
		return c.n
	}
	return 0
}

func TestLoginLimits(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		n := statements(t, f.gdb)
		long := strings.Repeat("é", directory.MaxLogin+46) // 300 characters
		for i, name := range []string{long, ""} {
			cl := addrN(10 + i)
			if _, err := f.s.Login(ctx, name, "correct horse battery", "/", cl, "", nil); !errors.Is(err, ErrBadCredentials) {
				t.Errorf("name of %d characters: %v", len(name), err)
			}
			if got := f.addressCount(AddrKey(cl.Addr)); got != 1 {
				t.Errorf("name of %d characters: address counted %d times", len(name), got)
			}
		}
		for k := range f.accountKeys() {
			if strings.HasPrefix(k, "login:") {
				t.Errorf("account key %.20q… kept for an empty or over-long name", k)
			}
		}
		if got := n("users"); got != 0 {
			t.Errorf("%d user statements for an empty or over-long name", got)
		}

		// An over-long password with alice's name: wrong, counted on her name; her name is looked
		// up (the failure targets her, sign-in-statistics), her stored hash is not read.
		over := strings.Repeat("x", MaxPasswordLen+1)
		if _, err := f.s.Login(ctx, "alice", over, "/", addrN(20), "", nil); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("over-long password: %v", err)
		}
		if got := n("users"); got != 1 {
			t.Errorf("%d user statements for an over-long password, want 1 (the lookup)", got)
		}
		if got := f.accountKeys()["login:alice"]; got != 1 {
			t.Errorf("login:alice counted %d times", got)
		}
		for i := range 4 {
			if _, err := f.s.Login(ctx, "alice", "wrong", "/", addrN(21+i), "", nil); !errors.Is(err, ErrBadCredentials) {
				t.Fatal(err)
			}
		}
		var th *ThrottledError
		if _, err := f.s.Login(ctx, "alice", over, "/", addrN(30), "", nil); !errors.As(err, &th) {
			t.Errorf("sixth attempt, over-long password: %v, want throttled", err)
		}
	})
}

func TestChangePasswordLimit(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		n := statements(t, f.gdb)
		err := f.s.ChangePassword(ctx, cur, strings.Repeat("x", 2000), "new horse battery", requester)
		if !errors.Is(err, ErrBadCredentials) {
			t.Errorf("over-long current password: %v", err)
		}
		if got := n("users"); got != 0 {
			t.Errorf("stored password read %d times", got)
		}
		if got := f.accountKeys()["user:"+f.alice.ID.String()]; got != 1 {
			t.Errorf("counted %d times", got)
		}
		f.login(t, "correct horse battery")
	})
}

func TestResetRequestLimit(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		n := statements(t, f.gdb)
		if err := f.s.RequestReset(ctx, strings.Repeat("a", directory.MaxLogin+1), addrN(40)); err != nil {
			t.Fatal(err)
		}
		if got := n("users"); got != 0 || len(f.mail.sent) != 0 {
			t.Errorf("%d user statements, %d mails", got, len(f.mail.sent))
		}
		if got := f.addressCount("forgot:" + AddrKey(addrN(40).Addr)); got != 1 {
			t.Errorf("address counted %d times", got)
		}
	})
}

func TestSecondFactorLimits(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.enrolTOTP(t, f.current(t))
		o, err := f.s.Login(ctx, "alice", "correct horse battery", "/", requester, "", nil)
		if err != nil || o.Pending == "" {
			t.Fatal(o, err)
		}
		n := statements(t, f.gdb)
		for _, m := range []string{MethodRecovery, MethodTOTP} {
			_, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: m, Code: strings.Repeat("a", 1000)}, requester, "", f.defaultOf)
			if !errors.Is(err, ErrWrongCode) {
				t.Errorf("%s: %v", m, err)
			}
		}
		if a, b := n("recovery_codes"), n("totp_secrets"); a != 0 || b != 0 {
			t.Errorf("%d recovery code and %d TOTP statements", a, b)
		}
		if got := f.accountKeys()["mfa:"+f.alice.ID.String()]; got != 2 {
			t.Errorf("second-factor count %d", got)
		}
		if left, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); left != 10 {
			t.Errorf("%d recovery codes left", left)
		}

		// An over-long passkey answer is refused before it is parsed.
		big := []byte(`{"id":"` + strings.Repeat("A", maxCredential) + `"}`)
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, Credential: big}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long second-factor passkey answer: %v", err)
		}
		if _, err := f.s.PasskeyLogin(ctx, "", big, "/", addrN(50), "", f.defaultDemand); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long passkey sign-in: %v", err)
		}
	})
}

func TestVerifyCodeLimit(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		pending := f.pendingVerify(t, requester)
		n := statements(t, f.gdb)
		if _, _, err := f.s.VerifyCode(ctx, pending, strings.Repeat("1", 1000), requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long code: %v", err)
		}
		if got := n("email_verifications"); got != 0 {
			t.Errorf("%d verification statements", got)
		}
		if got := f.accountKeys()["mfa:email:"+f.alice.ID.String()]; got != 1 {
			t.Errorf("email-code count %d", got)
		}
	})
}

func TestSignUpLimits(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		for _, c := range []struct{ email, reason string }{
			{strings.Repeat("a", 300) + "@example.org", "too long"},
			{"", "required"},
		} {
			form := ninaForm()
			form.Email = c.email
			cl := f.fresh()
			err := f.s.RequestSignUp(ctx, form, cl)
			var ie *directory.InvalidError
			if !errors.As(err, &ie) || ie.Field != "email" || ie.Reason != c.reason {
				t.Errorf("email of %d characters: %v", len(c.email), err)
			}
			if got := f.addressCount("signup:" + AddrKey(cl.Addr)); got != 1 {
				t.Errorf("email of %d characters: address counted %d times", len(c.email), got)
			}
		}
		for k := range f.accountKeys() {
			if strings.HasPrefix(k, "signup:") {
				t.Errorf("account key %.20q… kept for an empty or over-long address", k)
			}
		}

		// The confirmation's password: an over-long one is wrong, without a hash.
		token := f.signUp(t, ninaForm())
		if res := f.complete(t, token, strings.Repeat("x", MaxPasswordLen+1)); res.Status != SignUpWrongPassword {
			t.Errorf("over-long confirmation password: %v", res.Status)
		}
		if res := f.complete(t, token, ninaPassword); res.Status != SignUpCreated {
			t.Errorf("then the right one: %v", res.Status)
		}
	})
}
