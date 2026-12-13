package auth

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// My profile's own proof and enrolment (profile-factors design.md): "Confirm it's you" happens in
// the app, against the session as it is, and the app adds an authenticator app or a passkey after
// such a proof. The proof is a held second factor (TOTP code or passkey); a user holding none
// proves a confirm code mailed to their address instead. A proof sets the session's proved_at,
// nothing else: no new token, no new authentication methods. Any recent proof counts, the
// sign-in's included: a password sign-in of a user holding no second factor is one (admin-session
// design.md Decision 2), so that a user who just signed in adds a first factor without a mailed code.

const proofPurpose = "passkey-proof"

// profileReturn is the return target whose requirement My profile's enrolment follows.
const profileReturn = "/profile/"

// ProofPasskeyOptions are request options for cur's user's passkeys, bound to cur's session; nil
// when the user has none.
func (s *Service) ProofPasskeyOptions(ctx context.Context, cur *Current) (*PasskeyOptions, error) {
	return s.secondFactorOptions(ctx, cur.User, proofPurpose, assertState{Session: cur.Session.ID}, uvStepUp)
}

// SendProofCode mails cur's user a confirm code for cur's session, in the background, within the
// confirm code's send limits. A user holding a second factor proves that instead
// (ErrHasSecondFactor).
func (s *Service) SendProofCode(ctx context.Context, cur *Current, requester Requester) error {
	has, err := HasSecondFactor(s.db.WithContext(ctx), cur.User.ID)
	if err != nil {
		return err
	}
	if has {
		return ErrHasSecondFactor
	}
	s.goSendCode(ctx, cur.User, cur.Session.ID, PurposeConfirm, requester)
	return nil
}

// Prove checks f, a factor of cur's user, and records it as the proof of cur's session: a TOTP
// code or a passkey of the user's, or (method "mail", only for a user holding no second factor) the
// confirm code SendProofCode mailed for this session. A recovery code is no proof here. It returns
// until when the proof lets the session remove or add and, for the mailed code, the sealed mail
// proof that adding a first second factor needs (profile-first-factor-mail). A wrong factor is
// ErrWrongCode; a throttled attempt a *ThrottledError: throttled, counted and audited as the
// second-factor step (the mail code as the code step).
func (s *Service) Prove(ctx context.Context, cur *Current, f Factor, requester Requester) (until time.Time, mailProof string, err error) {
	u := cur.User
	gdb := s.db.WithContext(ctx)
	var ok bool
	switch f.Method {
	case MethodMail:
		has, err := HasSecondFactor(gdb, u.ID)
		if err != nil {
			return time.Time{}, "", err
		}
		if has {
			return time.Time{}, "", ErrHasSecondFactor
		}
		st := flowState{F: cur.Session.ID, U: u.ID, N: padName(u.Username)}
		if _, err := s.checkCode(ctx, st, PurposeConfirm, f.Code, requester); err != nil {
			if errors.Is(err, ErrPendingInvalid) {
				err = ErrWrongCode
			}
			return time.Time{}, "", err
		}
		ok = true
	case MethodTOTP, MethodPasskey:
		acct, addr := "", AddrKey(requester.Addr)
		if f.Method == MethodTOTP {
			acct = "mfa:" + u.ID.String()
		}
		if err := s.admit(ctx, stepSecondFactor, acct, addr, userOf(u)); err != nil {
			return time.Time{}, "", err
		}
		if f.Method == MethodTOTP {
			if utf8.RuneCountInString(f.Code) <= maxCode {
				ok, err = s.checkTOTP(gdb, u.ID, f.Code)
			}
		} else {
			_, ok, err = s.checkPasskey(ctx, u, proofPurpose, assertState{Session: cur.Session.ID}, f.State, f.Credential)
		}
		if err != nil {
			return time.Time{}, "", err
		}
		if !ok {
			s.failed(ctx, stepSecondFactor, &u, map[string]any{"factor": factorName(f.Method)})
			return time.Time{}, "", ErrWrongCode
		}
		s.throttle.Succeeded(acct, addr)
		s.count(stepSecondFactor, "success")
	default:
		return time.Time{}, "", ErrWrongCode
	}
	now := db.UTC(s.ts())
	if err := gdb.Model(&Session{}).Where("id = ? AND user_id = ?", cur.Session.ID, u.ID).Update("proved_at", now).Error; err != nil {
		return time.Time{}, "", err
	}
	cur.Session.ProvedAt = &now
	if f.Method == MethodMail {
		if mailProof, err = s.cfg.Keys.Seal(mailProofPurpose, mailProofState{Session: cur.Session.ID, User: u.ID}, ProofWindow); err != nil {
			return time.Time{}, "", err
		}
	}
	return now.Add(ProofWindow), mailProof, nil
}

