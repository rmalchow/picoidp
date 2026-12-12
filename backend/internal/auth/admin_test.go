package auth

import (
	"errors"
	"testing"

	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

func TestRemoveSecondFactors(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		f.enrolTOTP(t, cur)
		f.insertPasskey(t, f.alice.ID, "key 1")
		f.insertPasskey(t, f.alice.ID, "key 2")
		carol := directory.Actor{ID: uuid.Must(uuid.NewV7()), Name: "carol"}
		if err := f.s.RemoveSecondFactors(ctx, carol, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		for _, m := range []any{&Passkey{}, &recoveryCode{}, &totpSecret{}} {
			var n int64
			f.gdb.Model(m).Where("user_id = ?", f.alice.ID).Count(&n)
			if n != 0 {
				t.Errorf("%T left: %d", m, n)
			}
		}
		var n int64
		f.gdb.Model(&directory.AuditEvent{}).Where("actor_name = ? AND action IN ?", "carol",
			[]string{"user.mfa.totp.remove", "user.mfa.passkey.remove"}).Count(&n)
		if n != 3 {
			t.Errorf("%d removal events by carol, want 3", n)
		}
		has, err := f.s.SecondFactors(ctx, []uuid.UUID{f.alice.ID})
		if err != nil || has[f.alice.ID].Any() {
			t.Errorf("second factor left: %v %v", has, err)
		}
		if f.count(t, &Session{}) != 0 {
			t.Error("a session of alice survived the removal")
		}
		if last := f.mail.sent[len(f.mail.sent)-1]; last.Template != mail.SignInChanged || last.To != f.alice.Email {
			t.Errorf("last mail %s to %s", last.Template, last.To)
		}
		// Nothing left: nothing happens, nobody is mailed.
		n0 := len(f.mail.sent)
		if err := f.s.RemoveSecondFactors(ctx, carol, f.alice.ID); err != nil || len(f.mail.sent) != n0 {
			t.Errorf("second removal: %v, %d mails", err, len(f.mail.sent)-n0)
		}
	})
}

// TestDeletePassword: an administrator deletes alice's password: her sessions and codes end, her
// address may receive sign-in codes for seven days, she is mailed, and her next sign-in is "Check
// your email". Never the administrator's own; a user without one is ErrNoPassword.
func TestDeletePassword(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.login(t, pw)
		f.unverify(t)
		carol := directory.Actor{ID: uuid.Must(uuid.NewV7()), Name: "carol"}
		if err := f.s.DeletePassword(ctx, directory.Actor{ID: f.alice.ID, Name: "alice"}, f.alice.ID); !errors.Is(err, ErrOwnPassword) {
			t.Fatalf("own password: %v", err)
		}
		if err := f.s.DeletePassword(ctx, carol, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if h, _ := storedHash(f.gdb, f.alice.ID); h != "" {
			t.Error("password left")
		}
		if f.count(t, &Session{}) != 0 {
			t.Error("a session of alice survived")
		}
		var n int64
		f.gdb.Model(&directory.AuditEvent{}).Where("actor_name = ? AND action = ? AND target_id = ?", "carol", "user.password.remove", f.alice.ID).Count(&n)
		if n != 1 {
			t.Errorf("%d user.password.remove events by carol", n)
		}
		if last := f.mail.sent[len(f.mail.sent)-1]; last.Template != mail.SignInChanged {
			t.Errorf("last mail %s", last.Template)
		}
		u, _ := f.dir.User(ctx, f.alice.ID)
		if u.CodeWindowUntil == nil || !u.CodeWindowUntil.After(f.s.now().Add(directory.CodeWindow-time.Minute)) {
			t.Errorf("code window %v", u.CodeWindowUntil)
		}
		out, err := f.s.StartSignIn(ctx, "alice", "/profile/", requester)
		if err != nil || out.Next != NextCode {
			t.Errorf("next sign-in: %+v %v", out, err)
		}
		if err := f.s.DeletePassword(ctx, carol, f.alice.ID); !errors.Is(err, ErrNoPassword) {
			t.Errorf("again: %v", err)
		}
	})
}

func TestSecondFactorKinds(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		mk := func(name string) uuid.UUID {
			u, err := f.dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			return u.ID
		}
		keysOnly, none := mk("uma"), mk("quentin")
		if err := f.gdb.Create(&totpSecret{UserID: f.alice.ID, Secret: "x", CreatedAt: f.s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		// alice's passkeys: one never used, one used; the latest use is the one reported.
		f.insertPasskey(t, f.alice.ID, "key 1")
		k2 := f.insertPasskey(t, f.alice.ID, "key 2")
		f.insertPasskey(t, keysOnly, "key")
		used := f.s.ts().Add(-time.Hour)
		if err := f.gdb.Model(&Passkey{}).Where("id = ?", k2.ID).Update("last_used_at", used).Error; err != nil {
			t.Fatal(err)
		}
		got, err := f.s.SecondFactors(ctx, []uuid.UUID{f.alice.ID, keysOnly, none})
		if err != nil {
			t.Fatal(err)
		}
		want := map[uuid.UUID]Factors{f.alice.ID: {TOTP: true, Passkeys: 2, PasskeysUsedAt: &used}, keysOnly: {Passkeys: 1}}
		for id, w := range want {
			g := got[id]
			if g.TOTP != w.TOTP || g.Passkeys != w.Passkeys || (g.PasskeysUsedAt == nil) != (w.PasskeysUsedAt == nil) ||
				g.PasskeysUsedAt != nil && !g.PasskeysUsedAt.Equal(*w.PasskeysUsedAt) || g.TOTPUsedAt != nil {
				t.Errorf("%v: %+v, want %+v", id, g, w)
			}
		}
		if len(got) != 2 || got[none].Any() {
			t.Errorf("got %+v", got)
		}
	})
}
