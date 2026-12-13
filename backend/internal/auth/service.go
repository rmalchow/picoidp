package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// Mailer is what auth needs of mail.Mailer; tests record instead of sending.
type Mailer interface {
	Go(job func(ctx context.Context))
	Send(ctx context.Context, msg mail.Message) error
}

// Config holds the settings auth uses.
type Config struct {
	BaseURL     string        // IDP_BASE_URL: links in emails are built from it
	AdminURL    string        // IDP_ADMIN_URL, "" when unset: the admin app's links in emails
	IdleTimeout time.Duration // IDP_SESSION_IDLE_TIMEOUT
	MaxAge      time.Duration // IDP_SESSION_MAX_AGE
	Keys        *kek.Keyring  // IDP_KEY_ENCRYPTION_KEY
	// BootstrapEmail is IDP_BOOTSTRAP_ADMIN_EMAIL: the bootstrap user (BootstrapUser), while at
	// that address and without a password, may receive sign-in codes while it is unverified
	// (sign-in-by-code design.md Decision 3).
	BootstrapEmail string
	// DefaultLanguage is IDP_DEFAULT_LANGUAGE: the language of a mail whose recipient has none and
	// that no page of theirs caused (i18n-sign-in design.md Decision 7); "" means "en".
	DefaultLanguage string
}

// Requester is what a request tells about the browser: its address and user agent, the remembered
// sign-in its remembered cookie names (nil for none; remember-me design.md Decision 10), and what a
// first-factor post chose about "Remember me" (Choice).
type Requester struct {
	Addr       netip.Addr
	UserAgent  string
	Remembered *uuid.UUID
	Choice     Choice
	// Device is the device value a post carries (remember.js's field device, known-browser
	// design.md): read when "Remember me" makes a remembered sign-in and at a resume; never logged.
	Device string
	// Lang is the language of the page the request came from (i18n-sign-in design.md Decision 7):
	// a mail it causes to a user without a language of their own goes out in it; "" for a request
	// from no page (the APIs), whose mails take the default language.
	Lang string
	// Picked is the language the browser picked on a page (the lang parameter or cookie), "" for
	// none: a completed sign-in stores it as the user's language (Decision 6).
	Picked string
	// Retry is the resume page after a stale challenge (GET /login/resume?retry=1): a target the
	// user already answered the account choice of for the remembered user does not ask again.
	Retry bool
}

// Current is a valid session together with its user, and the remembered sign-in the requesting
// browser's remembered cookie names (filled by the web layer, nil for none): a credential change
// made in that browser keeps it.
type Current struct {
	Session    Session
	User       directory.User
	Remembered *uuid.UUID
	// Addr is the requesting client's address (filled by the web layer): a credential change made
	// there keeps its network known (known-browser design.md).
	Addr netip.Addr
}

