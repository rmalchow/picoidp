package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// Enrolment in the sign-in flow (enrolment-in-sign-in design.md): after the first factor and
// every factor the user holds, the flow adds what the sign-in setting needs and the user lacks,
// and what an enrolment link asks for; a confirm code comes first where it is due. Enrolment
// happens nowhere else in the flow: whoever has only the password stops at the held factor or the
// confirm code before anything is added.

// Kinds of factor the enrolment step offers.
const (
	KindTOTP    = "totp"
	KindPasskey = "passkey"
	KindMail    = "mail" // "Email me a code instead": the mail fallback as the second factor
)

var errNotOffered = errors.New("auth: this enrolment is not offered")

// enrolPlan is what a flow adds before its session.
type enrolPlan struct {
	Password    bool     // a password first
	Kinds       []string // the factors offered, one of which is added (or, for mail, used)
	Optional    bool     // "Not now": a replacement after a recovery code where the requirement is met
	Required    bool     // the flow's factors do not meet its return target's requirement
	OnlyPasskey bool     // a passkey is the requirement's only method
	UV          bool     // the requirement asks user verification of a passkey
	first       bool     // the user holds no TOTP secret and no passkey
	noneCounts  bool     // the user holds no TOTP secret or passkey of the requirement's methods
}

// Unavailable reports a flow that does not meet its requirement and has nothing to offer: it ends
// without a session (sign-in-requirement design.md Decision 7). A password the flow would add
// first does not change that (the requirement was judged with it), so the flow ends before the
// new-password step, which would end the user's sessions for nothing.
func (p enrolPlan) Unavailable() bool { return p.Required && !p.Any() }

// Any reports a factor to add.
func (p enrolPlan) Any() bool { return len(p.Kinds) > 0 }

// withPassword reports a flow whose factors so far are the password alone.
func withPassword(st flowState) bool { return st.L == directory.FactorPassword }

// confirm reports a confirm code due before the session or the enrolment (rework-sign-in §9 req.
// 7): an unverified address; a recovery code, whatever follows it; a first second factor after a
// password alone, unless the choice includes a mail code (then the confirm code waits for the
// choice: deferred). Never twice, and never after a sign-in code: the flow already used a code.
func (p enrolPlan) confirm(u directory.User, st flowState) bool {
	switch {
	case st.C:
		return false
	case !u.EmailVerified, st.Y:
		return true // a recovery code: always, before a session or any write
	case !p.Any():
		return false
	}
	return p.first && withPassword(st) && !slices.Contains(p.Kinds, KindMail)
}

// deferred reports the confirm code due once the user, offered a mail code too, chooses an
// authenticator app or a passkey instead.
func (p enrolPlan) deferred(st flowState) bool {
	return !st.C && p.first && withPassword(st) && slices.Contains(p.Kinds, KindMail)
}

// RecentCodeWindow bounds how long a code accepted in the flow counts as the mail second factor.
const RecentCodeWindow = 5 * time.Minute

// recentCodeCounts reports a sign-in or confirm code accepted in this flow, within RecentCodeWindow,
// standing in for "Email me a code instead" (mail-code-carries-over): only where the enrolment step
// would offer it because the requirement is unmet, before the user chose a factor, outside enrolment links
// but proof, and not after a recovery code.
func (s *Service) recentCodeCounts(st flowState, p enrolPlan) bool {
	return st.M != 0 && p.Required && !p.Password && slices.Contains(p.Kinds, KindMail) &&
		(st.E == "" || st.E == EnrolProof) && !st.Y &&
		s.ts().Sub(time.UnixMicro(st.M)) < RecentCodeWindow
}

// requirement is the effective requirement of the return target ret, with the setting in force:
// the Requirement hook's answer (set by the web layer), and without the hook (tests) the server's
// methods with nothing required.
func (s *Service) requirement(ctx context.Context, ret string) (directory.Requirement, directory.SignInPolicy, error) {
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return directory.Requirement{}, pol, err
	}
	if s.Requirement == nil {
		r := pol.Floor()
		r.SecondFactor = false
		return r, pol, nil
	}
	r, err := s.Requirement(ctx, ret)
	return r, pol, err
}

