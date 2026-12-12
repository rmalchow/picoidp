package auth

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The first page of the sign-in takes only the name (identifier-first-sign-in design.md); the
// flow it starts is the pending sign-in flow (flow.go). Page 2 is the password page for every
// name, except "Check your email" for an active account without a first factor whose address may
// receive sign-in codes (sign-in-by-code design.md Decision 6).
const (
	// NameRate is how many first-page posts a client address may make per minute.
	NameRate = 30

	// nameBytes holds a length and any name within directory.MaxLogin characters.
	nameBytes = 2 + 4*directory.MaxLogin
)

// signInUser is the one lookup of the first page: the user, whether they have a password and
// whether they have a passkey.
type signInUser struct {
	directory.User
	HasPassword bool
	HasPasskey  bool
}

// lookup is the first page's one query, the same for every name: a name that cannot name a user
// (empty, over-long, not storable) is looked up as one that matches none. nil for no user.
func (s *Service) lookup(ctx context.Context, login string) (*signInUser, error) {
	key, cond := "", "o.name_unique = ?"
	if login != "" && utf8.RuneCountInString(login) <= directory.MaxLogin && utf8.ValidString(login) && strings.IndexByte(login, 0) < 0 {
		key = db.Key(login)
		if strings.Contains(login, "@") {
			cond = "o.address_key = ?"
		}
	}
	u, hasPassword, hasPasskey, found, err := directory.SignInUser(s.db.WithContext(ctx),
		"EXISTS (SELECT 1 FROM passkeys WHERE passkeys.user_id = o.id)", cond, key)
	if err != nil || !found {
		return nil, err
	}
	return &signInUser{User: u, HasPassword: hasPassword, HasPasskey: hasPasskey}, nil
}

// noFirstFactor: no password, and no passkey that may sign in on its own (alone: the return
// target's requirement accepts a passkey alone).
func noFirstFactor(u *signInUser, alone bool) bool {
	return !u.HasPassword && !(u.HasPasskey && alone)
}

// mayGetSignInCode reports whether u's address may receive a sign-in code (Decision 3): an active
// user's verified address; for Forgot, only that; otherwise, for an account without a password,
// also an unverified one within the window an administrator opened, or the bootstrap user's at
// the bootstrap address.
func (s *Service) mayGetSignInCode(u *signInUser, forgot bool) bool {
	now := s.now()
	switch {
	case !u.Active(now):
		return false
	case u.EmailVerified:
		return true
	case forgot || u.HasPassword:
		return false
	case u.CodeWindowUntil != nil && u.CodeWindowUntil.After(now):
		return true
	}
	return s.BootstrapUser != uuid.Nil && u.ID == s.BootstrapUser && s.cfg.BootstrapEmail != "" && strings.EqualFold(u.Email, s.cfg.BootstrapEmail)
}

// StartSignIn takes the name of the first sign-in page: after the first page's own count per
// client address, one lookup, the same for every name. An active account without a first factor
// whose address may receive sign-in codes is sent a code (in the background, within the send
// caps) and continues at "Check your email"; every other name continues at the password page,
// with a flow cookie of one size. An empty name, or one over directory.MaxLogin characters, is
// held as "". A refusal is a *ThrottledError.
func (s *Service) StartSignIn(ctx context.Context, login, ret string, requester Requester) (Outcome, error) {
	return s.startFlow(ctx, login, ret, requester, "", uuid.Nil)
}

// StartEnrolment is the first page of an enrolment link (/login?enrol=wish): StartSignIn with the
// wish carried to the enrolment step. With a session (cur not nil), the name is its user's and
// only that user may complete the flow.
func (s *Service) StartEnrolment(ctx context.Context, cur *Current, login, wish, ret string, requester Requester) (Outcome, error) {
	if !EnrolWish(wish) {
		wish = ""
	}
	lock := uuid.Nil
	if cur != nil {
		login, lock = cur.User.Username, cur.User.ID
	}
	return s.startFlow(ctx, login, ret, requester, wish, lock)
}

