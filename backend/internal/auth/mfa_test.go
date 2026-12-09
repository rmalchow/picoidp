package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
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
	cur, err := f.s.Session(ctx, f.login(t, "correct horse battery"), AppProfile)
	if err != nil || cur == nil {
		t.Fatal(cur, err)
	}
	return cur
}

// enrolTOTP gives cur's user a TOTP secret, its current step used, and returns the seed and the
// recovery codes.
func (f *fixture) enrolTOTP(t *testing.T, cur *Current) ([]byte, []string) {
	t.Helper()
	secret, codes, err := f.s.AddTOTPForTest(ctx, cur.User)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := b32.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return seed, codes
}

// proved is cur with a proof of a held factor now, as a sign-in with one records it.
func (f *fixture) proved(cur *Current) *Current {
	c := *cur
	now := f.s.ts()
	c.Session.ProvedAt = &now
	return &c
}

// unproved is cur without a proof. A sign-in of a user holding no second factor counts as one
// (auth.finish), so a session signed in before a test helper adds a factor still carries it.
func unproved(cur *Current) *Current {
	c := *cur
	c.Session.ProvedAt = nil
	return &c
}

func (f *fixture) code(seed []byte, offset int64) string {
	return hotp(seed, uint64(totpStepAt(*f.clock)+offset))
}

func (f *fixture) cur(t *testing.T, cookie string) *Current {
	t.Helper()
	cur, err := f.s.Session(ctx, cookie, AppProfile)
	if err != nil || cur == nil {
		t.Fatal(cur, err)
	}
	return cur
}