// MethodMail is a confirm code as My profile's proof of a user holding no second factor.
const MethodMail = "mail"

// mailProofPurpose seals what a mailed confirm code proved in My profile: that the session's user
// reads the account's mailbox, as of now. Adding a first second factor needs it, not merely a recent
// proof: a sign-in with a password alone is a recent proof, and a stolen password must not bind a
// factor that then locks the owner's mail recovery out (profile-first-factor-mail design.md).
const mailProofPurpose = "profile-mail-proof"

type mailProofState struct {
	Session uuid.UUID `json:"s"`
	User    uuid.UUID `json:"u"`
}

// profileAdd checks that cur may start adding a factor of method kind in My profile: a recent
// proof, for a user holding no second factor a mail proof of this session (mailProof, from Prove),
// and profileMethod. The set-up state it then seals is the capability the add needs.
func (s *Service) profileAdd(ctx context.Context, cur *Current, kind, mailProof string) (directory.Requirement, error) {
	if !s.Proved(cur) {
		return directory.Requirement{}, ErrProofRequired
	}
	has, err := HasSecondFactor(s.db.WithContext(ctx), cur.User.ID)
	if err != nil {
		return directory.Requirement{}, err
	}
	if !has {
		var p mailProofState
		if mailProof == "" || s.cfg.Keys.Open(mailProofPurpose, mailProof, &p) != nil || p.Session != cur.Session.ID || p.User != cur.User.ID {
			return directory.Requirement{}, ErrProofRequired
		}
	}
	return s.profileMethod(ctx, kind)
}

// profileMethod checks that kind is among the server's second_factor_methods and returns the
// requirement My profile follows.
func (s *Service) profileMethod(ctx context.Context, kind string) (directory.Requirement, error) {
	req, pol, err := s.requirement(ctx, profileReturn)
	if err != nil {
		return req, err
	}
	if !pol.Allows(kind) {
		return req, ErrMethodOff
	}
	return req, nil
}

// BeginProfileTOTP makes a new TOTP seed for cur's user, bound to cur's session; it stores nothing.
// A user who has an authenticator app removes it first (ErrTOTPExists). mailProof is Prove's, for
// a user holding no second factor.
func (s *Service) BeginProfileTOTP(ctx context.Context, cur *Current, mailProof string) (TOTPSetup, error) {
	if _, err := s.profileAdd(ctx, cur, KindTOTP, mailProof); err != nil {
		return TOTPSetup{}, err
	}
	if t, err := s.TOTPCreatedAt(ctx, cur.User.ID); err != nil {
		return TOTPSetup{}, err
	} else if t != nil {
		return TOTPSetup{}, ErrTOTPExists
	}
	return s.newTOTP(cur.User, totpState{Session: cur.Session.ID})
}

// Added is a factor added in My profile: the recovery codes when it was the user's first second
// factor, the passkey added, and whether to show the PIN hint.
type Added struct {
	Codes   []string
	Passkey Passkey
	PINHint bool
}