func (s *Service) startFlow(ctx context.Context, login, ret string, requester Requester, wish string, lock uuid.UUID) (Outcome, error) {
	wait, first := s.throttle.Rate("name:"+AddrKey(requester.Addr), NameRate, time.Minute, s.now())
	if wait > 0 {
		s.count(stepPassword, "throttled")
		if first {
			s.event(ctx, directory.Anonymous, "signin.throttled", nil,
				map[string]any{"step": stepPassword, "by": "address", "retry_after": int64((wait + time.Second - 1) / time.Second)})
		}
		return Outcome{}, &ThrottledError{wait}
	}
	if utf8.RuneCountInString(login) > directory.MaxLogin || len(login) > nameBytes-2 {
		login = ""
	}
	u, err := s.lookup(ctx, login)
	if err != nil {
		return Outcome{}, err
	}
	alone, err := s.PasskeyAlone(ctx, ret)
	if err != nil {
		return Outcome{}, err
	}
	st := flowState{F: uuid.Must(uuid.NewV7()), N: padName(login), E: wish, X: lock}
	applyChoice(&st, requester.Choice, requester.Device)
	if u != nil && noFirstFactor(u, alone) && s.mayGetSignInCode(u, false) {
		st.K, st.P, st.V, st.R = flowCode, PurposeSignIn, viaCode, ret
		s.goSendCode(ctx, u.User, st.F, PurposeSignIn, requester)
		tok, err := s.sealFlow(st)
		return Outcome{Flow: tok, Next: NextCode}, err
	}
	tok, err := s.sealFlow(st)
	return Outcome{Flow: tok, Next: NextPassword}, err
}

// SignInLocked reports whether an open flow was started by an enrolment link for the signed-in
// user.
func (s *Service) SignInLocked(token string) bool {
	var st flowState
	return token != "" && s.cfg.Keys.Open(flowPurpose, token, &st) == nil && st.X != uuid.Nil
}

// SignInName is the name of an open flow; false for a missing, altered or expired one.
func (s *Service) SignInName(token string) (string, bool) {
	var st flowState
	if token == "" || s.cfg.Keys.Open(flowPurpose, token, &st) != nil || len(st.N) != nameBytes {
		return "", false
	}
	return st.name(), true
}

// FlowReturn is the return target an open sign-in flow carries, "" for none: what the pages of a
// flow that carry no return target of their own act for (per-app-sign-ins design.md Decision 5).
func (s *Service) FlowReturn(token string) string {
	var st flowState
	if token == "" || s.cfg.Keys.Open(flowPurpose, token, &st) != nil {
		return ""
	}
	return st.R
}

// Forgot is "Forgot your password?" on the password page of the flow: the same code page for
// every name, counted per client address; in the background, the request is audited as
// user.password.reset.request and a sign-in code is mailed only to an active user's verified
// address (Decision 7). A refusal is a *ThrottledError.
func (s *Service) Forgot(ctx context.Context, flow, ret string, requester Requester) (Outcome, error) {
	st, _, err := s.openFlow(ctx, flow, flowName)
	if err != nil {
		return Outcome{}, err
	}
	// A refusal targets the user the name names (looked up for the first refusal of an episode
	// only, the same way for known and unknown names).
	named := func() *directory.User {
		if u, err := s.lookup(ctx, st.name()); err == nil && u != nil {
			return &u.User
		}
		return nil
	}
	if err := s.admit(ctx, stepPasswordReset, "", "forgot:"+AddrKey(requester.Addr), named); err != nil {
		return Outcome{}, err
	}
	s.count(stepPasswordReset, "requested")
	applyChoice(&st, requester.Choice, requester.Device)
	st.K, st.P, st.G, st.V, st.R = flowCode, PurposeSignIn, true, viaCode, ret
	s.goSignInCode(ctx, st, requester)
	tok, err := s.sealFlow(st)
	return Outcome{Flow: tok, Next: NextCode}, err
}

// goSignInCode looks the flow's name up in the background and sends a sign-in code where the
// rules allow it: for Forgot, to a verified address (and records the request); otherwise to an
// account without a first factor, as on the first page.
func (s *Service) goSignInCode(ctx context.Context, st flowState, requester Requester) {
	addr, ca := AddrKey(requester.Addr), clientaddr.From(ctx)
	s.mailer.Go(func(ctx context.Context) {
		ctx = clientaddr.With(ctx, ca)
		u, err := s.lookup(ctx, st.name())
		if err != nil {
			s.log.ErrorContext(ctx, "sign-in code request failed", "error", err)
			return
		}
		if st.G {
			var named *directory.User
			if u != nil {
				named = &u.User
			}
			s.event(ctx, directory.Anonymous, "user.password.reset.request", named, map[string]any{"via": "forgot"})
		}
		if u == nil || !s.mayGetSignInCode(u, st.G) {
			return
		}
		if !st.G {
			alone, err := s.PasskeyAlone(ctx, st.R)
			if err != nil || !noFirstFactor(u, alone) {
				return
			}
		}
		s.sendCode(ctx, u.User, st.F, PurposeSignIn, addr, requester.Lang)
	})
}

