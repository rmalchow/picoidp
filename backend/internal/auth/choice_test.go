package auth

import (
	"context"
	"strings"
	"testing"
)

// TestResumeConditionsAsks: a target that asks for the account is never resumed by itself, also
// where the browser holds the remembered user's own session for it, which would otherwise lead to
// the step-up; Continue skips the condition (account-choice design.md Decision 8, tasks 4.1).
func TestResumeConditionsAsks(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		asking := wikiReturn + "&prompt=select_account"
		f.s.Asks = func(_ context.Context, ret string) (bool, error) {
			return strings.Contains(ret, "select_account"), nil
		}
		decide := func(cookie, ret string, explicit bool) int {
			t.Helper()
			d, err := f.s.DecideResume(ctx, req, cookie, ret, explicit)
			if err != nil {
				t.Fatal(err)
			}
			return d.Next
		}
		if n, e := decide("", asking, false), decide("", asking, true); n != ResumeLogin || e != ResumeChallenge {
			t.Errorf("no session: %d %d", n, e)
		}
		if n := decide("", wikiReturn, false); n != ResumeChallenge {
			t.Errorf("a target that does not ask: %d", n)
		}
		own := f.signIn(t, "alice", wikiReturn, "")
		if n, e := decide(own, asking, false), decide(own, asking, true); n != ResumeLogin || e != ResumeStepUp {
			t.Errorf("own session: %d %d", n, e)
		}
		if n := decide(own, wikiReturn, false); n != ResumeStepUp {
			t.Errorf("own session, a target that does not ask: %d", n)
		}
	})
}
