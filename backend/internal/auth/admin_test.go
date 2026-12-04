package auth

import (
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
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
		f.insertPasskey(t, f.alice.ID, "key 1")
		f.insertPasskey(t, f.alice.ID, "key 2")
		f.insertPasskey(t, keysOnly, "key")
		got, err := f.s.SecondFactors(ctx, []uuid.UUID{f.alice.ID, keysOnly, none})
		if err != nil {
			t.Fatal(err)
		}
		want := map[uuid.UUID]Factors{f.alice.ID: {TOTP: true, Passkeys: 2}, keysOnly: {Passkeys: 1}}
		for id, w := range want {
			if got[id] != w {
				t.Errorf("%v: %+v, want %+v", id, got[id], w)
			}
		}
		if len(got) != 2 || got[none].Any() {
			t.Errorf("got %+v", got)
		}
	})
}