// CodePage describes the code page of a flow waiting for a code, with the name its chip shows
// (sign-in-pages-situation design.md Decision 2).
func (s *Service) CodePage(ctx context.Context, flow string) (FlowPage, error) {
	st, u, err := s.openFlow(ctx, flow, flowCode)
	return FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Purpose: st.P, Reset: st.G, Name: st.shown(u), Locked: st.X != uuid.Nil}, err
}

// ResendCode sends the flow a new code under the same rules and caps as the first; the answer is
// the same whether or not a mail goes out. Requests beyond the first page's rate per client
// address start no work at all (review L6), far above what the send caps let through.
func (s *Service) ResendCode(ctx context.Context, flow string, requester Requester) error {
	st, u, err := s.openFlow(ctx, flow, flowCode)
	if err != nil {
		return err
	}
	if wait, _ := s.throttle.Rate("resend:"+AddrKey(requester.Addr), NameRate, time.Minute, s.now()); wait > 0 {
		return nil
	}
	if st.P != PurposeSignIn {
		s.goSendCode(ctx, u, st.F, st.P, requester)
	} else {
		s.goSignInCode(ctx, st, requester)
	}
	return nil
}

// EnterCode checks the code of a flow waiting for one. A confirm code completes the sign-in the
// flow holds. A second-factor code adds the factor mail and completes it too, while the return
// target's requirement accepts the mail fallback. A sign-in code proves the user: the flow continues at the held-factor step when the user
// holds a TOTP secret or a passkey, else at the new password. A wrong code is ErrWrongCode; a flow
// or code no longer valid is ErrPendingInvalid.
func (s *Service) EnterCode(ctx context.Context, flow, code string, requester Requester, prevCookie string) (Outcome, string, error) {
	st, _, err := s.openFlow(ctx, flow, flowCode)
	if err != nil {
		return Outcome{}, "", err
	}
	if st.P != PurposeSignIn {
		req, pol, err := s.requirement(ctx, st.R)
		if err != nil {
			return Outcome{}, "", err
		}
		switch {
		case !directory.Factors(st.L).Has(directory.FactorPassword) && !pol.PasskeyFirstFactor:
			// A passkey alone: void once passkeys may no longer sign in on their own.
			return Outcome{}, "", ErrPendingInvalid
		case st.P == PurposeSecondFactor && !req.MailFallback:
			return Outcome{}, "", ErrPendingInvalid
		}
	}
	u, err := s.checkCode(ctx, st, st.P, code, requester)
	if err != nil {
		return Outcome{}, "", err
	}
	st.C = true
	if st.P != PurposeSecondFactor {
		st.M = s.ts().UnixMicro()
	}
	if st.P == PurposeSecondFactor {
		st.A, st.L = unionMethods(st.A, "mail"), string(directory.Factors(st.L).With(directory.FactorMail))
		out, err := s.finish(ctx, u, st, requester, prevCookie)
		return out, st.R, err
	}
	if st.P == PurposeConfirm {
		if st.Y {
			// a recovery code counts as proof only together with this code (profile-show-remove)
			st.H = s.ts().UnixMicro()
		}
		out, err := s.finish(ctx, u, st, requester, prevCookie)
		return out, st.R, err
	}
	gdb := s.db.WithContext(ctx)
	if st.S, err = stampOf(gdb, u.ID); err != nil {
		return Outcome{}, "", err
	}
	st.U, st.V, st.T = u.ID, viaCode, s.ts().UnixMicro()
	has, err := HasSecondFactor(gdb, u.ID)
	if err != nil {
		return Outcome{}, "", err
	}
	next := NextNewPassword
	st.K = flowNewPassword
	if has {
		next, st.K = NextHeld, flowHeld
	} else if out, done, err := s.unavailableBeforePassword(ctx, u, st); done || err != nil {
		return out, st.R, err
	}
	tok, err := s.sealFlow(st)
	return Outcome{Flow: tok, Next: next}, st.R, err
}

