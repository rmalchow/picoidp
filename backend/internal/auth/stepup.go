package auth

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Step-up (passkey-matrix design.md Decision 8): a session holding the password that falls
// short of what a return target demands is topped up with the missing factor, inside the session
// it is, on /login/mfa, instead of a sign-in from scratch.

const stepUpPurpose = "passkey-stepup"

// StepUpFactors describes the step-up of cur for the return target ret on the second-factor page:
// the factors of cur's user that count for ret's requirement, with fresh passkey options bound to
// cur's session.
func (s *Service) StepUpFactors(ctx context.Context, cur *Current, ret string) (Pending, error) {
	req, _, err := s.requirement(ctx, ret)
	if err != nil {
		return Pending{}, err
	}
	o, err := s.held(ctx, cur.User.ID, req, true)
	if err != nil {
		return Pending{}, err
	}
	return s.factors(ctx, cur.User, o, stepUpPurpose, assertState{Session: cur.Session.ID})
}

// StepUp tops up cur, the browser's session for the application of the return target ret, whose
// cookie is cookie, with the factor f, one that counts for ret's requirement. A correct factor
// updates the session in place (per-app-sign-ins design.md Decision 4): same id, so its sign-ins
// stay, the old authentication time, the methods and factor kinds of both; the browser gets a new
// token, as on a sign-in, which is returned. A wrong
// factor, or one that does not count, is ErrWrongCode and changes nothing; a throttled attempt is
// a *ThrottledError. Throttled, counted and audited as the second-factor step. Only a session
// holding the password steps up.
func (s *Service) StepUp(ctx context.Context, cur *Current, cookie, ret string, f Factor, requester Requester) (string, error) {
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
	req, _, err := s.requirement(ctx, ret)
	if err != nil {
		return "", err
	}
	o, err := s.held(ctx, u.ID, req, true)
	if err != nil {
		return "", err
	}
	if !o.accepts(f.Method) || !cur.Session.Factors.Has(directory.FactorPassword) {
		return wrong() // refused before any code is checked: no recovery code is used up
	}
	if f.Method != MethodPasskey && utf8.RuneCountInString(f.Code) > maxCode {
		return wrong()
	}
	var (
		ok     bool
		method string
		kinds  string
		kind   = directory.FactorTOTP
		uvKind string
	)
	gdb := s.db.WithContext(ctx)
	switch f.Method {
	case MethodTOTP:
		ok, err = s.checkTOTP(gdb, u.ID, f.Code)
		method = "otp"
	case MethodRecovery:
		ok, err = s.useRecoveryCode(gdb, u.ID, f.Code)
		method, kind = "otp", directory.FactorRecovery
	case MethodPasskey:
		var pk directory.PasskeyKind
		pk, ok, err = s.checkPasskey(ctx, u, stepUpPurpose, assertState{Session: cur.Session.ID}, f.State, f.Credential)
		method, kinds, kind = "hwk", pk.String(), directory.FactorPasskey
		if ok && verified(pk) {
			uvKind = directory.FactorPasskeyUV
		}
	}
	if err != nil {
		return "", err
	}
	if !ok {
		return wrong()
	}
	s.throttle.Succeeded(acct, addr)
	s.count(stepSecondFactor, "success")
	m := methods{AMR: unionMethods(cur.Session.AMR, method, "mfa"), Passkeys: kinds, Factors: cur.Session.Factors.With(kind, uvKind), StepUp: true, ProvedAt: s.ts()}
	// What the step-up gained reaches the browser's remembered sign-in of the same user
	// (remember-me design.md Decision 10); the proof time stays with this application.
	gained := methods{AMR: unionMethods(method, "mfa"), Factors: directory.Factors("").With(kind, uvKind)}
	if f.Method == MethodRecovery {
		// A recovery code alone proves nothing (it needs a confirm code, which the step-up does
		// not ask): the session keeps the proof it had.
		m.ProvedAt = time.Time{}
		if p := cur.Session.ProvedAt; p != nil {
			m.ProvedAt = *p
		}
	}
	in, err := s.completeLogin(ctx, u, "", m, cur.Session.AuthTime, ret, requester, cookie, nil, rememberOpts{upgrade: &gained})
	return in.Cookie, err
}

// unionMethods is the methods of amr and more, each once, in the order pwd otp hwk mail mfa.
func unionMethods(amr string, more ...string) string {
	all := " " + amr + " " + strings.Join(more, " ") + " "
	var out []string
	for _, m := range []string{"pwd", "otp", "hwk", "mail", "mfa"} {
		if strings.Contains(all, " "+m+" ") {
			out = append(out, m)
		}
	}
	return strings.Join(out, " ")
}
