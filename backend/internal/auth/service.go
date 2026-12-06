package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
}

// Requester is what a request tells about the browser.
type Requester struct {
	Addr      netip.Addr
	UserAgent string
}

// Current is a valid session together with its user.
type Current struct {
	Session Session
	User    directory.User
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

	// SessionRotated, when set (by oidc.New), is called inside completeLogin's transaction when a
	// browser signs in again as the same user: its previous session oldID is replaced by newID.
	SessionRotated func(tx *gorm.DB, oldID, newID, userID uuid.UUID) error
	// CredentialChanged, when set (by oidc.New), is called inside the transaction of every password
	// write and factor change; keep, when not nil, is the session that makes the change and stays.
	CredentialChanged func(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error
	// BootstrapUser, set by main, is the user IDP_BOOTSTRAP_ADMIN_USERNAME names; only that user
	// has the bootstrap exemption, never another account that later gets its address (review L8).
	BootstrapUser uuid.UUID
	// Approvers, set by main to access.Holders(write), lists the active users who may approve
	// the new user userID (self-signup design.md Decision 10). Unset, nobody is mailed.
	Approvers func(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	// Need, set by the web layer, is what a sign-in for the return target ret needs: the sign-in
	// setting, with mfa demanded by acr_values, for what the setting governs, else NeedNone. The
	// enrolment step adds what it needs and the user lacks (enrolment-in-sign-in design.md).
	// Unset, nothing is needed.
	Need func(ctx context.Context, ret string) (directory.Need, error)
	// Stats, set by main, counts sign-in events per hour (sign-in-statistics design.md
	// Decision 5). Unset (nil), nothing is counted.
	Stats *stats.Counter

	signupMails   signupMails
	approvalMails approvalMails
}

// New returns the service and sets dir's EndSessions hook, so that disabling a user ends
// their sessions and mail codes, its EndPasswordlessSessions hook (a session's methods start with
// pwd exactly when it was made with the password), and its EmailChanged hook, so that an email
// change ends the user's mail codes.
func New(gdb *gorm.DB, dir *directory.Service, hasher *Hasher, mailer Mailer, cfg Config, log *slog.Logger) *Service {
	wa, err := newWebAuthn(cfg.BaseURL)
	if err != nil {
		panic(fmt.Sprintf("webauthn for %s: %v", cfg.BaseURL, err)) // config validated the URL
	}
	s := &Service{db: gdb, dir: dir, hasher: hasher, throttle: NewThrottle(), mailer: mailer, cfg: cfg, log: log, now: time.Now, wa: wa}
	dir.EndSessions = func(tx *gorm.DB, userID uuid.UUID) error {
		if err := endCodes(tx, userID); err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&Session{}).Error
	}
	dir.EndPasswordlessSessions = func(tx *gorm.DB) error {
		// Factors list the password first, when it was used.
		return tx.Where("factors NOT LIKE ?", directory.FactorPassword+"%").Delete(&Session{}).Error
	}
	dir.EmailChanged = endCodes
	return s
}

func utc(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// ts is the current time in the storage convention.
func (s *Service) ts() time.Time { return utc(s.now()) }

// url is an absolute URL on the idp, built from IDP_BASE_URL.
func (s *Service) url(pathAndQuery string) string { return s.cfg.BaseURL + pathAndQuery }

// newToken returns 256 random bits in base64url and the hex SHA-256 under which it is stored.
func newToken() (token, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, tokenHash(token)
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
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

// Outcome is a successful sign-in step: a new session's cookie; or the sealed flow and the page
// that continues it (Next*).
type Outcome struct {
	Cookie string
	Flow   string
	Next   string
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
		A: "pwd", L: directory.FactorPassword, T: s.ts().UnixMicro(), E: carry.E, X: carry.X,
	}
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

// completeLogin creates the session of a user who authenticated with m at authTime, provided
// their credential stamp is still stamp ("" is no check: a step-up, a sign-up), the user's row
// locked first; before, when not nil, runs first in the same transaction (a password write). It
// deletes the session of prevCookie. A changed stamp is ErrBadCredentials.
func (s *Service) completeLogin(ctx context.Context, u directory.User, stamp string, m methods, authTime time.Time, requester Requester, prevCookie string, before func(tx *gorm.DB) error) (string, error) {
	if !m.Factors.FirstFactor() {
		return "", errNoFirstFactor
	}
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
		ID: uuid.Must(uuid.NewV7()), TokenHash: th, UserID: u.ID, AuthTime: utc(authTime), AMR: amr, Factors: m.Factors,
		LastSeenAt: now, ExpiresAt: now.Add(s.cfg.MaxAge), IP: ip, UserAgent: string(ua),
	}
	if !m.ProvedAt.IsZero() {
		p := utc(m.ProvedAt)
		sess.ProvedAt = &p
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		if before != nil {
			if err := before(tx); err != nil {
				return err
			}
		}
		var prev []Session
		if prevCookie != "" {
			if err := tx.Where("token_hash = ?", tokenHash(prevCookie)).Limit(1).Find(&prev).Error; err != nil {
				return err
			}
		}
		if len(prev) == 1 {
			if err := tx.Where("id = ?", prev[0].ID).Delete(&Session{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&sess).Error; err != nil {
			return err
		}
		// A session never exists without its event (sign-in-statistics design.md Decision 2).
		detail := map[string]any{"amr": amr, "factors": string(m.Factors)}
		if m.Passkeys != "" {
			detail["passkeys"] = m.Passkeys
		}
		if m.StepUp {
			detail["step_up"] = true
		}
		if err := s.dir.Record(tx, actorOf(u), "signin.success", u.ID, directory.KindUser, nil, detail); err != nil {
			return err
		}
		if len(prev) == 1 && prev[0].UserID == u.ID && s.SessionRotated != nil {
			return s.SessionRotated(tx, prev[0].ID, sess.ID, u.ID)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	s.count("signin", "success")
	return token, nil
}

// Session returns the valid session of cookie with its user, nil when there is none. A
// session found ended (idle, too old, user inactive) is deleted.
func (s *Service) Session(ctx context.Context, cookie string) (*Current, error) {
	if cookie == "" || !utf8.ValidString(cookie) || len(cookie) > 100 {
		return nil, nil
	}
	gdb := s.db.WithContext(ctx)
	var sess Session
	err := gdb.Where("token_hash = ?", tokenHash(cookie)).Take(&sess).Error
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
	if err != nil || !now.Before(sess.ExpiresAt) || !now.Before(sess.LastSeenAt.Add(s.cfg.IdleTimeout)) || !u.Active(now) {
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

// SessionValid reports whether the session id exists and is valid by the rules of Session
// (idle and absolute limits, user active), without touching it: a background check is not the
// user being active.
func (s *Service) SessionValid(ctx context.Context, id uuid.UUID) (bool, error) {
	var sess []Session
	gdb := s.db.WithContext(ctx)
	if err := gdb.Where("id = ?", id).Limit(1).Find(&sess).Error; err != nil || len(sess) == 0 {
		return false, err
	}
	now := s.ts()
	if !now.Before(sess[0].ExpiresAt) || !now.Before(sess[0].LastSeenAt.Add(s.cfg.IdleTimeout)) {
		return false, nil
	}
	u, err := s.dir.User(ctx, sess[0].UserID)
	if errors.Is(err, directory.ErrNotFound) {
		return false, nil
	}
	return err == nil && u.Active(now), err
}

// UseSession is SessionValid for a use of the session by its user elsewhere (the admin host): it
// checks the same rules and refreshes last_seen_at at most once a minute, as Session does.
func (s *Service) UseSession(ctx context.Context, id uuid.UUID) (bool, error) {
	ok, err := s.SessionValid(ctx, id)
	if err != nil || !ok {
		return false, err
	}
	now := s.ts()
	return true, s.db.WithContext(ctx).Model(&Session{}).
		Where("id = ? AND last_seen_at <= ?", id, now.Add(-time.Minute)).Update("last_seen_at", now).Error
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	return s.db.WithContext(ctx).Where("id = ?", sessionID).Delete(&Session{}).Error
}

// Sessions lists the user's sessions, newest first.
func (s *Service) Sessions(ctx context.Context, userID uuid.UUID) ([]Session, error) {
	var out []Session
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("auth_time DESC").Find(&out).Error
	return out, err
}

// EndSession ends one of the user's sessions; another user's session id ends nothing.
func (s *Service) EndSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.db.WithContext(ctx).Where("id = ? AND user_id = ?", sessionID, userID).Delete(&Session{}).Error
}

// credentialChanged calls the CredentialChanged hook when it is set; unset (auth without oidc, as
// in auth's own tests), it does nothing.
func (s *Service) credentialChanged(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error {
	if s.CredentialChanged == nil {
		return nil
	}
	return s.CredentialChanged(tx, userID, keep)
}
