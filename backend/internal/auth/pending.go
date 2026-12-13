package auth

import (
	"context"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Second-factor methods at the second-factor step.
const (
	MethodTOTP     = "totp"
	MethodRecovery = "recovery"
	MethodPasskey  = "passkey"
)

// Factor is one answer at the second-factor step: a code for totp and recovery, the passkey
// state and the browser's answer for passkey.
type Factor struct {
	Method     string
	Code       string
	State      string
	Credential []byte
}

// Pending is an open pending sign-in, or a step-up: its return target and the factors it
// accepts (offered). PasskeyOnly: it offers the user's passkeys but not the TOTP secret they hold,
// which does not count there.
type Pending struct {
	Return      string
	Name        string // the name the page's chip shows (flowState.shown)
	Locked      bool   // an enrolment link of a signed-in user: the chip is "Cancel", to the return target
	TOTP        bool
	Recovery    bool
	Passkey     *PasskeyOptions // nil without a passkey to offer
	PasskeyOnly bool
}

// None reports a step that offers no factor.
func (p Pending) None() bool { return !p.TOTP && !p.Recovery && p.Passkey == nil }

// OnlyPasskey reports a step that offers a passkey and nothing else.
func (p Pending) OnlyPasskey() bool { return !p.TOTP && !p.Recovery && p.Passkey != nil }

// PendingSignIn describes the held-factor step of a flow for /login/mfa, with fresh passkey
// options for the user's passkeys.
func (s *Service) PendingSignIn(ctx context.Context, flow string) (Pending, error) {
	st, u, err := s.openFlow(ctx, flow, flowHeld)
	if err != nil {
		return Pending{}, err
	}
	req, _, err := s.requirement(ctx, st.R)
	if err != nil {
		return Pending{}, err
	}
	o, err := s.held(ctx, u.ID, req, false)
	if err != nil {
		return Pending{}, err
	}
	out, err := s.factors(ctx, u, o, "passkey-mfa", assertState{User: u.ID})
	out.Return, out.Name, out.Locked = st.R, st.shown(u), st.X != uuid.Nil
	return out, err
}

// offer is what a held-factor step or a step-up accepts.
type offer struct {
	TOTP, Recovery, Passkey bool
	passkeyOnly             bool                                 // passkeys only, though the user holds a TOTP secret
	uv                      protocol.UserVerificationRequirement // asked of the passkeys
}

func (o offer) accepts(method string) bool {
	switch method {
	case MethodTOTP:
		return o.TOTP
	case MethodRecovery:
		return o.Recovery
	case MethodPasskey:
		return o.Passkey
	}
	return false
}

// held is what the user's held-factor step accepts under the return target's requirement req
// (sign-in-requirement design.md Decision 7): the factors the user holds of req's methods, or,
// when they hold none of those, every factor they hold; recovery codes while any remain; passkeys
// asked with user verification discouraged, or preferred where req asks it. A step-up (enabledOnly) accepts only factors that count:
// those of req's methods, recovery codes while totp is among them, passkeys asked with user
// verification required where req asks it.
func (s *Service) held(ctx context.Context, userID uuid.UUID, req directory.Requirement, enabledOnly bool) (offer, error) {
	gdb := s.db.WithContext(ctx)
	var n int64
	if err := gdb.Model(&totpSecret{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		return offer{}, err
	}
	keys, err := HasPasskey(gdb, userID)
	if err != nil {
		return offer{}, err
	}
	left, err := s.RecoveryCodesLeft(ctx, userID)
	if err != nil {
		return offer{}, err
	}
	totp, passkey := n > 0 && req.Has(directory.MethodTOTP), keys && req.Has(directory.MethodPasskey)
	o := offer{TOTP: totp, Passkey: passkey, Recovery: left > 0 && (req.Has(directory.MethodTOTP) || !enabledOnly), uv: uvSecondFactor}
	if !enabledOnly && !totp && !passkey {
		o.TOTP, o.Passkey = n > 0, keys
	}
	if !enabledOnly && req.UV {
		o.uv = uvSecondFactorAsked
	}
	if enabledOnly {
		o.uv = uvStepUp
		if req.UV {
			o.uv = protocol.VerificationRequired
		}
	}
	o.passkeyOnly = o.Passkey && !o.TOTP && n > 0
	return o, nil
}

// factors are the factors of o for a step, with passkey options for every passkey of u, sealed
// under purpose with bind.
func (s *Service) factors(ctx context.Context, u directory.User, o offer, purpose string, bind assertState) (Pending, error) {
	out := Pending{TOTP: o.TOTP, Recovery: o.Recovery, PasskeyOnly: o.passkeyOnly}
	if !o.Passkey {
		return out, nil
	}
	po, err := s.secondFactorOptions(ctx, u, purpose, bind, o.uv)
	out.Passkey = po
	return out, err
}

// Input maxima of the second-factor and verification steps (request-limits design Decision 4):
// a TOTP code is 6 digits, a mail code 9 characters (xxxx-xxxx), and a recovery code 10 characters, typed with any spacing;
// the worst passkey answer is about 5 KB of JSON. Longer input is a wrong answer, counted, and
// never compared, hashed or parsed.
const (
	maxCode       = 32
	maxCredential = 16 << 10
)

// SecondFactor completes the held-factor step of a flow with f, one of the factors the step
// offers (held). After a password, the flow continues as finish decides (a confirm code, an
// enrolment, or the session); after a sign-in code, at the new password. The factor's kind joins
// the flow's: totp, recovery or passkey. It returns the outcome and the return target. A wrong factor is ErrWrongCode; a
// flow that is no longer valid is ErrPendingInvalid; a throttled attempt is a *ThrottledError.
func (s *Service) SecondFactor(ctx context.Context, flow string, f Factor, requester Requester, prevCookie string) (out Outcome, ret string, err error) {
	st, u, err := s.openFlow(ctx, flow, flowHeld)
	if err != nil {
		return Outcome{}, "", err
	}
	acct, addr := "", AddrKey(requester.Addr)
	if f.Method != MethodPasskey {
		acct = "mfa:" + u.ID.String()
	}
	if err := s.admit(ctx, stepSecondFactor, acct, addr, userOf(u)); err != nil {
		return Outcome{}, "", err
	}
	wrong := func() (Outcome, string, error) {
		s.failed(ctx, stepSecondFactor, &u, map[string]any{"factor": factorName(f.Method)})
		return Outcome{}, "", ErrWrongCode
	}
	if f.Method != MethodPasskey && utf8.RuneCountInString(f.Code) > maxCode {
		// Counted; no secret read, no recovery code looked up, not even what u holds.
		return wrong()
	}
	req, _, err := s.requirement(ctx, st.R)
	if err != nil {
		return Outcome{}, "", err
	}
	o, err := s.held(ctx, u.ID, req, false)
	if err != nil {
		return Outcome{}, "", err
	}
	if !o.accepts(f.Method) {
		// Refused before any code is checked, so no recovery code is used up; the attempt
		// counts as a wrong one.
		return wrong()
	}
	var ok bool
	method, kind, uvKind := "otp", directory.FactorTOTP, ""
	gdb := s.db.WithContext(ctx)
	switch f.Method {
	case MethodTOTP:
		ok, err = s.checkTOTP(gdb, u.ID, f.Code)
	case MethodRecovery:
		ok, err = s.useRecoveryCode(gdb, u.ID, f.Code)
		kind = directory.FactorRecovery
	case MethodPasskey:
		var pk directory.PasskeyKind
		pk, ok, err = s.checkPasskey(ctx, u, "passkey-mfa", assertState{User: u.ID}, f.State, f.Credential)
		method, kind, st.W = "hwk", directory.FactorPasskey, pk.String()
		if verified(pk) {
			uvKind = directory.FactorPasskeyUV
		}
	default:
		return wrong()
	}
	if err != nil {
		return Outcome{}, "", err
	}
	if !ok {
		return wrong()
	}
	s.throttle.Succeeded(acct, addr)
	s.count(stepSecondFactor, "success")
	st.A, st.L, st.T = unionMethods("pwd", method, "mfa"), string(directory.Factors(st.L).With(kind, uvKind)), s.ts().UnixMicro()
	st.Y = f.Method == MethodRecovery
	if !st.Y || st.C {
		// A recovery code proves the user only together with a mail code in the same flow: the
		// confirm code that follows it (EnterCode), or the sign-in code before it.
		st.H = st.T
	}
	if st.V == viaCode {
		if out, done, err := s.unavailableBeforePassword(ctx, u, st); done || err != nil {
			return out, st.R, err
		}
		st.K = flowNewPassword
		tok, err := s.sealFlow(st)
		return Outcome{Flow: tok, Next: NextNewPassword}, st.R, err
	}
	out, err = s.finish(ctx, u, st, requester, prevCookie)
	return out, st.R, err
}