// Service is sign-in, sessions and password resets.
type Service struct {
	db       *gorm.DB
	dir      *directory.Service
	hasher   *Hasher
	throttle *Throttle
	mailer   Mailer
	cfg      Config
	log      *slog.Logger
	now      func() time.Time
	wa       *webauthn.WebAuthn

	// CredentialChanged, when set (by oidc.New), is called inside the transaction of every password
	// write and factor change; keep, when not nil, is the session that makes the change and stays.
	CredentialChanged func(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error
	// BootstrapUser, set by main, is the user IDP_BOOTSTRAP_ADMIN_USERNAME names; only that user
	// has the bootstrap exemption, never another account that later gets its address (review L8).
	BootstrapUser uuid.UUID
	// Approvers, set by main to access.Holders(write), lists the active users who may approve
	// the new user userID (self-signup design.md Decision 10). Unset, nobody is mailed.
	Approvers func(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	// RequestDeciders, set by main, lists the active users who may decide a membership request of
	// userID about groupID: members on the group and read on the user (membership-requests
	// design.md Decision 4). Unset, nobody is mailed.
	RequestDeciders func(ctx context.Context, groupID, userID uuid.UUID) ([]uuid.UUID, error)
	// Requirement, set by the web layer, is the effective requirement of the return target ret
	// (sign-in-requirement design.md Decision 4): an authorization request's client's, with mfa
	// from acr_values, else the server's setting. The second-factor step offers its methods and
	// the enrolment step adds what it requires and the user lacks. pol is the setting in force,
	// already read by the caller.
	Requirement func(ctx context.Context, ret string, pol directory.SignInPolicy) (directory.Requirement, error)
	// App, set by the web layer, is the application of the return target ret (per-app-sign-ins
	// design.md Decision 5): AppProfile, or the object id of the client an authorization request
	// names. Every session write takes its application from it.
	App func(ctx context.Context, ret string) (string, error)
	// Asks, set by the web layer, reports whether the return target ret is an authorization
	// request that asks for the account (account-choice design.md Decision 8): the sign-in page
	// never resumes the remembered sign-in by itself for it.
	Asks func(ctx context.Context, ret string) (bool, error)
	// Chosen, set by the web layer, reports whether the return target ret carries a valid choice
	// mark for userID (account-choice design.md Decision 4).
	Chosen func(ret string, userID uuid.UUID) bool
	// Stats, set by main, counts sign-in events per hour (sign-in-statistics design.md
	// Decision 5). Unset (nil), nothing is counted.
	Stats *stats.Counter

	signupMails   signupMails
	approvalMails mailGap
	signInMails   mailGap
}

// New returns the service and subscribes to dir's UserInactive (disabling a user ends their
// sessions and mail codes), PasswordlessOff (a session's factors start with the password
// exactly when it was made with it) and ClientRemoved (a deleted client's sessions end), and sets
// its EmailChanged hook, so that an email change ends the user's mail codes.
func New(gdb *gorm.DB, dir *directory.Service, hasher *Hasher, mailer Mailer, cfg Config, log *slog.Logger) *Service {
	wa, err := newWebAuthn(cfg.BaseURL)
	if err != nil {
		panic(fmt.Sprintf("webauthn for %s: %v", cfg.BaseURL, err)) // config validated the URL
	}
	s := &Service{db: gdb, dir: dir, hasher: hasher, throttle: NewThrottle(), mailer: mailer, cfg: cfg, log: log, now: time.Now, wa: wa}
	dir.UserInactive = append(dir.UserInactive, func(tx *gorm.DB, userID uuid.UUID) error {
		if err := endCodes(tx, userID); err != nil {
			return err
		}
		if err := endRemembered(tx, userID, nil); err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&Session{}).Error
	})
	dir.PasswordlessOff = append(dir.PasswordlessOff, func(tx *gorm.DB) error {
		// Factors list the password first, when it was used.
		if err := tx.Where("factors NOT LIKE ?", directory.FactorPassword+"%").Delete(&Remembered{}).Error; err != nil {
			return err
		}
		return tx.Where("factors NOT LIKE ?", directory.FactorPassword+"%").Delete(&Session{}).Error
	})
	dir.EmailChanged = endCodes
	// A deleted client's sessions go with it, as its grants do by their foreign key.
	dir.ClientRemoved = append(dir.ClientRemoved, func(tx *gorm.DB, clientID uuid.UUID) error {
		return tx.Where("app = ?", clientID.String()).Delete(&Session{}).Error
	})
	return s
}

// ts is the current time in the storage convention.
func (s *Service) ts() time.Time { return db.UTC(s.now()) }

// url is an absolute URL on the idp, built from IDP_BASE_URL.
func (s *Service) url(pathAndQuery string) string { return s.cfg.BaseURL + pathAndQuery }

// newToken returns 256 random bits in base64url and the hex SHA-256 under which it is stored.
func newToken() (token, hash string) {
	token = kek.Token()
	return token, kek.Hash(token)
}

func actorOf(u directory.User) directory.Actor { return directory.Actor{ID: u.ID, Name: u.Username} }

// storedHash reads the user's password hash, "" when none is set.
func storedHash(tx *gorm.DB, userID uuid.UUID) (string, error) {
	var c credential
	if err := tx.Where("id = ?", userID).Take(&c).Error; err != nil {
		return "", err
	}
	if c.PasswordHash == nil {
		return "", nil
	}
	return *c.PasswordHash, nil
}

// Outcome is a successful sign-in step: a new session's cookie, and the remembered cookie when the
// sign-in made the browser's remembered sign-in; or the sealed flow and the page that continues it
// (Next*).
type Outcome struct {
	Cookie   string
	Remember string
	Flow     string
	Next     string
}

// Login checks a username or email and password. For a user without a second factor the flow
// continues as finish decides; for one with a second factor it continues at the held-factor step,
// remembering ret. Every failure is ErrBadCredentials and costs one
// Argon2id run; a throttled attempt is a *ThrottledError and costs none. flow, the name step's
// flow ("" for none), carries an enrolment link's wish and signed-in user: another user's right
// password is a failure.
func (s *Service) Login(ctx context.Context, flow, login, password, ret string, requester Requester, prevCookie string) (Outcome, error) {
	carry := s.carried(flow)
	// Lengths first (request-limits design Decision 3): an empty or over-long name names no
	// account, so it is counted on the address only and never folded; an over-long password is a
	// wrong one, counted on the name like any other. Neither is folded, hashed or (the name) looked
	// up, and the dummy verification below keeps the failure's shape.
	acct, addr := "", AddrKey(requester.Addr)
	if login != "" && utf8.RuneCountInString(login) <= directory.MaxLogin {
		acct = "login:" + db.Key(login)
	} else {
		login = ""
	}
	// An over-long password is never hashed and its stored hash never read; the name is still
	// looked up, as for any wrong password, so that the failure targets the user it names
	// (sign-in-statistics design.md Decision 14).
	tooLong := utf8.RuneCountInString(password) > MaxPasswordLen
	if tooLong {
		password = ""
	}
	// The user a refusal names, looked up for the first refusal of an episode only, and the same
	// way for known and unknown names.
	named := func() *directory.User {
		if u, err := s.dir.UserByLogin(ctx, login); err == nil {
			return &u
		}
		return nil
	}
	if err := s.admit(ctx, stepPassword, acct, addr, named); err != nil {
		return Outcome{}, err
	}
	var hash string
	u, err := s.dir.UserByLogin(ctx, login)
	known := err == nil
	switch {
	case errors.Is(err, directory.ErrNotFound):
	case err != nil:
		return Outcome{}, err
	case tooLong: // the dummy verification below, as for an unknown name
	default:
		if hash, err = storedHash(s.db.WithContext(ctx), u.ID); err != nil {
			return Outcome{}, err
		}
	}
	ok, rehash, err := s.hasher.Verify(ctx, password, hash)
	ok = ok && !tooLong
	if errors.Is(err, ErrUnknownPepper) {
		s.log.ErrorContext(ctx, ErrUnknownPepper.Error(), "user_id", u.ID)
	} else if err != nil {
		return Outcome{}, err
	}
	// Active minus approval, written out: the one place that tells an awaiting user apart
	// (self-signup design.md Decision 12), and only after the right password.
	now := s.now()
	if carry.X != uuid.Nil && known && u.ID != carry.X {
		ok = false
	}
	if !ok || !u.Enabled || (u.ExpiresAt != nil && !u.ExpiresAt.After(now)) {
		// One event for known and unknown names alike; an unknown name is not recorded.
		var target *directory.User
		reason := "unknown"
		switch {
		case !known:
		case !ok:
			target, reason = &u, "password"
		default:
			target, reason = &u, "inactive"
		}
		s.failed(ctx, stepPassword, target, map[string]any{"reason": reason})
		return Outcome{}, ErrBadCredentials
	}
	s.throttle.Succeeded(acct, addr)
	if u.Awaiting() {
		// The right password, but the visitor does not get in: a failure for the trail and the
		// counts (sign-in-statistics design.md Decision 2).
		s.failed(ctx, stepPassword, &u, map[string]any{"reason": "awaiting_approval"})
		return Outcome{}, ErrAwaitingApproval
	}
	s.count(stepPassword, "success")
	if rehash {
		hash = s.rehash(ctx, u, password, hash)
	}
	gdb := s.db.WithContext(ctx)
	stamp, cur, err := stampAndHash(gdb, u.ID)
	if err != nil {
		return Outcome{}, err
	}
	if cur != hash {
		return Outcome{}, ErrBadCredentials // the password changed since it was checked
	}
	st := flowState{
		F: uuid.Must(uuid.NewV7()), N: padName(login), U: u.ID, S: stamp, V: viaPassword, R: ret,
		A: "pwd", L: directory.FactorPassword, T: s.ts().UnixMicro(), E: carry.E, X: carry.X, B: carry.B, Q: carry.Q, D: carry.D, O: carry.O,
	}
	applyChoice(&st, requester.Choice, requester.Device)
	has, err := HasSecondFactor(gdb, u.ID)
	if err != nil {
		return Outcome{}, err
	}
	if has {
		st.K = flowHeld
		tok, err := s.sealFlow(st)
		return Outcome{Flow: tok, Next: NextHeld}, err
	}
	return s.finish(ctx, u, st, requester, prevCookie)
}

// rehash replaces old with a hash under the current pepper and parameters, unless the stored
// hash changed in the meantime. It returns the hash now stored as far as it knows.
func (s *Service) rehash(ctx context.Context, u directory.User, password, old string) string {
	h, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return old
	}
	written := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&credential{}).Where("id = ? AND password_hash = ?", u.ID, old).Update("password_hash", h)
		if res.Error != nil || res.RowsAffected != 1 {
			return res.Error
		}
		written = true
		return s.dir.Record(tx, actorOf(u), "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": "rehash"})
	})
	if err != nil {
		s.log.ErrorContext(ctx, "password rehash failed", "user_id", u.ID, "error", err)
		return old
	}
	if written {
		return h
	}
	return old
}