// AddProfileTOTP stores the seed of state, made by BeginProfileTOTP for cur's session within
// stateTTL, once code is right for it. A wrong code is ErrWrongCode, an expired set-up ErrInvalidState.
func (s *Service) AddProfileTOTP(ctx context.Context, cur *Current, state, code string) (Added, error) {
	if _, err := s.profileMethod(ctx, KindTOTP); err != nil {
		return Added{}, err
	}
	var ts totpState
	if err := s.cfg.Keys.Open("totp-enrol", state, &ts); err != nil || ts.Session != cur.Session.ID || ts.Flow != uuid.Nil || len(ts.Seed) != seedBytes {
		return Added{}, ErrInvalidState
	}
	step := matchStep(ts.Seed, code, s.now(), -1)
	if step < 0 {
		return Added{}, ErrWrongCode
	}
	u := cur.User
	var out Added
	err := s.profileAdded(ctx, cur, func(tx *gorm.DB) (bool, error) {
		var n int64
		if err := tx.Model(&totpSecret{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
			return false, err
		} else if n > 0 {
			return false, ErrTOTPExists
		}
		first, err := HasSecondFactor(tx, u.ID)
		if err != nil {
			return false, err
		}
		row := totpSecret{UserID: u.ID, Secret: s.cfg.Keys.Encrypt(kek.TOTPSeed, ts.Seed, totpAAD(u.ID)), LastStep: step, CreatedAt: s.ts()}
		if err := tx.Create(&row).Error; err != nil {
			return false, err
		}
		return !first, s.dir.Record(tx, actorOf(u), "user.mfa.totp.add", u.ID, directory.KindUser, nil, nil)
	}, &out)
	return out, err
}

// BeginProfilePasskey returns registration options for cur's user, bound to cur's session, with
// user verification required where My profile's requirement asks it.
func (s *Service) BeginProfilePasskey(ctx context.Context, cur *Current, mailProof string) (PasskeyCreation, error) {
	req, err := s.profileAdd(ctx, cur, KindPasskey, mailProof)
	if err != nil {
		return PasskeyCreation{}, err
	}
	uv := uvRegister
	if req.UV {
		uv = protocol.VerificationRequired
	}
	opts, state, err := s.beginRegistration(ctx, cur.User, registerState{Session: cur.Session.ID}, uv)
	if err != nil {
		return PasskeyCreation{}, err
	}
	b, err := json.Marshal(opts.Response)
	return PasskeyCreation{JSON: string(b), State: state}, err
}

// AddProfilePasskey verifies the browser's answer to state, made by BeginProfilePasskey for cur's
// session, and stores the passkey named name.
func (s *Service) AddProfilePasskey(ctx context.Context, cur *Current, name, state string, credential []byte) (Added, error) {
	req, err := s.profileMethod(ctx, KindPasskey)
	if err != nil {
		return Added{}, err
	}
	p, uv, err := s.verifyRegistration(ctx, cur.User, registerState{Session: cur.Session.ID}, name, state, credential)
	if err != nil {
		return Added{}, err
	}
	if req.UV && !uv {
		return Added{}, ErrPasskeyFailed
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return Added{}, err
	}
	out := Added{Passkey: p, PINHint: pol.PasskeyFirstFactor && !uv}
	err = s.profileAdded(ctx, cur, func(tx *gorm.DB) (bool, error) {
		return s.storePasskey(ctx, tx, cur.User, p)
	}, &out)
	return out, err
}

// profileAdded runs store (which reports a first second factor) in one transaction with the
// user's row locked, then does what adding a factor does (factorAdded): every other session,
// remembered sign-in but this browser's, offline sign-in and mail code of the user ends, and a first
// second factor brings a set of recovery codes. The session's proof becomes now: an enrolment
// proves the factor. The user is then mailed.
func (s *Service) profileAdded(ctx context.Context, cur *Current, store func(tx *gorm.DB) (bool, error), out *Added) error {
	u := cur.User
	now := db.UTC(s.ts())
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		first, err := store(tx)
		if err != nil {
			return err
		}
		if out.Codes, err = s.factorAdded(tx, u, first, &cur.Session.ID, cur.Remembered, cur.Addr); err != nil {
			return err
		}
		return tx.Model(&Session{}).Where("id = ? AND user_id = ?", cur.Session.ID, u.ID).Update("proved_at", now).Error
	})
	if err != nil {
		return err
	}
	cur.Session.ProvedAt = &now
	s.SettingsChanged(u, "")
	return nil
}
