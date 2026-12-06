package auth

import (
	"strings"
	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The first page answers every name with the password page and a flow cookie of one size,
// alice's included (she has a password).
func TestSignInName(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		var size int
		for i, c := range []struct{ in, want string }{
			{"alice", "alice"},
			{"Zoë Ünal", "Zoë Ünal"},
			{strings.Repeat("ü", directory.MaxLogin), strings.Repeat("ü", directory.MaxLogin)},
			{strings.Repeat("a", directory.MaxLogin+1), ""}, // over-long: held as no name
			{"", ""},
			{"Alice@Example.org", "Alice@Example.org"},
		} {
			out, err := f.s.StartSignIn(ctx, c.in, "/profile/", requester)
			if err != nil {
				t.Fatal(err)
			}
			if out.Next != NextPassword || out.Cookie != "" {
				t.Errorf("%d: %+v", i, out)
			}
			if i == 0 {
				size = len(out.Flow)
			} else if len(out.Flow) != size {
				t.Errorf("%d: flow of %d bytes, the first %d", i, len(out.Flow), size)
			}
			if got, ok := f.s.SignInName(out.Flow); !ok || got != c.want {
				t.Errorf("%d: %q %v, want %q", i, got, ok, c.want)
			}
		}
		if len(f.mail.sent) != 0 {
			t.Errorf("mail sent: %+v", f.mail.sent)
		}
		for _, bad := range []string{"", "x", strings.Repeat("A", size)} {
			if _, ok := f.s.SignInName(bad); ok {
				t.Errorf("%q opened", bad[:min(len(bad), 8)])
			}
		}
	})
}