// methods are how a sign-in authenticated: the methods (amr), the kind of its passkey answer
// (for the sign-in event only), the factor kinds it proved, and whether it is a step-up of an
// existing session.
type methods struct {
	AMR, Passkeys string
	Factors       directory.Factors
	StepUp        bool
	ProvedAt      time.Time // when a held factor was last proved or enrolled; zero for never
}

// errNoFirstFactor refuses a session without a password or a passkey alone among its factor
// kinds: no code path may create one (sign-in-methods design.md Decision 2).
var errNoFirstFactor = errors.New("auth: a sign-in without a first factor")

// appOf is the application of the return target ret: the App hook's answer.
func (s *Service) appOf(ctx context.Context, ret string) (string, error) {
	return s.App(ctx, ret)
}

// appLabel is how the audit trail and My profile name an application: "profile", "admin", or
// the client's client id; "" for a client that no longer exists.
func appLabel(tx *gorm.DB, app string) (string, error) {
	switch app {
	case AppProfile:
		return AppProfile, nil
	case directory.AdminClientID.String():
		return "admin", nil
	}
	id, err := uuid.Parse(app)
	if err != nil {
		return "", nil
	}
	o, err := directory.Locate(tx, id)
	if errors.Is(err, directory.ErrNotFound) {
		return "", nil
	}
	return o.Name, err
}

