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
	for _, tbl := range []string{"users", "directory_objects", "totp_secrets", "recovery_codes", "mail_codes", "passkeys"} {
		mu[tbl] = &atomic.Int64{}
	}
	name := "test:statements_" + uuid.NewString()
	count := func(db *gorm.DB) {
		tbl := db.Statement.Table
		if e := db.Statement.TableExpr; e != nil && len(strings.Fields(e.SQL)) > 0 {
			tbl = strings.Fields(e.SQL)[0] // "directory_objects o"
		}
		if n := mu[tbl]; n != nil {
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
			if _, err := f.s.Login(ctx, "", name, "correct horse battery", "/", cl, ""); !errors.Is(err, ErrBadCredentials) {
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
		if got := n("users") + n("directory_objects"); got != 0 {
			t.Errorf("%d user statements for an empty or over-long name", got)
		}

		// An over-long password with alice's name: wrong, counted on her name; her name is looked
		// up (the failure targets her, sign-in-statistics), her stored hash is not read.
		over := strings.Repeat("x", MaxPasswordLen+1)
		if _, err := f.s.Login(ctx, "", "alice", over, "/", addrN(20), ""); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("over-long password: %v", err)
		}
		if got := n("users") + n("directory_objects"); got != 1 {
			t.Errorf("%d user statements for an over-long password, want 1 (the lookup)", got)
		}
		if got := f.accountKeys()["login:alice"]; got != 1 {
			t.Errorf("login:alice counted %d times", got)
		}
		for i := range 4 {
			if _, err := f.s.Login(ctx, "", "alice", "wrong", "/", addrN(21+i), ""); !errors.Is(err, ErrBadCredentials) {
				t.Fatal(err)
			}
		}
		var th *ThrottledError
		if _, err := f.s.Login(ctx, "", "alice", over, "/", addrN(30), ""); !errors.As(err, &th) {
			t.Errorf("sixth attempt, over-long password: %v, want throttled", err)
		}
	})
}

func TestForgotLimit(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		out, err := f.s.StartSignIn(ctx, strings.Repeat("a", directory.MaxLogin+1), "", addrN(40))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Forgot(ctx, out.Flow, "", addrN(40)); err != nil {
			t.Fatal(err)
		}
		if len(f.mail.sent) != 0 {
			t.Errorf("%d mails", len(f.mail.sent))
		}
		if got := f.addressCount("forgot:" + AddrKey(addrN(40).Addr)); got != 1 {
			t.Errorf("address counted %d times", got)
		}
	})
}

func TestSecondFactorLimits(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.enrolTOTP(t, f.current(t))
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/", requester, "")
		if err != nil || o.Flow == "" {
			t.Fatal(o, err)
		}
		n := statements(t, f.gdb)
		for _, m := range []string{MethodRecovery, MethodTOTP} {
			_, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: m, Code: strings.Repeat("a", 1000)}, requester, "")
			if !errors.Is(err, ErrWrongCode) {
				t.Errorf("%s: %v", m, err)
			}
		}
		// The only TOTP statements are the flow's credential-stamp checks (created_at, no
		// secret), one per attempt.
		if a, b := n("recovery_codes"), n("totp_secrets"); a != 0 || b != 2 {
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
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, Credential: big}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long second-factor passkey answer: %v", err)
		}
		if _, err := f.s.PasskeyLogin(ctx, "", "", big, "/", addrN(50), ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long passkey sign-in: %v", err)
		}
	})
}

func TestCodeLimit(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		out, err := f.s.Login(ctx, "", "alice", pw, "", requester, "")
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		n := statements(t, f.gdb)
		if _, _, err := f.s.EnterCode(ctx, out.Flow, strings.Repeat("z", 1000), requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("over-long code: %v", err)
		}
		if got := n("mail_codes"); got != 0 {
			t.Errorf("%d mail code statements", got)
		}
		if got := f.accountKeys()["code:alice:"+AddrKey(requester.Addr)]; got != 1 {
			t.Errorf("code count %d", got)
		}
		if got := f.accountKeys()["mfa:"+f.alice.ID.String()]; got != 0 {
			t.Errorf("second-factor count %d", got)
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

	})
}

// TestCodeDigitFirst: an entry starting with a digit, an authenticator code typed by mistake, is
// refused before the throttle: not counted, no mail code read (mail-code-format design.md).
func TestCodeDigitFirst(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		out, err := f.s.Login(ctx, "", "alice", pw, "", requester, "")
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		code := f.lastCode(t)
		if code[0] < 'a' || code[0] > 'z' || code[4] != '-' {
			t.Errorf("code %q", code)
		}
		n := statements(t, f.gdb)
		for i := 0; i < codeWrongMax+1; i++ {
			if _, _, err := f.s.EnterCode(ctx, out.Flow, "123456", requester, ""); !errors.Is(err, ErrWrongCode) {
				t.Fatalf("digit-first code: %v", err)
			}
		}
		if got := n("mail_codes"); got != 0 {
			t.Errorf("%d mail code statements", got)
		}
		if got := f.accountKeys()["code:alice:"+AddrKey(requester.Addr)]; got != 0 {
			t.Errorf("code count %d", got)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, " "+strings.ToUpper(strings.Replace(code, "-", " ", 1)), requester, ""); err != nil {
			t.Errorf("correct code in upper case with a space: %v", err)
		}
	})
}
