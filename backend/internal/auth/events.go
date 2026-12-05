package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Sign-in events (sign-in-statistics design.md Decisions 2, 4, 5): every outcome of a sign-in
// step is counted (s.Stats) and, but for repeated throttle refusals, recorded in the audit trail.
// A completed sign-in is recorded in the session's transaction (completeLogin); every other event
// is best-effort, in its own transaction: one that cannot be written is logged, never answered.

// Steps, the statistics' metrics and the events' detail "step".
const (
	stepPassword       = "password"
	stepPasskey        = "passkey"
	stepSecondFactor   = "second_factor"
	stepEmailCode      = "email_code"
	stepPasswordReset  = "password_reset"
	stepSignUp         = "signup"
	stepSignUpConfirm  = "signup_confirm"
	stepPasswordChange = "password_change"
)

// count adds one event of step and outcome to the statistics.
func (s *Service) count(step, outcome string) { s.Stats.Add(step, outcome) }

// event records action best-effort, targeting u (none when nil).
func (s *Service) event(ctx context.Context, actor directory.Actor, action string, u *directory.User, detail map[string]any) {
	target, kind := uuid.Nil, ""
	if u != nil && u.ID != uuid.Nil {
		target, kind = u.ID, directory.KindUser
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.dir.Record(tx, actor, action, target, kind, nil, detail)
	})
	if err != nil {
		s.log.ErrorContext(ctx, "audit event not recorded", "action", action, "step", detail["step"], "error", err)
	}
}

// failed counts a failed check of step and records signin.failure. detail holds the step and
// may hold the reason or factor; never input.
func (s *Service) failed(ctx context.Context, step string, u *directory.User, detail map[string]any) {
	s.count(step, "failure")
	d := map[string]any{"step": step}
	for k, v := range detail {
		d[k] = v
	}
	s.event(ctx, directory.Anonymous, "signin.failure", u, d)
}

// admit asks the throttle about acct and addr for step. A refusal is counted and returned as a
// *ThrottledError; the first of an episode is recorded as signin.throttled, targeting the user
// subject names (asked only then; nil for none). The actor is the user for a password change,
// whose caller is signed in, and anonymous otherwise.
func (s *Service) admit(ctx context.Context, step, acct, addr string, subject func() *directory.User) error {
	wait, first, byAccount := s.throttle.Attempt(acct, addr, s.now())
	if wait <= 0 {
		return nil
	}
	s.count(step, "throttled")
	if first {
		var u *directory.User
		if subject != nil {
			u = subject()
		}
		by := "address"
		if byAccount {
			by = "account"
		}
		actor := directory.Anonymous
		if step == stepPasswordChange && u != nil {
			actor = actorOf(*u)
		}
		s.event(ctx, actor, "signin.throttled", u,
			map[string]any{"step": step, "by": by, "retry_after": int64((wait + time.Second - 1) / time.Second)})
	}
	return &ThrottledError{wait}
}

// userOf returns a subject for admit that is u.
func userOf(u directory.User) func() *directory.User { return func() *directory.User { return &u } }

// factorName is a second-factor method for an event's detail; anything else is "other", so that
// no input reaches the trail.
func factorName(m string) string {
	switch m {
	case MethodTOTP, MethodRecovery, MethodPasskey:
		return m
	}
	return "other"
}
