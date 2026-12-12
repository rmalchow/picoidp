package auth

import (
	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestPreferredSecondFactor: a second factor only preferred (acr_values=mfa) is asked of a user who
// holds one, and a user who holds none gets the session after the password, adding nothing
// (oidc-conformance design.md Decision 4).
func TestPreferredSecondFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		methods, off := []string{directory.MethodTOTP}, false
		if _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.PolicyPatch{
			SecondFactorMethods:  directory.Change[[]string]{Set: true, Value: &methods},
			SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}}, nil); err != nil {
			t.Fatal(err)
		}
		f.requiring(func(p directory.SignInPolicy) directory.Requirement { return p.Floor().PreferMFA() })
		const ret = "/oauth2/authorize?client_id=crm&acr_values=mfa"
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", ret, requester, "")
		if err != nil || o.Cookie == "" {
			t.Fatalf("no factor held: %+v %v", o, err)
		}
		if err := f.gdb.Create(&totpSecret{UserID: f.alice.ID, Secret: "x", CreatedAt: f.s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		if o, err := f.s.Login(ctx, "", "alice", "correct horse battery", ret, requester, ""); err != nil || o.Cookie != "" || o.Next != NextHeld {
			t.Errorf("factor held: %+v %v", o, err)
		}
	})
}