// AppLabel is appLabel for the self-service API.
func (s *Service) AppLabel(ctx context.Context, app string) (string, error) {
	return appLabel(s.db.WithContext(ctx), app)
}

// alive reports whether sess is within its idle and absolute limits at now.
func (s *Service) alive(sess Session, now time.Time) bool {
	return now.Before(sess.ExpiresAt) && now.Before(sess.LastSeenAt.Add(s.cfg.IdleTimeout))
}

// cookieHash is the hash a cookie value is looked up by, "" for a value that cannot be a browser
// token.
func cookieHash(cookie string) string {
	if cookie == "" || !utf8.ValidString(cookie) || len(cookie) > 100 {
		return ""
	}
	return kek.Hash(cookie)
}

// completeLogin makes the session for the application of the return target ret of a user who
// authenticated with m at authTime, provided their credential stamp is still stamp ("" is no
// check: a step-up, a sign-up), the user's row locked first (per-app-sign-ins design.md Decisions
// 3, 4). A valid session of the same user for that application in the browser of prevCookie is
// updated in place and keeps its id (a step-up keeps its authentication time and maximum age);
// any other session for it there ends and a new one is made. The browser gets a new token, under
// which its other sessions of the same user stay; its sessions of other users end. before, when
// not nil, runs first in the same transaction (a credential write), told the session that stays
// (nil: none yet). A changed stamp is ErrBadCredentials. o says what the sign-in does with the
// browser's remembered sign-in in the same transaction (remember-me design.md Decisions 4, 9, 10):
// make it, write gained factor kinds into it, or, for a resume of it, slide it and record
// remember.resume in place of signin.success.
func (s *Service) completeLogin(ctx context.Context, u directory.User, stamp string, m methods, authTime time.Time, ret string, requester Requester, prevCookie string, before func(tx *gorm.DB, keep *uuid.UUID) error, o rememberOpts) (signedIn, error) {
	if !m.Factors.FirstFactor() {
		return signedIn{}, errNoFirstFactor
	}
	app, err := s.appOf(ctx, ret)
	if err != nil {
		return signedIn{}, err
	}
	var remember string
	amr := m.AMR
	token, th := newToken()
	now := s.ts()
	ua := []rune(strings.ToValidUTF8(requester.UserAgent, ""))
	if len(ua) > 255 {
		ua = ua[:255]
	}
	ip := ""
	if requester.Addr.IsValid() {
		ip = requester.Addr.Unmap().WithZone("").String()
	}
	sess := Session{
		ID: uuid.Must(uuid.NewV7()), TokenHash: th, App: app, UserID: u.ID, AuthTime: db.UTC(authTime), AMR: amr, Factors: m.Factors,
		LastSeenAt: now, ExpiresAt: now.Add(s.cfg.MaxAge), IP: ip, UserAgent: string(ua),
	}
	if !m.ProvedAt.IsZero() {
		p := db.UTC(m.ProvedAt)
		sess.ProvedAt = &p
	}
	old := cookieHash(prevCookie)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if stamp != "" {
			if err := lockUser(tx, u.ID); err != nil {
				return err
			}
			if err := s.stampMatches(tx, u.ID, stamp); errors.Is(err, ErrPendingInvalid) {
				return ErrBadCredentials
			} else if err != nil {
				return err
			}
		}
		// The browser's session for this application: kept when it is the same user's and valid,
		// never revived when it ended (review L3).
		var existing []Session
		if old != "" {
			if err := tx.Where("token_hash = ? AND app = ?", old, app).Limit(1).Find(&existing).Error; err != nil {
				return err
			}
		}
		var keep *uuid.UUID
		if len(existing) == 1 && existing[0].UserID == u.ID && s.alive(existing[0], now) {
			keep = &existing[0].ID
		}
		if keep != nil && o.resume != nil {
			// A resume never overwrites the remembered user's valid session (design.md Decision 5).
			return errResumeStepUp
		}
		if before != nil {
			if err := before(tx, keep); err != nil {
				return err
			}
		}
		if old != "" {
			// Another user's sessions in this browser end (review H1); this user's move to the new
			// token, so that the old value names nothing.
			if err := tx.Where("token_hash = ? AND user_id <> ?", old, u.ID).Delete(&Session{}).Error; err != nil {
				return err
			}
			if len(existing) == 1 && keep == nil {
				if err := tx.Where("id = ?", existing[0].ID).Delete(&Session{}).Error; err != nil {
					return err
				}
			}
			if err := tx.Model(&Session{}).Where("token_hash = ? AND user_id = ?", old, u.ID).Update("token_hash", th).Error; err != nil {
				return err
			}
		}
		made := false
		if keep != nil {
			// Updated only while it is still under this browser's old or new token: a sign-in in
			// another tab that moved it to its own token meanwhile keeps it, and this sign-in makes
			// a new session under its token instead of updating one its cookie would not name.
			upd := map[string]any{"token_hash": th, "amr": amr, "factors": m.Factors, "proved_at": sess.ProvedAt,
				"last_seen_at": now, "ip": sess.IP, "user_agent": sess.UserAgent}
			if !m.StepUp {
				upd["auth_time"], upd["expires_at"] = sess.AuthTime, sess.ExpiresAt
			}
			res := tx.Model(&Session{}).Where("id = ? AND token_hash IN ?", *keep, []string{old, th}).Updates(upd)
			if res.Error != nil {
				return res.Error
			}
			made, sess.ID = res.RowsAffected == 1, *keep
			if !made {
				// MySQL counts changed rows, not matched ones: a row already holding every value
				// (the same second) is still this browser's when it is under the new token now.
				var n int64
				if err := tx.Model(&Session{}).Where("id = ? AND token_hash = ?", *keep, th).Count(&n).Error; err != nil {
					return err
				}
				made = n == 1
			}
		}
		if !made {
			if keep != nil {
				sess.ID = uuid.Must(uuid.NewV7()) // ended or moved meanwhile by another request
			}
			if err := tx.Create(&sess).Error; err != nil {
				return err
			}
		}
		// Every sign-in but a step-up is the user's last sign-in (last-use-timestamps design.md
		// Decision 1); updated_at is left alone, as by a credential write. It also makes the
		// network it came from known, or refreshes it: a resume reaches here only after passing
		// the network check (known-browser design.md).
		if !m.StepUp {
			cols := map[string]any{"last_sign_in_at": now}
			// A language picked on the page becomes the user's (i18n-sign-in design.md Decision 6):
			// not audited, updated_at left alone, like the last sign-in.
			if requester.Picked != "" && requester.Picked != u.Locale {
				cols["locale"] = requester.Picked
			}
			if err := tx.Model(&credential{}).Where("id = ?", u.ID).Updates(cols).Error; err != nil {
				return err
			}
			if err := s.learnNetwork(tx, u.ID, requester.Addr, now); err != nil {
				return err
			}
		}
		// A session never exists without its event (sign-in-statistics design.md Decision 2).
		label, err := appLabel(tx, app)
		if err != nil {
			return err
		}
		if o.resume != nil {
			// A resume is not a sign-in (remember-me design.md Decision 9).
			if err := s.slideRemembered(tx, *o.resume, sess); err != nil {
				return err
			}
			return s.dir.Record(tx, actorOf(u), "remember.resume", u.ID, directory.KindUser, nil, map[string]any{"app": label})
		}
		detail := map[string]any{"amr": amr, "factors": string(m.Factors), "app": label}
		if m.Passkeys != "" {
			detail["passkeys"] = m.Passkeys
		}
		if m.StepUp {
			detail["step_up"] = true
		}
		if err := s.dir.Record(tx, actorOf(u), "signin.success", u.ID, directory.KindUser, nil, detail); err != nil {
			return err
		}
		switch {
		case o.key != nil:
			remember, err = s.makeRemembered(tx, u, sess, o.key, o.device, requester, label)
			return err
		case o.upgrade != nil:
			return s.upgradeRemembered(tx, u, requester, *o.upgrade)
		}
		return nil
	})
	if err != nil {
		return signedIn{}, err
	}
	if o.resume != nil {
		s.count(stepResume, "success")
	} else {
		s.count("signin", "success")
	}
	return signedIn{Cookie: token, Remember: remember}, nil
}