// plan decides what the flow st of u adds (sign-in-requirement design.md Decisions 7, 8): a
// password when an enrolment link asks for one, or when the user has none and has no passkey or
// the return target's requirement accepts no passkey alone; what an enrolment link asks for, while
// its method is among the server's (for "second-factor" the requirement's methods, and the mail
// code on the terms below); when the flow's factors do not meet the requirement, a factor of its
// methods, or the mail code where it accepts the mail fallback and the user holds no factor that
// counts for it (one holding only factors that do not count would be stuck otherwise); and after a
// recovery code, a replacement, optional when the requirement is met.
func (s *Service) plan(ctx context.Context, u directory.User, st flowState) (enrolPlan, error) {
	var p enrolPlan
	gdb := s.db.WithContext(ctx)
	hash, err := storedHash(gdb, u.ID)
	if err != nil {
		return p, err
	}
	var totp int64
	if err := gdb.Model(&totpSecret{}).Where("user_id = ?", u.ID).Count(&totp).Error; err != nil {
		return p, err
	}
	keys, err := HasPasskey(gdb, u.ID)
	if err != nil {
		return p, err
	}
	req, pol, err := s.requirement(ctx, st.R)
	if err != nil {
		return p, err
	}
	// A second factor only preferred (acr_values=mfa) is asked of a user who holds a factor of its
	// methods, and of nobody else: no enrolment, no mail code (oidc-conformance design.md Decision 4).
	if req.Preferred && !(totp > 0 && req.Has(directory.MethodTOTP)) && !(keys && req.Has(directory.MethodPasskey)) {
		req = req.WithoutPreference()
	}
	// A passkey counts only as the requirement counts it: where it asks user verification, only a
	// key that has answered with it (sign-in-requirement design.md Decision 8).
	countingKeys := keys
	if keys && req.UV {
		var n int64
		if err := gdb.Model(&Passkey{}).Where("user_id = ? AND user_verified = ?", u.ID, true).Limit(1).Count(&n).Error; err != nil {
			return p, err
		}
		countingKeys = n > 0
	}
	p.first = totp == 0 && !keys
	p.noneCounts = !(totp > 0 && req.Has(directory.MethodTOTP)) && !(countingKeys && req.Has(directory.MethodPasskey))
	p.Password = st.E == EnrolPassword || (hash == "" && (!req.PasskeyAlone || !keys))
	p.OnlyPasskey = slices.Equal(req.Methods, []string{directory.MethodPasskey})
	p.UV = req.UV
	// The mail code stands in only for a user holding nothing that counts, never where the
	// application's own methods share none with the server's.
	mail := req.MailFallback && p.noneCounts && !req.Disjoint
	var enabled, wish []string
	for _, k := range []string{KindTOTP, KindPasskey} {
		if req.Has(k) {
			enabled = append(enabled, k)
		}
	}
	factors := directory.Factors(st.L)
	if p.Password {
		factors = factors.With(directory.FactorPassword) // added first
	}
	switch st.E {
	case EnrolTOTP, EnrolPasskey:
		if pol.Allows(st.E) {
			wish = []string{st.E}
		}
	case EnrolSecondFactor:
		// Met once the flow has a second factor that counts: "Email me a code instead" completes
		// the sign-in with the mailed code rather than coming back here.
		if !req.Counts(factors) {
			wish = slices.Clone(enabled)
			if mail {
				wish = append(wish, KindMail)
			}
		}
	}
	switch {
	case len(wish) > 0:
		p.Kinds = wish
	case !req.Meets(factors):
		p.Kinds, p.Required = slices.Clone(enabled), true
		if mail {
			p.Kinds = append(p.Kinds, KindMail)
		}
	case st.Y:
		p.Kinds, p.Optional = enabled, true
	}
	return p, nil
}

// EnrolPage is what the enrolment step shows: the factors offered, whether "Not now" is, whether
// the setting requires what is offered (only a passkey, when OnlyPasskey), and the flow's return
// target.
type EnrolPage struct {
	FlowPage
	TOTP, Passkey, Mail bool
	Optional            bool
	Required            bool
	OnlyPasskey         bool
}

