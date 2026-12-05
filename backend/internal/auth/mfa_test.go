package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

func TestHOTPVector(t *testing.T) {
	// RFC 6238 Appendix B, SHA-1, T = 59 s.
	if got := hotp([]byte("12345678901234567890"), uint64(totpStepAt(time.Unix(59, 0)))); got != "287082" {
		t.Errorf("got %s", got)
	}
}

// current signs alice in and returns her session.
func (f *fixture) current(t *testing.T) *Current {
	t.Helper()
	cur, err := f.s.Session(ctx, f.login(t, "correct horse battery"))
	if err != nil || cur == nil {
		t.Fatal(cur, err)
	}
	return cur
}

// enrolTOTP sets up TOTP for cur and returns the seed and the recovery codes.
func (f *fixture) enrolTOTP(t *testing.T, cur *Current) ([]byte, []string) {
	t.Helper()
	setup, err := f.s.BeginTOTP(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := b32.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(setup.URI, "otpauth://totp/www.idp.acmealias.org:alice?") || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
		t.Errorf("setup: %s %.40s", setup.URI, setup.QR)
	}
	if _, err := f.s.ConfirmTOTP(ctx, cur, setup.State, "abcdef"); !errors.Is(err, ErrWrongCode) {
		t.Errorf("wrong code: %v", err)
	}
	codes, err := f.s.ConfirmTOTP(ctx, cur, setup.State, f.code(seed, 0))
	if err != nil {
		t.Fatal(err)
	}
	return seed, codes
}

func (f *fixture) code(seed []byte, offset int64) string {
	return hotp(seed, uint64(totpStepAt(*f.clock)+offset))
}

func (f *fixture) cur(t *testing.T, cookie string) *Current {
	t.Helper()
	cur, err := f.s.Session(ctx, cookie)
	if err != nil || cur == nil {
		t.Fatal(cur, err)
	}
	return cur
}

func TestTOTP(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		otherCookie := f.login(t, "correct horse battery")
		cookie := f.login(t, "correct horse battery")
		cur := f.cur(t, cookie)
		// A state of another session is refused.
		setup, err := f.s.BeginTOTP(ctx, f.cur(t, otherCookie))
		if err != nil {
			t.Fatal(err)
		}
		seed0, _ := b32.DecodeString(setup.Secret)
		if _, err := f.s.ConfirmTOTP(ctx, cur, setup.State, f.code(seed0, 0)); !errors.Is(err, ErrInvalidState) {
			t.Errorf("other session's state: %v", err)
		}

		seed, codes := f.enrolTOTP(t, cur)
		if len(codes) != 10 {
			t.Fatalf("codes: %v", codes)
		}
		// The first factor ended the other session, not this one.
		if f.valid(t, otherCookie) || !f.valid(t, cookie) {
			t.Error("first factor: other session kept or own ended")
		}
		var row totpSecret
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if strings.Contains(row.Secret, b32.EncodeToString(seed)) || strings.Contains(row.Secret, string(seed)) {
			t.Error("seed stored in plain text")
		}
		if _, err := testKeys.Decrypt(kek.TOTPSeed, row.Secret, totpAAD(uuid.Must(uuid.NewV7()))); err == nil {
			t.Error("secret decrypts for another user")
		}
		if _, err := f.s.BeginTOTP(ctx, cur); !errors.Is(err, ErrTOTPExists) {
			t.Errorf("second set-up: %v", err)
		}

		// The confirming code is not accepted again; the next step's is, once.
		gdb := f.gdb.WithContext(ctx)
		if ok, _ := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 0)); ok {
			t.Error("confirming code replayed")
		}
		if ok, err := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 1)); !ok || err != nil {
			t.Errorf("next step: %v", err)
		}
		if ok, _ := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 1)); ok {
			t.Error("code accepted twice")
		}

		// Sign-in now needs the second factor.
		o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/security", requester, "", nil)
		if err != nil || o.Cookie != "" || o.Pending == "" {
			t.Fatalf("login: %+v %v", o, err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: "12345"}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("wrong code: %v", err)
		}
		*f.clock = f.clock.Add(90 * time.Second)
		c, ret, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "", f.defaultOf)
		if err != nil || ret != "/profile/security" {
			t.Fatalf("totp: %q %v", ret, err)
		}
		if s := f.cur(t, c.Cookie).Session; s.AMR != "pwd otp mfa" || s.ACR() != "mfa" {
			t.Errorf("amr %q acr %q", s.AMR, s.ACR())
		}

		// Recovery codes: once each.
		c, _, err = f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodRecovery, Code: strings.ToUpper(codes[0])}, requester, "", f.defaultOf)
		if err != nil || f.cur(t, c.Cookie).Session.AMR != "pwd otp mfa" {
			t.Fatalf("recovery: %v", err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodRecovery, Code: codes[0]}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("used code: %v", err)
		}
		if n, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); n != 9 {
			t.Errorf("left: %d", n)
		}
		fresh, err := f.s.IssueRecoveryCodes(ctx, cur)
		if err != nil || len(fresh) != 10 {
			t.Fatal(err)
		}
		if ok, _ := f.s.useRecoveryCode(gdb, f.alice.ID, codes[1]); ok {
			t.Error("old set still works")
		}

		// A password reset voids the pending sign-in.
		f.setPassword(t, f.s.hasher, "another horse battery")
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodRecovery, Code: fresh[0]}, requester, "", f.defaultOf); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("after reset: %v", err)
		}

		// No secret in the audit events.
		var evs []directory.AuditEvent
		f.gdb.Where("action LIKE ?", "user.mfa.%").Find(&evs)
		if len(evs) < 3 {
			t.Errorf("events: %d", len(evs))
		}
		for _, e := range evs {
			if strings.Contains(e.Detail, b32.EncodeToString(seed)) || strings.Contains(e.Detail, fresh[0]) || strings.Contains(e.Detail, row.Secret) {
				t.Errorf("secret in %s: %s", e.Action, e.Detail)
			}
		}

		// Removing the last factor deletes the codes.
		if err := f.s.RemoveTOTP(ctx, actorOf(f.alice), f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); n != 0 {
			t.Errorf("codes left after the last factor: %d", n)
		}
		if _, err := f.s.IssueRecoveryCodes(ctx, cur); !errors.Is(err, ErrNoSecondFactor) {
			t.Errorf("issue without factor: %v", err)
		}
	})
}

