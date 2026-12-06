package directory

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestEmailVerifiedFlag(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		reload := func(id uuid.UUID) User { return must[User](t)(s.User(ctx, id)) }
		setVerified := func(id uuid.UUID) {
			if err := gdb.Model(&objectRow{}).Where("id = ?", id).Update("email_verified", true).Error; err != nil {
				t.Fatal(err)
			}
		}
		lastUpdate := func() map[string]any {
			ev := events(t, gdb, "user.update")
			var d map[string]any
			_ = json.Unmarshal([]byte(ev[len(ev)-1].Detail), &d)
			return d["changes"].(map[string]any)
		}

		// Created by an administrator, or by the bootstrap: unverified.
		must[uuid.UUID](t)(s.Bootstrap(ctx, "admin", "admin@example.org"))
		if must[User](t)(s.UserByLogin(ctx, "admin")).EmailVerified {
			t.Error("bootstrap user verified")
		}
		dave := must[User](t)(s.CreateUser(ctx, carol, RootID, user("dave")))
		if dave.EmailVerified || reload(dave.ID).EmailVerified {
			t.Error("administrator-created user verified")
		}

		// Signed up: verified, audited in the same transaction.
		nina := must[User](t)(s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), RootID, UserInput{Username: "nina", Email: "nina@example.org"}, false, nil))
		if !nina.EmailVerified || !reload(nina.ID).EmailVerified {
			t.Error("signed-up user unverified")
		}
		if ev := events(t, gdb, "user.email.verified"); len(ev) != 1 || ev[0].Target() != nina.ID || ev[0].ActorName != "nina" ||
			ev[0].Detail != `{"username":"nina","via":"signup"}` {
			t.Errorf("user.email.verified: %+v", ev)
		}

		// Other changes keep the flag.
		setVerified(dave.ID)
		name := "Dave D."
		must[User](t)(s.UpdateUser(ctx, carol, dave.ID, UserPatch{DisplayName: &name}))
		if !reload(dave.ID).EmailVerified {
			t.Error("display name change cleared the flag")
		}
		if _, ok := lastUpdate()["email_verified"]; ok {
			t.Error("email_verified listed without an email change")
		}
		// The same address sent back is no change.
		same := "dave@example.org"
		must[User](t)(s.UpdateUser(ctx, carol, dave.ID, UserPatch{Email: &same, DisplayName: &name}))
		if !reload(dave.ID).EmailVerified {
			t.Error("unchanged email cleared the flag")
		}

		// An email change clears it, listed in the same user.update.
		other := "dave@example.net"
		u := must[User](t)(s.UpdateUser(ctx, carol, dave.ID, UserPatch{Email: &other}))
		if u.EmailVerified || reload(dave.ID).EmailVerified {
			t.Error("email change kept the flag")
		}
		if c := lastUpdate()["email_verified"]; c == nil || c.([]any)[0] != true || c.([]any)[1] != false {
			t.Errorf("changes: %v", lastUpdate())
		}
		// Changed again while unverified: no [false, false] pair.
		third := "dave@example.com"
		must[User](t)(s.UpdateUser(ctx, carol, dave.ID, UserPatch{Email: &third}))
		if _, ok := lastUpdate()["email_verified"]; ok {
			t.Errorf("unverified change lists email_verified: %v", lastUpdate())
		}
		// A change of case only is a change.
		setVerified(dave.ID)
		upper := "Dave@example.com"
		must[User](t)(s.UpdateUser(ctx, carol, dave.ID, UserPatch{Email: &upper}))
		if reload(dave.ID).EmailVerified {
			t.Error("case-only change kept the flag")
		}

		// An unrelated change does not write back a flag read before a verification.
		var hooked bool
		s.EmailChanged = func(*gorm.DB, uuid.UUID) error { hooked = true; return nil }
		erin := must[User](t)(s.CreateUser(ctx, carol, RootID, user("erin")))
		setVerified(erin.ID) // after the read a patch would make, as a verification would be
		en := "Erin"
		must[User](t)(s.UpdateUser(ctx, carol, erin.ID, UserPatch{DisplayName: &en}))
		if !reload(erin.ID).EmailVerified || hooked {
			t.Errorf("flag %v, hook %v", reload(erin.ID).EmailVerified, hooked)
		}
	})
}