// unavailableBeforePassword ends a flow headed for a new password whose target's requirement the
// sign-in could not meet even with it: no session, and none ended by setting a password for
// nothing (sign-in-requirement design.md Decision 7).
func (s *Service) unavailableBeforePassword(ctx context.Context, u directory.User, st flowState) (Outcome, bool, error) {
	probe := st
	probe.E = EnrolPassword // judged as it will be: with the password
	pl, err := s.plan(ctx, u, probe)
	if err != nil || !pl.Unavailable() {
		return Outcome{}, false, err
	}
	return Outcome{Next: NextUnavailable}, true, nil
}

// NewPasswordPage describes the new-password page of a flow waiting for one.
func (s *Service) NewPasswordPage(ctx context.Context, flow string) (FlowPage, error) {
	st, u, err := s.openFlow(ctx, flow, flowNewPassword)
	return FlowPage{Return: st.R, Forced: st.O, Another: st.O && st.J, Name: u.Username}, err
}

// SetNewPassword sets the password of a flow that passed its first factor (a sign-in code, or the
// password of an enrolment link) and every factor its user holds, then continues as finish does:
// in one transaction, provided the credential stamp still matches, the password is written, every
// session of the user but the browser's valid one for the flow's application and every sign-in
// made with offline_access ends, the user's mail codes end
// and the write is audited (via code after a sign-in code, else enrol). The user is then mailed
// that their sign-in settings changed. A password the rules refuse is a *PasswordError.
func (s *Service) SetNewPassword(ctx context.Context, flow, password string, requester Requester, prevCookie string) (Outcome, string, error) {
	st, u, err := s.openFlow(ctx, flow, flowNewPassword)
	if err != nil {
		return Outcome{}, "", err
	}
	if err := CheckNew(password, u.Username, u.Email); err != nil {
		return Outcome{}, st.R, err
	}
	h, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return Outcome{}, "", err
	}
	via := "enrol"
	switch st.V {
	case viaCode:
		via = "code"
	case viaSignup:
		via = "signup"
	}
	app, err := s.appOf(ctx, st.R)
	if err != nil {
		return Outcome{}, st.R, err
	}
	applyChoice(&st, requester.Choice, requester.Device)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		if err := s.stampMatches(tx, u.ID, st.S); err != nil {
			return err
		}
		// The browser's valid session of this user for the flow's application stays, as the
		// session the sign-in then updates (per-app-sign-ins design.md Decision 4); every other
		// session of the user ends.
		keep, err := s.kept(tx, prevCookie, app, u.ID)
		if err != nil {
			return err
		}
		if err := s.writePassword(tx, u, &h, keep, requester.Remembered, requester.Addr, via); err != nil {
			return err
		}
		st.S, err = stampOf(tx, u.ID)
		return err
	})
	if err != nil {
		return Outcome{}, st.R, err
	}
	s.SettingsChanged(u, requester.Lang)
	st.A, st.L = unionMethods(st.A, "pwd"), string(directory.Factors(st.L).With(directory.FactorPassword))
	if st.E == EnrolPassword {
		st.E = ""
	}
	out, err := s.finish(ctx, u, st, requester, prevCookie)
	return out, st.R, err
}

// writePassword writes the user's password hash and ends the user's sessions but keep, the
// user's remembered sign-ins but keepRemembered, every sign-in made with offline_access and the
// user's mail codes, and records the write.
func (s *Service) writePassword(tx *gorm.DB, u directory.User, hash *string, keep, keepRemembered *uuid.UUID, addr netip.Addr, via string) error {
	if err := SetPasswordHash(tx, u.ID, hash); err != nil {
		return err
	}
	if err := s.endOthers(tx, u.ID, keep, keepRemembered, addr); err != nil {
		return err
	}
	return s.dir.Record(tx, actorOf(u), "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": via})
}

// kept is the id of the browser's valid session of the user for app, nil for none.
func (s *Service) kept(tx *gorm.DB, cookie, app string, userID uuid.UUID) (*uuid.UUID, error) {
	th := cookieHash(cookie)
	if th == "" {
		return nil, nil
	}
	var rows []Session
	if err := tx.Where("token_hash = ? AND app = ? AND user_id = ?", th, app, userID).Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 || !s.alive(rows[0], s.ts()) {
		return nil, nil
	}
	return &rows[0].ID, nil
}

