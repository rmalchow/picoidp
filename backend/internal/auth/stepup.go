package auth

import (
	"context"
	"strings"
	"unicode/utf8"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Step-up (passkey-matrix design.md Decision 8): a session holding the password that falls
// short of what a return target demands is topped up with the missing factor, inside the session
// it is, on /login/mfa, instead of a sign-in from scratch.

const stepUpPurpose = "passkey-stepup"

// Demand is what a return target demands of a session: what its governing sign-in policy
// demands and, when MFA (an authorization request with acr_values=mfa), a second factor.
type Demand struct {
	Policy directory.SignInPolicy
	MFA    bool
}

// Met reports whether the session meets d.
func (d Demand) Met(sess Session) bool { return Meets(sess.AMR, sess.Passkeys, d.Policy, d.MFA) }

// TwoFactors reports whether d demands a second factor: by its policy (Require MFA or Require
// passkey) or by the request (acr_values=mfa).
func (d Demand) TwoFactors() bool { return d.MFA || d.Policy.MFA() }

// DemandOf gives the demand of the return target ret for the passwordless sign-in
// (passkey-signin-mfa design.md Decision 1): the governing policy and acr_values=mfa; for a
// target no policy governs (My profile, no return), the default's passkey uses with nothing
// required, so that only the first factor counts. web provides it.
type DemandOf func(ctx context.Context, ret string) (Demand, error)

// StepUpFactors describes the step-up of cur to d for the second-factor page: the factors of cur's
// user that would meet d, with fresh passkey options bound to cur's session.
func (s *Service) StepUpFactors(ctx context.Context, cur *Current, d Demand) (Pending, error) {
	out, err := s.factors(ctx, cur.User, d.Policy, d.Policy.RequirePasskey, stepUpPurpose, assertState{Session: cur.Session.ID})
	out.PasskeyOnly = d.Policy.RequirePasskey
	return out, err
}

// StepUp tops up cur, whose cookie is cookie, with the factor f to meet d. A correct factor
// replaces the session by a new one of the same user with the old authentication time, the
// methods and passkey kinds of both, and returns its cookie; the old session's sign-ins move to
// it as on any sign-in in the same browser. A wrong factor is ErrWrongCode and changes nothing; a
// session without the password cannot step up (ErrPendingInvalid); a throttled attempt is a
// *ThrottledError. Throttled, counted and audited as the second-factor step.
func (s *Service) StepUp(ctx context.Context, cur *Current, cookie string, d Demand, f Factor, requester Requester) (string, error) {
	if !HasPassword(cur.Session.AMR) {
		return "", ErrPendingInvalid
	}
	u := cur.User
	acct, addr := "", AddrKey(requester.Addr)
	if f.Method != MethodPasskey {
		acct = "mfa:" + u.ID.String()
	}
	if err := s.admit(ctx, stepSecondFactor, acct, addr, userOf(u)); err != nil {
		return "", err
	}
	wrong := func() (string, error) {
		s.failed(ctx, stepSecondFactor, &u, map[string]any{"factor": factorName(f.Method)})
		return "", ErrWrongCode
	}
	if d.Policy.RequirePasskey && f.Method != MethodPasskey {
		return wrong() // refused before any code is checked: no recovery code is used up
	}
	if f.Method != MethodPasskey && utf8.RuneCountInString(f.Code) > maxCode {
		return wrong()
	}
	var (
		ok     bool
		err    error
		method string
		kinds  = directory.ParseKinds(cur.Session.Passkeys)
	)
	gdb := s.db.WithContext(ctx)
	switch f.Method {
	case MethodTOTP:
		ok, err = s.checkTOTP(gdb, u.ID, f.Code)
		method = "otp"
	case MethodRecovery:
		ok, err = s.useRecoveryCode(gdb, u.ID, f.Code)
		method = "otp"
	case MethodPasskey:
		var kind directory.PasskeyKind
		kind, ok, err = s.checkPasskey(ctx, u, stepUpPurpose, assertState{Session: cur.Session.ID}, f.State, f.Credential, d.Policy)
		method, kinds = "hwk", append(kinds, kind)
	}
	if err != nil {
		return "", err
	}
	if !ok {
		return wrong()
	}
	s.throttle.Succeeded(acct, addr)
	s.count(stepSecondFactor, "success")
	m := methods{AMR: unionMethods(cur.Session.AMR, method, "mfa"), Passkeys: directory.FormatKinds(kinds...), StepUp: true}
	return s.completeLogin(ctx, u, nil, m, cur.Session.AuthTime, requester, cookie)
}

// unionMethods is the methods of amr and more, each once, in the order pwd otp hwk mfa.
func unionMethods(amr string, more ...string) string {
	all := " " + amr + " " + strings.Join(more, " ") + " "
	var out []string
	for _, m := range []string{"pwd", "otp", "hwk", "mfa"} {
		if strings.Contains(all, " "+m+" ") {
			out = append(out, m)
		}
	}
	return strings.Join(out, " ")
}
