package auth

import (
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// counting gives the fixture's service a statistics counter.
func (f *fixture) counting() {
	f.s.Stats = stats.New(f.gdb, slog.New(slog.DiscardHandler))
}

// counts flushes the counter and returns the stored counts by "step/outcome".
func (f *fixture) counts(t *testing.T) map[string]int64 {
	t.Helper()
	// Every pair counted must be a series of the statistics: the metrics show all pairs counted,
	// the statistics page only stats.All (metrics design.md Decision 7).
	if tot := f.s.Stats.Totals(); len(tot) != len(stats.All) {
		t.Errorf("counted outside stats.All: %v", tot[len(stats.All):])
	}
	if err := f.s.Stats.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r, err := f.s.Stats.Read(ctx, now.Add(-48*time.Hour), now.Add(24*time.Hour), stats.Day)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, s := range r.Series {
		for _, v := range s.Values {
			if v != 0 {
				out[s.Metric+"/"+s.Action] += v
			}
		}
	}
	return out
}

// signins returns the sign-in events (and self-service reset requests), oldest first.
func (f *fixture) signins(t *testing.T) []directory.AuditEvent {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Where("action LIKE ? OR action = ?", "signin.%", "user.password.reset.request").Order("id").Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	return evs
}

// trail is every stored column of every audit event, for searching for input.
func (f *fixture) trail(t *testing.T) string {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range evs {
		b.WriteString(e.ActorName + " " + e.Action + " " + e.Detail + " " + e.Kind() + "\n")
	}
	return b.String()
}

func wantEvent(t *testing.T, e directory.AuditEvent, action, actor string, target *directory.User, detail string) {
	t.Helper()
	if e.Action != action || e.ActorName != actor || e.Detail != detail {
		t.Errorf("event %s by %s %s, want %s by %s %s", e.Action, e.ActorName, e.Detail, action, actor, detail)
	}
	if (actor == "anonymous") != (e.ActorID == nil) {
		t.Errorf("%s: actor id %v for %s", action, e.ActorID, actor)
	}
	switch {
	case target == nil && e.TargetID != nil:
		t.Errorf("%s: target %v, want none", action, *e.TargetID)
	case target != nil && (e.Target() != target.ID || e.Kind() != directory.KindUser):
		t.Errorf("%s: target %v, want %s", action, e.TargetID, target.Username)
	}
}

var req = clientaddr.With(ctx, "203.0.113.7")

func TestSignInEventsPassword(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		if _, err := f.s.Login(req, "", "alice", "Tr0ub4dor&3", "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		// A password typed into the name field: nothing of it is recorded.
		if _, err := f.s.Login(req, "", "hunter2", "whatever", "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		if _, err := f.s.Login(req, "", "", "x", "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		// An over-long password with alice's name: a wrong password, targeting her.
		if _, err := f.s.Login(req, "", "alice", strings.Repeat("x", MaxPasswordLen+1), "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		cookie := f.login(t, pw)
		evs := f.signins(t)
		if len(evs) != 5 {
			t.Fatalf("%d events", len(evs))
		}
		wantEvent(t, evs[3], "signin.failure", "anonymous", &f.alice, `{"reason":"password","step":"password"}`)
		evs = append(evs[:3], evs[4])
		wantEvent(t, evs[0], "signin.failure", "anonymous", &f.alice, `{"reason":"password","step":"password"}`)
		wantEvent(t, evs[1], "signin.failure", "anonymous", nil, `{"reason":"unknown","step":"password"}`)
		wantEvent(t, evs[2], "signin.failure", "anonymous", nil, `{"reason":"unknown","step":"password"}`)
		wantEvent(t, evs[3], "signin.success", "alice", &f.alice, `{"amr":"pwd","app":"profile","factors":"password"}`)
		if a := evs[0].ClientAddr; a == nil || *a != "203.0.113.7" {
			t.Errorf("client address %v", a)
		}
		if evs[3].ClientAddr != nil {
			t.Errorf("address without one in the context: %v", *evs[3].ClientAddr)
		}
		tr := f.trail(t)
		for _, secret := range []string{"hunter2", "Tr0ub4dor", "whatever", pw, cookie} {
			if strings.Contains(tr, secret) {
				t.Errorf("trail contains %q:\n%s", secret, tr)
			}
		}
		if c := f.counts(t); c["password/failure"] != 4 || c["password/success"] != 1 || c["signin/success"] != 1 || len(c) != 3 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsInactive: a correct password of a disabled user, or of one awaiting approval,
// is a failure for the trail and the counts.
func TestSignInEventsInactive(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("approved_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Login(ctx, "", "alice", pw, "", requester, ""); !errors.Is(err, ErrAwaitingApproval) {
			t.Fatal(err)
		}
		if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("enabled", false).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Login(ctx, "", "alice", pw, "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		evs := f.signins(t)
		if len(evs) != 2 {
			t.Fatalf("%d events", len(evs))
		}
		wantEvent(t, evs[0], "signin.failure", "anonymous", &f.alice, `{"reason":"awaiting_approval","step":"password"}`)
		wantEvent(t, evs[1], "signin.failure", "anonymous", &f.alice, `{"reason":"inactive","step":"password"}`)
		if c := f.counts(t); c["password/failure"] != 2 || len(c) != 1 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsThrottled: every refusal is counted, the first of the episode recorded.
func TestSignInEventsThrottled(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		for range 5 {
			_, _ = f.s.Login(req, "", "alice", "wrong", "", requester, "")
		}
		var th *ThrottledError
		for i := range 10 {
			if _, err := f.s.Login(req, "", "alice", pw, "", requester, ""); !errors.As(err, &th) {
				t.Fatalf("refusal %d: %v", i, err)
			}
		}
		var throttled []directory.AuditEvent
		for _, e := range f.signins(t) {
			if e.Action == "signin.throttled" {
				throttled = append(throttled, e)
			}
		}
		if len(throttled) != 1 {
			t.Fatalf("%d signin.throttled events", len(throttled))
		}
		wantEvent(t, throttled[0], "signin.throttled", "anonymous", &f.alice, `{"by":"account","retry_after":1,"step":"password"}`)
		if c := f.counts(t); c["password/failure"] != 5 || c["password/throttled"] != 10 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsSecondFactor: a wrong code at the second-factor step, then the right one.
func TestSignInEventsSecondFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		seed, codes := f.enrolTOTP(t, f.current(t))
		*f.clock = f.clock.Add(30 * time.Second)
		f.counting()
		o, err := f.s.Login(ctx, "", "alice", pw, "", requester, "")
		if err != nil || o.Flow == "" {
			t.Fatal(o, err)
		}
		wrong := "999999"
		if f.code(seed, 0) == wrong {
			wrong = "999998"
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: wrong}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Fatal(err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: "nope"}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Fatal(err)
		}
		if out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, ""); err != nil || out.Cookie == "" {
			t.Fatal(out, err)
		}
		evs := f.signins(t)
		evs = evs[len(evs)-3:]
		wantEvent(t, evs[0], "signin.failure", "anonymous", &f.alice, `{"factor":"totp","step":"second_factor"}`)
		wantEvent(t, evs[1], "signin.failure", "anonymous", &f.alice, `{"factor":"recovery","step":"second_factor"}`)
		wantEvent(t, evs[2], "signin.success", "alice", &f.alice, `{"amr":"pwd otp mfa","app":"profile","factors":"password totp"}`)
		tr := f.trail(t)
		for _, secret := range []string{wrong, codes[0], f.code(seed, 0)} {
			if strings.Contains(tr, secret) {
				t.Errorf("trail contains %q", secret)
			}
		}
		if c := f.counts(t); c["password/success"] != 1 || c["second_factor/failure"] != 2 || c["second_factor/success"] != 1 || c["signin/success"] != 1 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsCode: input refused before the throttle records nothing; a wrong code is a
// failure with the step code; each send is recorded with its purpose; the right code continues.
func TestSignInEventsCode(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		f.counting()
		out, err := f.s.Login(ctx, "", "alice", pw, "/profile/", requester, "")
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		code := f.lastCode(t)
		before := len(f.signins(t))
		for range 20 {
			if _, _, err := f.s.EnterCode(ctx, out.Flow, "  ", requester, ""); !errors.Is(err, ErrWrongCode) {
				t.Fatal(err)
			}
		}
		if _, _, err := f.s.EnterCode(ctx, "forged", "123456", requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Fatal(err)
		}
		if n := len(f.signins(t)); n != before {
			t.Errorf("%d events for input refused before the throttle", n-before)
		}
		if c := f.counts(t); c["code/failure"] != 0 || c["code/throttled"] != 0 {
			t.Errorf("counts %v", c)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, wrongCode(code), requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Fatal(err)
		}
		if done, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); err != nil || done.Cookie == "" {
			t.Fatal(done, err)
		}
		evs := f.signins(t)
		evs = evs[len(evs)-3:]
		wantEvent(t, evs[0], "signin.code.send", "alice", &f.alice, `{"purpose":"confirm"}`)
		wantEvent(t, evs[1], "signin.failure", "anonymous", &f.alice, `{"step":"code"}`)
		wantEvent(t, evs[2], "signin.success", "alice", &f.alice, `{"amr":"pwd","app":"profile","factors":"password"}`)
		if strings.Contains(f.trail(t), code) {
			t.Error("trail contains the code")
		}
		if c := f.counts(t); c["code/failure"] != 1 || c["code/success"] != 1 || c["signin/success"] != 1 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsPasskey: a passkey answer that does not work, naming nobody.
func TestSignInEventsPasskey(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		f.passkeySignIn(t, true)
		opts, err := f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.PasskeyLogin(req, "", opts.State, []byte(`{"id":"x"}`), "", requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Fatal(err)
		}
		evs := f.signins(t)
		if len(evs) != 1 {
			t.Fatalf("%d events", len(evs))
		}
		wantEvent(t, evs[0], "signin.failure", "anonymous", nil, `{"step":"passkey"}`)
		if c := f.counts(t); c["passkey/failure"] != 1 {
			t.Errorf("counts %v", c)
		}
	})
}

// TestSignInEventsForgot: a self-service reset request is recorded in the background job,
// with the request's address, for known and unknown names, and answered the same.
func TestSignInEventsForgot(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		forgot := func(name string, cl Requester) error {
			out, err := f.s.StartSignIn(req, name, "", cl)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.s.Forgot(req, out.Flow, "", cl)
			return err
		}
		errKnown := forgot("alice", requester)
		errUnknown := forgot("hunter2", Requester{Addr: netip.MustParseAddr("198.51.100.30")})
		if errKnown != nil || errUnknown != nil {
			t.Fatal(errKnown, errUnknown)
		}
		evs := f.signins(t)
		if len(evs) != 3 {
			t.Fatalf("%d events", len(evs))
		}
		wantEvent(t, evs[0], "user.password.reset.request", "anonymous", &f.alice, `{"via":"forgot"}`)
		wantEvent(t, evs[1], "signin.code.send", "anonymous", &f.alice, `{"purpose":"sign-in"}`)
		wantEvent(t, evs[2], "user.password.reset.request", "anonymous", nil, `{"via":"forgot"}`)
		for _, e := range evs {
			if e.ClientAddr == nil || *e.ClientAddr != "203.0.113.7" {
				t.Errorf("client address %v", e.ClientAddr)
			}
		}
		if strings.Contains(f.trail(t), "hunter2") {
			t.Error("trail contains the unknown name")
		}
		if c := f.counts(t); c["password_reset/requested"] != 2 {
			t.Errorf("counts %v", c)
		}
		// A refused request targets the user the name resolves to.
		var th *ThrottledError
		for i := 0; !errors.As(forgot("alice", addrN(50)), &th); i++ {
			if i == 10 {
				t.Fatal("never throttled")
			}
		}
		evs = f.signins(t)
		wantEvent(t, evs[len(evs)-1], "signin.throttled", "anonymous", &f.alice, `{"by":"address","retry_after":1,"step":"password_reset"}`)
	})
}

// TestSignInEventNotRecorded: an audit insert that fails changes neither the answer nor the
// count; it is logged.
func TestSignInEventNotRecorded(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		boom := errors.New("audit insert failed")
		err := f.gdb.Callback().Create().Before("gorm:create").Register("test:fail_audit", func(tx *gorm.DB) {
			if tx.Statement.Table == "audit_events" {
				_ = tx.AddError(boom)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Login(ctx, "", "alice", "wrong", "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Fatalf("answer changed: %v", err)
		}
		if !strings.Contains(f.log.String(), `msg="audit event not recorded" action=signin.failure step=password`) {
			t.Errorf("not logged:\n%s", f.log)
		}
		if c := f.counts(t); c["password/failure"] != 1 {
			t.Errorf("counts %v", c)
		}
	})
}