func (f *fixture) insertPasskey(t *testing.T, userID uuid.UUID, name string) Passkey {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	p := Passkey{ID: id, UserID: userID, Name: name, CredentialID: id.String(), CredentialKey: credentialKey(id[:]),
		PublicKey: []byte{1}, CreatedAt: f.s.ts()}
	if err := f.gdb.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPasskeys(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		bob, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "bob", Email: "bob@example.org", DisplayName: "Bob", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		bobs := f.insertPasskey(t, bob.ID, "Bob's key")
		if _, err := f.s.RenamePasskey(ctx, actorOf(f.alice), f.alice.ID, bobs.ID, "mine"); !errors.Is(err, ErrNotFound) {
			t.Errorf("rename foreign: %v", err)
		}
		if err := f.s.RemovePasskey(ctx, actorOf(f.alice), f.alice.ID, bobs.ID); err != nil {
			t.Fatal(err)
		}
		var still Passkey
		if err := f.gdb.Where("id = ?", bobs.ID).Take(&still).Error; err != nil || still.Name != "Bob's key" {
			t.Errorf("bob's passkey changed: %+v %v", still, err)
		}

		opts, state, err := f.s.BeginPasskeyRegistration(ctx, cur)
		if err != nil || state == "" || opts.Response.RelyingParty.ID != "www.idp.acmealias.org" {
			t.Fatalf("options: %+v %v", opts, err)
		}
		if _, _, err := f.s.FinishPasskeyRegistration(ctx, cur, "Key", state, []byte(`{"id":"x"}`)); !errors.Is(err, ErrPasskeyFailed) {
			t.Errorf("garbage: %v", err)
		}
		mine := f.insertPasskey(t, f.alice.ID, "MacBook")
		if p, err := f.s.RenamePasskey(ctx, actorOf(f.alice), f.alice.ID, mine.ID, "MacBook Pro"); err != nil || p.Name != "MacBook Pro" {
			t.Errorf("rename: %+v %v", p, err)
		}
		for i := range MaxPasskeys - 1 {
			f.insertPasskey(t, f.alice.ID, "k"+string(rune('a'+i)))
		}
		if _, _, err := f.s.BeginPasskeyRegistration(ctx, cur); !errors.Is(err, ErrTooManyPasskeys) {
			t.Errorf("21st: %v", err)
		}

		// Everything goes with the user.
		if err := f.gdb.Create(&totpSecret{UserID: f.alice.ID, Secret: "x", CreatedAt: f.s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.IssueRecoveryCodes(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.DeleteUser(ctx, directory.System, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		for _, m := range []any{&Passkey{}, &recoveryCode{}, &totpSecret{}} {
			var n int64
			f.gdb.Model(m).Where("user_id = ?", f.alice.ID).Count(&n)
			if n != 0 {
				t.Errorf("%T left: %d", m, n)
			}
		}
	})
}
