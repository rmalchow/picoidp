package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// PendingTTL is how long a pending sign-in waits for its second factor.
const PendingTTL = 5 * time.Minute

const pendingPurpose = "mfa-pending"

// pendingState is the content of the sealed pending sign-in (design.md Decision 3).
type pendingState struct {
	User   uuid.UUID `json:"user"`
	FP     []byte    `json:"fp"` // SHA-256 of the password hash that was verified
	Return string    `json:"return"`
	// Passkey: only a passkey completes it (the return target's sign-in policy requires one).
	Passkey bool `json:"passkey,omitempty"`
}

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

// Pending is an open pending sign-in: its return target and the factors it accepts, which are
// the factors its user has, or only their passkeys when PasskeyOnly.
type Pending struct {
	Return      string
	TOTP        bool
	Recovery    bool
	Passkey     *PasskeyOptions // nil without passkeys
	PasskeyOnly bool
}

// openPending opens a pending sign-in and checks that its user is still active and their
// password unchanged.
func (s *Service) openPending(ctx context.Context, token string) (pendingState, directory.User, error) {
	var p pendingState
	if token == "" || s.cfg.Keys.Open(pendingPurpose, token, &p) != nil || len(p.FP) != sha256.Size {
		return p, directory.User{}, ErrPendingInvalid
	}
	u, err := s.dir.User(ctx, p.User)
	if errors.Is(err, directory.ErrNotFound) {
		return p, u, ErrPendingInvalid
	} else if err != nil {
		return p, u, err
	}
	if !u.Active(s.now()) {
		return p, u, ErrPendingInvalid
	}
	h, err := storedHash(s.db.WithContext(ctx), u.ID)
	if err != nil {
		return p, u, err
	}
	if fp := sha256.Sum256([]byte(h)); string(fp[:]) != string(p.FP) {
		return p, u, ErrPendingInvalid
	}
	return p, u, nil
}

// PendingSignIn describes a pending sign-in for the second-factor page, with fresh passkey
// options when the user has passkeys.
func (s *Service) PendingSignIn(ctx context.Context, token string) (Pending, error) {
	p, u, err := s.openPending(ctx, token)
	if err != nil {
		return Pending{}, err
	}
	out := Pending{Return: p.Return, PasskeyOnly: p.Passkey}
	gdb := s.db.WithContext(ctx)
	if !p.Passkey {
		var n int64
		if err := gdb.Model(&totpSecret{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
			return out, err
		}
		out.TOTP = n > 0
		left, err := s.RecoveryCodesLeft(ctx, u.ID)
		if err != nil {
			return out, err
		}
		out.Recovery = left > 0
	}
	w, err := s.waUserOf(gdb, u)
	if err != nil {
		return out, err
	}
	if len(w.creds) > 0 {
		v, _ := s.level.verification(ceremonySecondFactor) // always offered: an answer with UV reaches 1
		opts, data, err := s.wa.BeginLogin(w, webauthn.WithUserVerification(v))
		if err != nil {
			return out, err
		}
		po, err := s.sealAssertion("passkey-mfa", u.ID, opts, data)
		if err != nil {
			return out, err
		}
		out.Passkey = &po
	}
	return out, nil
}

// Input maxima of the second-factor and verification steps (request-limits design Decision 4):
// a TOTP or email code is 6 digits and a recovery code 10 characters, typed with any spacing;
// the worst passkey answer is about 5 KB of JSON. Longer input is a wrong answer, counted, and
// never compared, hashed or parsed.
const (
	maxCode       = 32
	maxCredential = 16 << 10
)

// SecondFactor completes a pending sign-in with f. It returns the outcome (a new session's
// cookie, or the pending verification of a user whose email is not verified) and the return
// target. A wrong factor is ErrWrongCode; a pending sign-in that is no longer valid is
// ErrPendingInvalid; a throttled attempt is a *ThrottledError.
func (s *Service) SecondFactor(ctx context.Context, pending string, f Factor, client Client, prevCookie string) (out Outcome, ret string, err error) {
	p, u, err := s.openPending(ctx, pending)
	if err != nil {
		return Outcome{}, "", err
	}
	acct, addr := "", AddrKey(client.Addr)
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
	if p.Passkey && f.Method != MethodPasskey {
		// Refused before any code is checked, so no recovery code is used up; the attempt
		// counts as a wrong one.
		return wrong()
	}
	if f.Method != MethodPasskey && utf8.RuneCountInString(f.Code) > maxCode {
		return wrong() // counted; no secret read, no recovery code looked up
	}
	var ok bool
	var amr string
	gdb := s.db.WithContext(ctx)
	switch f.Method {
	case MethodTOTP:
		ok, err = s.checkTOTP(gdb, u.ID, f.Code)
		amr = "pwd otp mfa"
	case MethodRecovery:
		ok, err = s.useRecoveryCode(gdb, u.ID, f.Code)
		amr = "pwd otp mfa"
	case MethodPasskey:
		ok, err = s.checkPasskey(ctx, u, f.State, f.Credential)
		amr = "pwd hwk mfa"
	}
	if err != nil {
		return Outcome{}, "", err
	}
	if !ok {
		return wrong()
	}
	s.throttle.Succeeded(acct, addr)
	s.count(stepSecondFactor, "success")
	fp := [32]byte(p.FP)
	out, err = s.finish(ctx, u, &fp, amr, p.Return, client, prevCookie)
	if errors.Is(err, ErrBadCredentials) {
		return Outcome{}, "", ErrPendingInvalid
	}
	return out, p.Return, err
}
