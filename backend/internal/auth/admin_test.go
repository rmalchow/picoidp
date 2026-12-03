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
		if err != nil || has[f.alice.ID] {
			t.Errorf("second factor left: %v %v", has, err)
		}
	})
}