// signedIn is a completed sign-in: the new browser token and, when the sign-in made the browser's
// remembered sign-in, its cookie value.
type signedIn struct {
	Cookie, Remember string
}

// Session returns the browser's valid session for the application app with its user, nil when
// there is none (per-app-sign-ins design.md Decision 2). A session found ended (idle, too old,
// user inactive) is deleted. The browser's sessions for other applications are not looked at.
func (s *Service) Session(ctx context.Context, cookie, app string) (*Current, error) {
	th := cookieHash(cookie)
	if th == "" {
		return nil, nil
	}
	gdb := s.db.WithContext(ctx)
	var sess Session
	err := gdb.Where("token_hash = ? AND app = ?", th, app).Take(&sess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	now := s.ts()
	u, err := s.dir.User(ctx, sess.UserID)
	if err != nil && !errors.Is(err, directory.ErrNotFound) {
		return nil, err
	}
	if err != nil || !s.alive(sess, now) || !u.Active(now) {
		return nil, gdb.Where("id = ?", sess.ID).Delete(&Session{}).Error
	}
	if now.Sub(sess.LastSeenAt) >= time.Minute {
		sess.LastSeenAt = now
		if err := gdb.Model(&Session{}).Where("id = ?", sess.ID).Update("last_seen_at", now).Error; err != nil {
			return nil, err
		}
	}
	return &Current{Session: sess, User: u}, nil
}

// BrowserHasSession reports whether the browser of cookie holds any valid session, for any
// application, without touching one: an explicit end clears the cookie only when it holds none.
func (s *Service) BrowserHasSession(ctx context.Context, cookie string) (bool, error) {
	th := cookieHash(cookie)
	if th == "" {
		return false, nil
	}
	var rows []Session
	if err := s.db.WithContext(ctx).Select("id").Where("token_hash = ?", th).Find(&rows).Error; err != nil {
		return false, err
	}
	for _, r := range rows {
		if ok, err := s.SessionValid(ctx, r.ID); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// BrowserSessions lists the browser's valid sessions, for every application, without touching
// one: RP-initiated logout naming no client ends them all (oidc-conformance design.md Decision 5).
func (s *Service) BrowserSessions(ctx context.Context, cookie string) ([]Session, error) {
	th := cookieHash(cookie)
	if th == "" {
		return nil, nil
	}
	var rows, out []Session
	if err := s.db.WithContext(ctx).Where("token_hash = ?", th).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		ok, err := s.SessionValid(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// SessionValid reports whether the session id exists and is valid by the rules of Session
// (idle and absolute limits, user active), without touching it: a background check is not the
// user being active.
func (s *Service) SessionValid(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.sessionValid(ctx, id, "")
}

// sessionValid is SessionValid for a session of the application app ("": any).
func (s *Service) sessionValid(ctx context.Context, id uuid.UUID, app string) (bool, error) {
	var sess []Session
	gdb := s.db.WithContext(ctx)
	if err := gdb.Where("id = ?", id).Limit(1).Find(&sess).Error; err != nil || len(sess) == 0 {
		return false, err
	}
	if app != "" && sess[0].App != app {
		return false, nil
	}
	now := s.ts()
	if !s.alive(sess[0], now) {
		return false, nil
	}
	u, err := s.dir.User(ctx, sess[0].UserID)
	if errors.Is(err, directory.ErrNotFound) {
		return false, nil
	}
	return err == nil && u.Active(now), err
}

// UseSession is SessionValid for a use of the session by its user u elsewhere (the admin host),
// the caller having read u and found it active: it checks that the session is u's, for the
// application app and alive, and refreshes last_seen_at at most once a minute, as Session does.
// The write is sent only when the minute has passed (on SQLite any UPDATE takes the writer's
// lock); its condition keeps two requests at once from writing twice.
func (s *Service) UseSession(ctx context.Context, id uuid.UUID, app string, u directory.User) (bool, error) {
	var sess []Session
	gdb := s.db.WithContext(ctx)
	if err := gdb.Where("id = ?", id).Limit(1).Find(&sess).Error; err != nil || len(sess) == 0 {
		return false, err
	}
	now := s.ts()
	if sess[0].App != app || sess[0].UserID != u.ID || !s.alive(sess[0], now) || !u.Active(now) {
		return false, nil
	}
	if sess[0].LastSeenAt.After(now.Add(-time.Minute)) {
		return true, nil
	}
	return true, gdb.Model(&Session{}).
		Where("id = ? AND last_seen_at <= ?", id, now.Add(-time.Minute)).Update("last_seen_at", now).Error
}

// Sessions lists the user's sessions, for every application, newest first.
func (s *Service) Sessions(ctx context.Context, userID uuid.UUID) ([]Session, error) {
	var out []Session
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("auth_time DESC").Find(&out).Error
	return out, err
}

// EndSession ends one of the user's sessions; another user's session id ends nothing. The grants
// made in it are oidc's (oidc.Service.EndSession ends both).
func (s *Service) EndSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	_, err := DeleteSession(s.db.WithContext(ctx), userID, sessionID)
	return err
}

// DeleteSession deletes the user's session sessionID inside tx and reports whether it was the
// user's; another user's session id deletes nothing.
func DeleteSession(tx *gorm.DB, userID, sessionID uuid.UUID) (bool, error) {
	res := tx.Where("id = ? AND user_id = ?", sessionID, userID).Delete(&Session{})
	return res.RowsAffected == 1, res.Error
}

// credentialChanged calls the CredentialChanged hook when it is set; unset (auth without oidc, as
// in auth's own tests), it does nothing.
func (s *Service) credentialChanged(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error {
	if s.CredentialChanged == nil {
		return nil
	}
	return s.CredentialChanged(tx, userID, keep)
}