// enrolStep opens a flow waiting for its enrolment, with its plan; kind, when not "", must be
// offered, and an authenticator app or a passkey not while a deferred confirm code is due.
func (s *Service) enrolStep(ctx context.Context, flow, kind string) (flowState, directory.User, enrolPlan, error) {
	st, u, pl, err := s.enrolChoice(ctx, flow, kind)
	if err == nil && kind != "" && kind != KindMail && pl.deferred(st) {
		err = errNotOffered
	}
	return st, u, pl, err
}

// enrolChoice is enrolStep without the deferred confirm code.
func (s *Service) enrolChoice(ctx context.Context, flow, kind string) (flowState, directory.User, enrolPlan, error) {
	st, u, err := s.openFlow(ctx, flow, flowEnrol)
	if err != nil {
		return st, u, enrolPlan{}, err
	}
	pl, err := s.plan(ctx, u, st)
	if err != nil {
		return st, u, pl, err
	}
	if pl.Password || !pl.Any() || (kind != "" && !slices.Contains(pl.Kinds, kind)) {
		return st, u, pl, errNotOffered
	}
	return st, u, pl, nil
}

// Enrolment describes the enrolment step of a flow for /login/enrol. A flow that has nothing to
// enrol (any more) is ErrPendingInvalid.
func (s *Service) Enrolment(ctx context.Context, flow string) (EnrolPage, error) {
	st, _, pl, err := s.enrolChoice(ctx, flow, "")
	if errors.Is(err, errNotOffered) {
		return EnrolPage{}, ErrPendingInvalid
	}
	return EnrolPage{
		FlowPage: FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Locked: st.X != uuid.Nil},
		TOTP:     slices.Contains(pl.Kinds, KindTOTP), Passkey: slices.Contains(pl.Kinds, KindPasskey),
		Mail: slices.Contains(pl.Kinds, KindMail), Optional: pl.Optional, Required: pl.Required, OnlyPasskey: pl.OnlyPasskey,
	}, err
}

// ChooseEnrolment is a choice on the enrolment step's chooser (kind totp, passkey or mail). A
// mail code is sent and the flow waits for it (purpose second-factor). An authenticator app or a
// passkey continues at its page, after a confirm code where one waited for the choice; the choice
// is kept in the flow. It returns the outcome and the return target.
func (s *Service) ChooseEnrolment(ctx context.Context, flow, kind string, requester Requester) (Outcome, string, error) {
	st, u, pl, err := s.enrolChoice(ctx, flow, kind)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return Outcome{}, st.R, err
	}
	next := NextEnrol + "/" + kind
	switch {
	case kind == KindMail:
		st.K, st.P, st.G = flowCode, PurposeSecondFactor, false
		s.goSendCode(ctx, u, st.F, PurposeSecondFactor, requester)
		next = NextCode
	case pl.deferred(st):
		st.E = kind
		st.K, st.P, st.G = flowCode, PurposeConfirm, false
		s.goSendCode(ctx, u, st.F, PurposeConfirm, requester)
		next = NextCode
	default:
		st.E = kind
	}
	tok, err := s.sealFlow(st)
	return Outcome{Flow: tok, Next: next}, st.R, err
}

// SkipEnrolment is "Not now" at an optional enrolment: the sign-in completes as it is.
func (s *Service) SkipEnrolment(ctx context.Context, flow string, requester Requester, prevCookie string) (Outcome, string, error) {
	st, u, pl, err := s.enrolChoice(ctx, flow, "")
	if errors.Is(err, errNotOffered) || (err == nil && !pl.Optional) {
		return Outcome{}, st.R, ErrPendingInvalid
	}
	if err != nil {
		return Outcome{}, st.R, err
	}
	in, err := s.completeLogin(ctx, u, st.S, st.methods(), time.UnixMicro(st.T), st.R, requester, prevCookie, nil, st.remember())
	if errors.Is(err, ErrBadCredentials) {
		err = ErrPendingInvalid
	}
	return Outcome{Cookie: in.Cookie, Remember: in.Remember}, st.R, err
}

// Enrolled is a completed enrolment: the new session's cookie, the recovery codes when the
// factor was the user's first second factor, and whether to show the PIN hint (a passkey answer
// without user verification while passkeys may sign in on their own).
type Enrolled struct {
	Cookie   string
	Remember string // the remembered cookie, when the sign-in made the browser's remembered sign-in
	Codes    []string
	PINHint  bool
}

