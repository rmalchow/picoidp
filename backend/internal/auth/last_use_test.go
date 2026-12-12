package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// lastSignIn is alice's last sign-in, zero for none.
func (f *fixture) lastSignIn(t *testing.T) time.Time {
	t.Helper()
	got, err := f.s.LastSignIns(ctx, []uuid.UUID{f.alice.ID})
	if err != nil {
		t.Fatal(err)
	}
	return got[f.alice.ID]
}

// TestLastSignIn: a sign-in and a resume record the last sign-in, a step-up does not
// (last-use-timestamps design.md Decision 1).
func TestLastSignIn(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		if got := f.lastSignIn(t); !got.IsZero() {
			t.Fatalf("before any sign-in: %v", got)
		}
		cookie := f.login(t, "correct horse battery")
		first := f.s.ts()
		if got := f.lastSignIn(t); !got.Equal(first) {
			t.Fatalf("sign-in: %v, want %v", got, first)
		}
		cur := f.cur(t, cookie)
		seed, _ := f.enrolTOTP(t, cur)
		*f.clock = f.clock.Add(2 * time.Minute)
		if _, err := f.s.StepUp(ctx, f.cur(t, cookie), cookie, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester); err != nil {
			t.Fatal(err)
		}
		if got := f.lastSignIn(t); !got.Equal(first) {
			t.Errorf("step-up changed it: %v, want %v", got, first)
		}
		if _, err := f.s.Session(ctx, cookie, AppProfile); err != nil {
			t.Fatal(err)
		}
		if got := f.lastSignIn(t); !got.Equal(first) {
			t.Errorf("a session's use changed it: %v", got)
		}
	})
}

func TestLastSignInResume(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		*f.clock = f.clock.Add(3 * time.Hour)
		d, err := f.s.StartResume(ctx, req, "", wikiReturn, false)
		if err != nil || d.Next != ResumeChallenge {
			t.Fatalf("start: %+v %v", d, err)
		}
		if r, err := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, *req.Remembered), wikiReturn); err != nil || r.Cookie == "" {
			t.Fatalf("resume: %+v %v", r, err)
		}
		if got, want := f.lastSignIn(t), f.s.ts(); !got.Equal(want) {
			t.Errorf("resume: %v, want %v", got, want)
		}
	})
}

// TestTOTPUsedAt: enrolment's step is no use; a later accepted code is (Decision 2).
func TestTOTPUsedAt(t *testing.T) {
	created := time.Date(2026, 12, 12, 10, 0, 5, 0, time.UTC)
	s := totpStepAt(created)
	for _, c := range []struct {
		step int64
		want *time.Time
	}{
		{s - 1, nil}, {s, nil}, {s + 1, nil},
		{s + 2, new(time.Date(2026, 12, 12, 10, 1, 0, 0, time.UTC))},
	} {
		got := TOTPUsedAt(c.step, created)
		if (got == nil) != (c.want == nil) || got != nil && !got.Equal(*c.want) {
			t.Errorf("step %+d: %v, want %v", c.step-s, got, c.want)
		}
	}
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		seed, _ := f.enrolTOTP(t, f.cur(t, cookie))
		used := func() *time.Time {
			got, err := f.s.SecondFactors(ctx, []uuid.UUID{f.alice.ID})
			if err != nil {
				t.Fatal(err)
			}
			return got[f.alice.ID].TOTPUsedAt
		}
		if u := used(); u != nil {
			t.Fatalf("enrolled: %v", u)
		}
		*f.clock = f.clock.Add(2 * time.Minute)
		if _, err := f.s.StepUp(ctx, f.cur(t, cookie), cookie, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester); err != nil {
			t.Fatal(err)
		}
		want := time.Unix(totpStepAt(*f.clock)*totpStep, 0)
		if u := used(); u == nil || !u.Equal(want) {
			t.Errorf("used: %v, want %v", u, want)
		}
	})
}