// endOthers is what every credential change does besides the change (rework-sign-in §9 req. 15):
// the user's sessions but keep (nil: all), those of keep's browser for other applications
// included (per-app-sign-ins design.md Decision 11), end, and so do the user's remembered sign-ins
// but keepRemembered (the browser making the change; nil: all; remember-me design.md Decision 11);
// every sign-in made with offline_access is revoked and the user's mail codes end. The user's
// known networks are forgotten but the one of addr, where the change is made (known-browser
// design.md; an administrator's change passes none). The caller mails SettingsChanged after the
// commit.
func (s *Service) endOthers(tx *gorm.DB, userID uuid.UUID, keep, keepRemembered *uuid.UUID, addr netip.Addr) error {
	if err := endRemembered(tx, userID, keepRemembered); err != nil {
		return err
	}
	if err := s.forgetNetworks(tx, userID, addr); err != nil {
		return err
	}
	q := tx.Where("user_id = ?", userID)
	if keep != nil {
		q = q.Where("id <> ?", *keep)
	}
	if err := q.Delete(&Session{}).Error; err != nil {
		return err
	}
	if err := s.credentialChanged(tx, userID, keep); err != nil {
		return err
	}
	return endCodes(tx, userID)
}

// finish ends a flow whose first factor and held factors passed (enrolment-in-sign-in design.md):
// first a confirm code where one is due (needsConfirm), then a password and a factor the plan
// asks for, then the session. The authentication time is when the flow's last factor was checked.
func (s *Service) finish(ctx context.Context, u directory.User, st flowState, requester Requester, prevCookie string) (Outcome, error) {
	if st.T == 0 {
		st.T = s.ts().UnixMicro()
	}
	st.U = u.ID
	pl, err := s.plan(ctx, u, st)
	if err != nil {
		return Outcome{}, err
	}
	if s.recentCodeCounts(st, pl) {
		// mail-code-carries-over: the code this flow accepted moments ago stands in for "Email me a
		// code instead"; no second mail to the same mailbox. The proof time stays as it is.
		st.A, st.L = unionMethods(st.A, "mail"), string(directory.Factors(st.L).With(directory.FactorMail))
		pl = enrolPlan{}
	}
	switch {
	case pl.Unavailable():
		// Nothing meets the target's requirement and nothing can be offered: no session.
		return Outcome{Next: NextUnavailable}, nil
	case pl.confirm(u, st):
		st.K, st.P, st.G = flowCode, PurposeConfirm, false
		s.goSendCode(ctx, u, st.F, PurposeConfirm, requester)
		tok, err := s.sealFlow(st)
		return Outcome{Flow: tok, Next: NextCode}, err
	case pl.Password:
		st.K = flowNewPassword
		tok, err := s.sealFlow(st)
		return Outcome{Flow: tok, Next: NextNewPassword}, err
	case pl.Any():
		st.K = flowEnrol
		tok, err := s.sealFlow(st)
		next := NextEnrol
		if (st.E == EnrolTOTP || st.E == EnrolPasskey) && slices.Equal(pl.Kinds, []string{st.E}) {
			next += "/" + st.E // the one choice made: straight to it
		}
		return Outcome{Flow: tok, Next: next}, err
	}
	if st.H == 0 {
		// A user holding no second factor proves what they have, the password (or a code and a
		// new one), at the sign-in itself (admin-session design.md Decision 2).
		has, err := HasSecondFactor(s.db.WithContext(ctx), u.ID)
		if err != nil {
			return Outcome{}, err
		}
		if !has {
			st.H = st.T
		}
	}
	in, err := s.completeLogin(ctx, u, st.S, st.methods(), time.UnixMicro(st.T), st.R, requester, prevCookie, nil, st.remember())
	if errors.Is(err, ErrBadCredentials) {
		return Outcome{}, ErrPendingInvalid
	}
	return Outcome{Cookie: in.Cookie, Remember: in.Remember}, err
}

// remember is what completing the flow does with the browser's remembered sign-in: make it with
// the flow's key when "Remember me" was chosen; for an enrolment link ("Confirm it's you"
// included), write what it proved into the remembered sign-in of the same user (remember-me
// design.md Decisions 4, 10); otherwise nothing.
func (st flowState) remember() rememberOpts {
	switch {
	case st.B && st.Q != nil:
		return rememberOpts{key: st.Q, device: st.D}
	case st.E != "" || st.X != uuid.Nil:
		m := st.methods()
		return rememberOpts{upgrade: &m}
	}
	return rememberOpts{}
}

// added is remember for a sign-in that added a factor with the methods m: without "Remember me",
// what it gained reaches the remembered sign-in of the same user.
func (st flowState) added(m methods) rememberOpts {
	if st.B && st.Q != nil {
		return rememberOpts{key: st.Q, device: st.D}
	}
	return rememberOpts{upgrade: &m}
}
