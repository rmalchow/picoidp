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
	// CredentialChanged, when set (by oidc.New), is called inside the transaction of a password
	// reset, a password change and the adding of a user's first second factor.
	CredentialChanged func(tx *gorm.DB, userID uuid.UUID) error
	// SignUpScope, set by web.Mount, is the client_id of a return target's sign-up scope ("" for
	// the default). Unset, every sign-up is the default's.
	SignUpScope func(ret string) string
	// Approvers, set by main to access.Holders(write), lists the active users who may approve
	// the new user userID (self-signup design.md Decision 10). Unset, nobody is mailed.
	Approvers func(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	// Stats, set by main, counts sign-in events per hour (sign-in-statistics design.md
	// Decision 5). Unset (nil), nothing is counted.
	Stats *stats.Counter

	signupMails   signupMails
	approvalMails approvalMails
}

// New returns the service and sets dir's EndSessions hook, so that disabling a user ends
// their sessions, and its EmailChanged hook, so that an email change voids a pending reset and
// a pending email verification.
func New(gdb *gorm.DB, dir *directory.Service, hasher *Hasher, mailer Mailer, cfg Config, log *slog.Logger) *Service {
	wa, err := newWebAuthn(cfg.BaseURL)
	if err != nil {
		panic(fmt.Sprintf("webauthn for %s: %v", cfg.BaseURL, err)) // config validated the URL
	}
	s := &Service{db: gdb, dir: dir, hasher: hasher, throttle: NewThrottle(), mailer: mailer, cfg: cfg, log: log, now: time.Now, wa: wa}
	dir.EndSessions = func(tx *gorm.DB, userID uuid.UUID) error {
		return tx.Where("user_id = ?", userID).Delete(&Session{}).Error
	}
	dir.EmailChanged = func(tx *gorm.DB, userID uuid.UUID) error {
		if err := tx.Where("user_id = ?", userID).Delete(&passwordReset{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&emailVerification{}).Error
	}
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

// Outcome is a successful sign-in step: a new session's cookie; or, for a user with a second
// factor after the password, the sealed pending sign-in that the second-factor step continues;
// or, for a user whose email is not verified, the sealed pending verification that the email
// verification step continues (email-verification design.md Decision 3).
type Outcome struct {
	Cookie  string
	Pending string
	Verify  string
}

// Login checks a username or email and password. For a user without a second factor it creates
// a new session, ending the one the request carried (prevCookie, "" if none); for one with a
// second factor it returns a pending sign-in that remembers ret, completed only by a passkey when
// passkeyOnly (asked only then, may be nil) reports that ret's sign-in policy requires one and
// the user has a passkey whose use under that policy reaches second factor (sign-in-policy
// design.md Decision 6, passkey-matrix design.md Decision 5). Every failure is
// ErrBadCredentials and costs one Argon2id run; a throttled attempt is a *ThrottledError and
// costs none.
func (s *Service) Login(ctx context.Context, login, password, ret string, requester Requester, prevCookie string, passkeyOnly func(context.Context) (pol directory.SignInPolicy, required bool, err error)) (Outcome, error) {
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
	fp := sha256.Sum256([]byte(hash))
	has, err := HasSecondFactor(s.db.WithContext(ctx), u.ID)
	if err != nil {
		return Outcome{}, err
	}
	if has {
		st := pendingState{User: u.ID, FP: fp[:], Return: ret}
		if passkeyOnly != nil {
			pol, required, err := passkeyOnly(ctx)
			if err != nil {
				return Outcome{}, err
			}
			if required {
				if st.Passkey, err = s.HasFactor(ctx, u.ID, pol, true); err != nil {
					return Outcome{}, err
				}
			}
		}
		p, err := s.cfg.Keys.Seal(pendingPurpose, st, PendingTTL)
		return Outcome{Pending: p}, err
	}
	return s.finish(ctx, u, &fp, methods{AMR: "pwd"}, ret, requester, prevCookie)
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

// methods are how a sign-in authenticated: the methods (amr), the kinds of its passkey answers,
// and whether it is a step-up of an existing session.
type methods struct {
	AMR, Passkeys string
	StepUp        bool
}

// errNoKind refuses a session naming a passkey without its kind: no code path may create one
// (passkey-matrix design.md Decision 7).
var errNoKind = errors.New("auth: a passkey sign-in without the passkey's kind")

// completeLogin creates the session of a user who authenticated with m at authTime, provided
// their password hash still has the fingerprint fp (SHA-256 of the hash verified); a nil fp is
// no check (a passkey alone, design.md Decision 3; a step-up). It deletes the session of prevCookie.
func (s *Service) completeLogin(ctx context.Context, u directory.User, fp *[32]byte, m methods, authTime time.Time, requester Requester, prevCookie string) (string, error) {
	if hasMethod(m.AMR, "hwk") && m.Passkeys == "" {
		return "", errNoKind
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
		ID: uuid.Must(uuid.NewV7()), TokenHash: th, UserID: u.ID, AuthTime: utc(authTime), AMR: amr, Passkeys: m.Passkeys,
		LastSeenAt: now, ExpiresAt: now.Add(s.cfg.MaxAge), IP: ip, UserAgent: string(ua),
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if fp != nil {
			if h, err := storedHash(tx, u.ID); err != nil {
				return err
			} else if sha256.Sum256([]byte(h)) != *fp {
				return ErrBadCredentials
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
		detail := map[string]any{"amr": amr}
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
func (s *Service) credentialChanged(tx *gorm.DB, userID uuid.UUID) error {
	if s.CredentialChanged == nil {
		return nil
	}
	return s.CredentialChanged(tx, userID)
}

// ChangePassword sets a new password for the signed-in user after checking the current one
// (through the throttle). It ends the user's other sessions, their offline sign-ins to clients
// (those made in the current session included) and their pending reset link.
func (s *Service) ChangePassword(ctx context.Context, cur *Current, current, newPassword string, requester Requester) error {
	if err := CheckNew(newPassword); err != nil {
		return err
	}
	acct, addr := "user:"+cur.User.ID.String(), AddrKey(requester.Addr)
	if err := s.admit(ctx, stepPasswordChange, acct, addr, userOf(cur.User)); err != nil {
		return err
	}
	if utf8.RuneCountInString(current) > MaxPasswordLen {
		return ErrBadCredentials // no stored password is that long; the row is not read
	}
	old, err := storedHash(s.db.WithContext(ctx), cur.User.ID)
	if err != nil {
		return err
	}
	ok, _, err := s.hasher.Verify(ctx, current, old)
	if err != nil && !errors.Is(err, ErrUnknownPepper) {
		return err
	}
	if !ok {
		return ErrBadCredentials
	}
	s.throttle.Succeeded(acct, addr)
	h, err := s.hasher.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	u := cur.User
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&credential{}).Where("id = ? AND password_hash = ?", u.ID, old).Update("password_hash", h)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrBadCredentials
		}
		if err := tx.Where("user_id = ? AND id <> ?", u.ID, cur.Session.ID).Delete(&Session{}).Error; err != nil {
			return err
		}
		if err := s.credentialChanged(tx, u.ID); err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", u.ID).Delete(&passwordReset{}).Error; err != nil {
			return err
		}
		return s.dir.Record(tx, actorOf(u), "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": "change"})
	})
}