// BeginEnrolTOTP makes a new TOTP seed for a flow whose enrolment offers an authenticator app,
// bound to the flow; it stores nothing.
func (s *Service) BeginEnrolTOTP(ctx context.Context, flow string) (TOTPSetup, FlowPage, error) {
	st, u, _, err := s.enrolStep(ctx, flow, KindTOTP)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return TOTPSetup{}, FlowPage{}, err
	}
	setup, err := s.newTOTP(u, totpState{Flow: st.F})
	return setup, FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Locked: st.X != uuid.Nil}, err
}

// RetryEnrolTOTP is the set-up of state again after a wrong code (enrol-in-sign-in-only
// design.md): the same seed, and state itself, not sealed anew, so that its lifetime still counts
// from the first page. A state no longer valid for the flow is ErrInvalidState.
func (s *Service) RetryEnrolTOTP(ctx context.Context, flow, state string) (TOTPSetup, FlowPage, error) {
	st, u, _, err := s.enrolStep(ctx, flow, KindTOTP)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return TOTPSetup{}, FlowPage{}, err
	}
	seed, err := s.openTOTPState(st, state)
	if err != nil {
		return TOTPSetup{}, FlowPage{}, err
	}
	setup, err := s.totpSetup(u, seed, state)
	return setup, FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Locked: st.X != uuid.Nil}, err
}

// openTOTPState is the seed of a set-up state sealed for the flow st; ErrInvalidState otherwise.
func (s *Service) openTOTPState(st flowState, state string) ([]byte, error) {
	var ts totpState
	if err := s.cfg.Keys.Open("totp-enrol", state, &ts); err != nil || ts.Flow != st.F || ts.Flow == uuid.Nil || len(ts.Seed) != seedBytes {
		return nil, ErrInvalidState
	}
	return ts.Seed, nil
}

// EnrolTOTP stores the seed of state once code is right for it and completes the sign-in. A new
// authenticator replaces the user's TOTP secret. In the session's transaction, provided the
// credential stamp still matches: the secret is stored, every session of the user and every
// sign-in made with offline_access ends, the user's mail codes end, the change is audited and,
// for a first second factor, recovery codes are issued. The user is then mailed. A wrong code is
// ErrWrongCode; an expired set-up ErrInvalidState.
func (s *Service) EnrolTOTP(ctx context.Context, flow, state, code string, requester Requester, prevCookie string) (Enrolled, string, error) {
	st, u, _, err := s.enrolStep(ctx, flow, KindTOTP)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return Enrolled{}, st.R, err
	}
	seed, err := s.openTOTPState(st, state)
	if err != nil {
		return Enrolled{}, st.R, err
	}
	step := matchStep(seed, code, s.now(), -1)
	if step < 0 {
		return Enrolled{}, st.R, ErrWrongCode
	}
	m := enrolled(st, "otp", directory.FactorTOTP, s.ts())
	var codes []string
	in, err := s.completeLogin(ctx, u, st.S, m, s.ts(), st.R, requester, prevCookie, func(tx *gorm.DB, keep *uuid.UUID) error {
		first, err := HasSecondFactor(tx, u.ID)
		if err != nil {
			return err
		}
		first = !first
		res := tx.Where("user_id = ?", u.ID).Delete(&totpSecret{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			if err := s.dir.Record(tx, actorOf(u), "user.mfa.totp.remove", u.ID, directory.KindUser, nil, map[string]any{"replaced": true}); err != nil {
				return err
			}
		}
		row := totpSecret{UserID: u.ID, Secret: s.cfg.Keys.Encrypt(kek.TOTPSeed, seed, totpAAD(u.ID)), LastStep: step, CreatedAt: s.ts()}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.totp.add", u.ID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		codes, err = s.factorAdded(tx, u, first, keep, requester.Remembered, requester.Addr)
		return err
	}, st.added(m))
	if errors.Is(err, ErrBadCredentials) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return Enrolled{}, st.R, err
	}
	s.SettingsChanged(u, requester.Lang)
	return Enrolled{Cookie: in.Cookie, Remember: in.Remember, Codes: codes}, st.R, nil
}