func TestTOTP(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		seed, codes := f.enrolTOTP(t, cur)
		if len(codes) != 10 {
			t.Fatalf("codes: %v", codes)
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

		// The current step's code is not accepted again; the next step's is, once.
		gdb := f.gdb.WithContext(ctx)
		if ok, _ := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 0)); ok {
			t.Error("used code replayed")
		}
		if ok, err := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 1)); !ok || err != nil {
			t.Errorf("next step: %v", err)
		}
		if ok, _ := f.s.checkTOTP(gdb, f.alice.ID, f.code(seed, 1)); ok {
			t.Error("code accepted twice")
		}

		// Sign-in now needs the second factor.
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/security", requester, "")
		if err != nil || o.Cookie != "" || o.Flow == "" {
			t.Fatalf("login: %+v %v", o, err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: "12345"}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("wrong code: %v", err)
		}
		*f.clock = f.clock.Add(90 * time.Second)
		c, ret, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil || ret != "/profile/security" {
			t.Fatalf("totp: %q %v", ret, err)
		}
		if s := f.cur(t, c.Cookie).Session; s.AMR != "pwd otp mfa" || s.Factors != "password totp" {
			t.Errorf("amr %q factors %q", s.AMR, s.Factors)
		}
		totpSession := c.Cookie

		// Recovery codes: once each. A recovery code leads to a confirm code, then to the offer
		// of a replacement, which "Not now" declines.
		c, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: strings.ToUpper(codes[0])}, requester, "")
		if err != nil || c.Next != NextCode {
			t.Fatalf("recovery: %+v %v", c, err)
		}
		c, _, err = f.s.EnterCode(ctx, c.Flow, f.lastCode(t), requester, "")
		if err != nil || c.Next != NextEnrol {
			t.Fatalf("confirm after recovery: %+v %v", c, err)
		}
		if p, err := f.s.Enrolment(ctx, c.Flow); err != nil || !p.Optional || !p.TOTP || !p.Passkey {
			t.Errorf("replacement offered: %+v %v", p, err)
		}
		out, _, err := f.s.SkipEnrolment(ctx, c.Flow, requester, "")
		skipped := out.Cookie
		if err != nil || f.cur(t, skipped).Session.AMR != "pwd otp mfa" || f.cur(t, skipped).Session.ProvedAt == nil {
			t.Fatalf("not now: %v", err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: codes[0]}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("used code: %v", err)
		}
		if n, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); n != 9 {
			t.Errorf("left: %d", n)
		}
		// A new set needs a recent proof: a session without one is refused, the recovery code and
		// its confirm code are one.
		if _, err := f.s.IssueRecoveryCodes(ctx, unproved(cur)); !errors.Is(err, ErrProofRequired) {
			t.Errorf("new set without a proof: %v", err)
		}
		proved := f.cur(t, skipped)
		if !f.valid(t, totpSession) {
			t.Fatal("the other session ended before the new set")
		}
		n := len(f.mail.sent)
		fresh, err := f.s.IssueRecoveryCodes(ctx, proved)
		if err != nil || len(fresh) != 10 {
			t.Fatal(err)
		}
		// A factor change like the others: the other sessions end, this one stays, a mail goes.
		if f.valid(t, totpSession) || !f.valid(t, skipped) {
			t.Error("a new set kept the other sessions or ended this one")
		}
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.SignInChanged {
			t.Errorf("%d mails after a new set", len(f.mail.sent)-n)
		}
		if ok, _ := f.s.useRecoveryCode(gdb, f.alice.ID, codes[1]); ok {
			t.Error("old set still works")
		}

		// A password reset voids the pending sign-in.
		f.setPassword(t, f.s.hasher, "another horse battery")
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: fresh[0]}, requester, ""); !errors.Is(err, ErrPendingInvalid) {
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
		if err := f.s.RemoveTOTP(ctx, proved); err != nil {
			t.Fatal(err)
		}
		if n, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); n != 0 {
			t.Errorf("codes left after the last factor: %d", n)
		}
		if _, err := f.s.IssueRecoveryCodes(ctx, proved); !errors.Is(err, ErrNoSecondFactor) {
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
		cur := f.proved(f.current(t))
		bob, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "bob", Email: "bob@example.org", DisplayName: "Bob", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		bobs := f.insertPasskey(t, bob.ID, "Bob's key")
		if _, err := f.s.RenamePasskey(ctx, actorOf(f.alice), f.alice.ID, bobs.ID, "mine"); !errors.Is(err, ErrNotFound) {
			t.Errorf("rename foreign: %v", err)
		}
		if err := f.s.RemovePasskey(ctx, cur, bobs.ID); err != nil {
			t.Fatal(err)
		}
		var still Passkey
		if err := f.gdb.Where("id = ?", bobs.ID).Take(&still).Error; err != nil || still.Name != "Bob's key" {
			t.Errorf("bob's passkey changed: %+v %v", still, err)
		}

		garbage := func(opts *protocol.CredentialCreation) []byte {
			if opts.Response.RelyingParty.ID != "www.idp.acmealias.org" {
				t.Errorf("options: %+v", opts.Response.RelyingParty)
			}
			return []byte(`{"id":"x"}`)
		}
		if _, _, err := f.s.AddPasskeyForTest(ctx, cur.User, "Key", garbage); !errors.Is(err, ErrPasskeyFailed) {
			t.Errorf("garbage: %v", err)
		}
		mine := f.insertPasskey(t, f.alice.ID, "MacBook")
		if p, err := f.s.RenamePasskey(ctx, actorOf(f.alice), f.alice.ID, mine.ID, "MacBook Pro"); err != nil || p.Name != "MacBook Pro" {
			t.Errorf("rename: %+v %v", p, err)
		}
		for i := range MaxPasskeys - 1 {
			f.insertPasskey(t, f.alice.ID, "k"+string(rune('a'+i)))
		}
		if _, _, err := f.s.AddPasskeyForTest(ctx, cur.User, "Key", garbage); !errors.Is(err, ErrTooManyPasskeys) {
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

// TestProfileRemoval: a removal in My profile needs a proof within ProofWindow; it ends the user's
// other sessions, keeps the one removing, and mails the user. A user is mailed only when something
// was removed.
func TestProfileRemoval(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		other := f.login(t, pw)
		cur := f.current(t)
		f.enrolTOTP(t, cur)
		key := f.insertPasskey(t, f.alice.ID, "YubiKey")
		if err := f.s.RemoveTOTP(ctx, unproved(cur)); !errors.Is(err, ErrProofRequired) {
			t.Errorf("without a proof: %v", err)
		}
		late := f.proved(cur)
		*f.clock = f.clock.Add(ProofWindow + time.Second)
		if err := f.s.RemovePasskey(ctx, late, key.ID); !errors.Is(err, ErrProofRequired) {
			t.Errorf("proof too old: %v", err)
		}
		n := len(f.mail.sent)
		proved := f.proved(cur)
		if err := f.s.RemovePasskey(ctx, proved, key.ID); err != nil {
			t.Fatal(err)
		}
		if f.valid(t, other) {
			t.Error("the other session survived the removal")
		}
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.SignInChanged {
			t.Errorf("mails after the removal: %d", len(f.mail.sent)-n)
		}
		if left, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); left != 10 {
			t.Errorf("codes left while the TOTP secret stays: %d", left)
		}
		// Nothing to remove: no mail.
		if err := f.s.RemovePasskey(ctx, proved, key.ID); err != nil || len(f.mail.sent) != n+1 {
			t.Errorf("second removal: %v, %d mails", err, len(f.mail.sent)-n)
		}
	})
}