// PasskeyCreation is a registration's options for navigator.credentials.create, as JSON, and
// their sealed state.
type PasskeyCreation struct {
	JSON  string
	State string
}

// BeginEnrolPasskey returns registration options for a flow whose enrolment offers a passkey,
// bound to the flow.
func (s *Service) BeginEnrolPasskey(ctx context.Context, flow string) (PasskeyCreation, FlowPage, error) {
	st, u, pl, err := s.enrolStep(ctx, flow, KindPasskey)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return PasskeyCreation{}, FlowPage{}, err
	}
	uv := uvRegister
	if pl.UV {
		uv = protocol.VerificationRequired
	}
	opts, state, err := s.beginRegistration(ctx, u, registerState{Flow: st.F}, uv)
	if err != nil {
		return PasskeyCreation{}, FlowPage{}, err
	}
	b, err := json.Marshal(opts.Response)
	return PasskeyCreation{JSON: string(b), State: state}, FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Locked: st.X != uuid.Nil}, err
}

// EnrolPasskey verifies the browser's answer to state, stores the passkey named name and
// completes the sign-in, as EnrolTOTP does. Lost passkeys are never removed here.
func (s *Service) EnrolPasskey(ctx context.Context, flow, name, state string, credential []byte, requester Requester, prevCookie string) (Enrolled, string, error) {
	st, u, pl, err := s.enrolStep(ctx, flow, KindPasskey)
	if errors.Is(err, errNotOffered) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return Enrolled{}, st.R, err
	}
	p, uv, err := s.verifyRegistration(ctx, u, registerState{Flow: st.F}, name, state, credential)
	if err != nil {
		return Enrolled{}, st.R, err
	}
	if pl.UV && !uv {
		// Where the requirement asks user verification, an answer without it adds nothing.
		return Enrolled{}, st.R, ErrPasskeyFailed
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return Enrolled{}, st.R, err
	}
	m := enrolled(st, "hwk", directory.FactorPasskey, s.ts())
	if uv {
		m.Factors = m.Factors.With(directory.FactorPasskeyUV)
	}
	m.Passkeys = kindOf(p, uv).String()
	var codes []string
	in, err := s.completeLogin(ctx, u, st.S, m, s.ts(), st.R, requester, prevCookie, func(tx *gorm.DB, keep *uuid.UUID) error {
		first, err := s.storePasskey(ctx, tx, u, p)
		if err != nil {
			return err
		}
		codes, err = s.factorAdded(tx, u, first, keep, requester.Remembered, requester.Addr)
		return err
	}, st.added(m))
	if errors.Is(err, ErrBadCredentials) {
		err = ErrPendingInvalid
	}
	if err != nil {
		return Enrolled{}, st.R, err
	}
	s.SettingsChanged(u, requester.Lang)
	return Enrolled{Cookie: in.Cookie, Remember: in.Remember, Codes: codes, PINHint: pol.PasskeyFirstFactor && !uv}, st.R, nil
}

// enrolled are the methods of a flow st after enrolling a factor of method (otp or hwk) of the
// kind given: the factor was proved by its enrolment, at now.
func enrolled(st flowState, method, kind string, now time.Time) methods {
	m := st.methods()
	m.AMR = unionMethods(st.A, method, "mfa")
	m.Factors = m.Factors.With(kind)
	m.ProvedAt = now
	return m
}

// factorAdded is what adding a factor in the flow does besides storing it (rework-sign-in §9 req.
// 15): every session of the user but keep (the browser's session the enrolment updates, nil for
// none: the session it creates follows), those of the same browser for other applications
// included, the user's remembered sign-ins but keepRemembered (this browser's) and every sign-in
// made with offline_access end, the user's mail codes end, and for a first second factor a set of
// recovery codes is issued and returned.
func (s *Service) factorAdded(tx *gorm.DB, u directory.User, first bool, keep, keepRemembered *uuid.UUID, addr netip.Addr) ([]string, error) {
	if err := s.endOthers(tx, u.ID, keep, keepRemembered, addr); err != nil {
		return nil, err
	}
	if !first {
		return nil, nil
	}
	return s.issueRecoveryCodes(tx, u)
}
