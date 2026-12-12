package oidc

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// ErrAdminSignIn is a code the admin sign-in refuses: unknown, used, late, for another client or
// redirect URI, a wrong verifier, a user or session no longer valid, or a session whose last proof
// is older than auth.ProofWindow. The grant is gone.
var ErrAdminSignIn = errors.New("the admin sign-in was refused")

// The admin session's lifetimes (rework-sign-in §5): it ends after AdminIdle without a request and
// AdminMax after it was made.
const (
	AdminIdle = time.Hour
	AdminMax  = 8 * time.Hour
)

// AdminSession is a valid admin session: its user, the admin app's session it was made from, and
// that sign-in's factor kinds.
type AdminSession struct {
	User      directory.User
	SessionID uuid.UUID
	Factors   directory.Factors
}

// AdminSignIn redeems a code of the built-in admin client inside the binary (admin-api design.md
// Decision 6): the checks of the token endpoint's code exchange and a proof of the idp session
// within auth.ProofWindow, then, instead of tokens, a cookie value in the refresh-token format
// whose hash the grant keeps, valid for AdminIdle and at most AdminMax.
func (s *Service) AdminSignIn(ctx context.Context, code, verifier string) (string, error) {
	if code == "" {
		return "", ErrAdminSignIn
	}
	c := *s.admin
	gdb := s.db.WithContext(ctx)
	var gs []grant
	if err := gdb.Where("code_hash = ?", kek.Hash(code)).Limit(1).Find(&gs).Error; err != nil {
		return "", err
	}
	if len(gs) == 0 {
		return "", ErrAdminSignIn
	}
	g := gs[0]
	now := s.ts()
	if g.CodeUsedAt != nil || !now.Before(g.ExpiresAt) || g.ClientID != c.ID || g.RedirectURI != c.RedirectURIs[0] ||
		subtle.ConstantTimeCompare([]byte(s256(verifier)), []byte(g.CodeChallenge)) != 1 {
		return "", s.revoke(ctx, c, g, ErrAdminSignIn)
	}
	ok, meets, _, _, err := s.grantAlive(ctx, c, g)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", s.revoke(ctx, c, g, ErrAdminSignIn)
	}
	proved, err := s.auth.SessionProved(ctx, g.SessionID)
	if err != nil {
		return "", err
	}
	if !meets || !proved {
		return "", s.revoke(ctx, c, g, ErrAdminSignIn)
	}
	cookie := newRefreshToken(g.ID)

	done, err := consume(gdb.Model(&grant{}).
		Where("code_hash = ? AND code_used_at IS NULL AND expires_at > ?", g.CodeHash, now).
		Updates(map[string]any{"code_used_at": now, "refresh_hash": kek.Hash(cookie), "expires_at": now.Add(AdminIdle),
			"max_expires_at": now.Add(AdminMax), "updated_at": now}))
	if err != nil {
		return "", err
	}
	if !done {
		return "", s.revoke(ctx, c, g, ErrAdminSignIn)
	}
	return cookie, nil
}

// adminGrant finds the admin session's grant a cookie value names, nil for none.
func (s *Service) adminGrant(ctx context.Context, cookie string) (*grant, error) {
	id, ok := parseRefreshToken(cookie)
	if !ok {
		return nil, nil
	}
	var gs []grant
	if err := s.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&gs).Error; err != nil || len(gs) == 0 {
		return nil, err
	}
	g := gs[0]
	if g.RefreshHash == nil || subtle.ConstantTimeCompare([]byte(kek.Hash(cookie)), []byte(*g.RefreshHash)) != 1 ||
		g.ClientID != directory.AdminClientID {
		return nil, nil
	}
	return &g, nil
}

// AdminSession returns the admin session a cookie value names, nil when it names none that is
// valid: the grant of the built-in client, used within AdminIdle and made less than AdminMax ago,
// its user admitted and its idp session valid. Each use counts as a use of that idp session and
// moves the idle end on (at most once a minute). meets reports whether the admin session's stored
// factor kinds meet the sign-in setting in force; a session that does not is still found and is
// not revoked (sign-in-policy design.md Decision 8).
func (s *Service) AdminSession(ctx context.Context, cookie string) (sess *AdminSession, meets bool, err error) {
	g, err := s.adminGrant(ctx, cookie)
	if err != nil || g == nil {
		return nil, false, err
	}
	now := s.ts()
	if !now.Before(g.ExpiresAt) {
		return nil, false, nil
	}
	ok, u, _, err := Admitted(s.db.WithContext(ctx), *s.admin, g.UserID, s.now())
	if err != nil || !ok {
		return nil, false, err
	}
	// Only the admin app's session carries an admin session; one made from another application's
	// session (migrated sessions, per-app-sign-ins design.md Decision 14) needs a fresh entry.
	if ok, err := s.auth.UseSession(ctx, g.SessionID, directory.AdminClientID.String()); err != nil || !ok {
		return nil, false, err
	}
	if exp := now.Add(AdminIdle); exp.After(g.ExpiresAt.Add(time.Minute)) {
		if exp.After(g.MaxExpiresAt) {
			exp = g.MaxExpiresAt
		}
		if err := s.db.WithContext(ctx).Model(&grant{}).Where("id = ?", g.ID).
			Updates(map[string]any{"expires_at": exp, "updated_at": now}).Error; err != nil {
			return nil, false, err
		}
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return nil, false, err
	}
	return &AdminSession{User: u, SessionID: g.SessionID, Factors: g.Factors}, pol.Admin().Meets(g.Factors), nil
}

// AdminReplaced ends the admin session the cookie names, if any, without touching the idp
// session's proof: the browser has just entered again, and the old admin session goes with its
// cookie.
func (s *Service) AdminReplaced(ctx context.Context, cookie string) error {
	g, err := s.adminGrant(ctx, cookie)
	if err != nil || g == nil {
		return err
	}
	return s.deleteGrant(ctx, g.ID)
}

// AdminSignOut is the admin app's sign-out (per-app-sign-ins design.md Decision 8). It ends the
// admin session a cookie value names, valid or not, and the admin app's session it was made from,
// with every sign-in made in it; the browser's sessions for other applications stay.
func (s *Service) AdminSignOut(ctx context.Context, cookie string) error {
	g, err := s.adminGrant(ctx, cookie)
	if err != nil || g == nil {
		return err
	}
	if err := s.deleteGrant(ctx, g.ID); err != nil {
		return err
	}
	// The session it was made from ends only when it is the admin app's: another application's
	// (a session migrated with its admin grant) is not the administration's to end.
	var n int64
	if err := s.db.WithContext(ctx).Model(&auth.Session{}).
		Where("id = ? AND app = ?", g.SessionID, directory.AdminClientID.String()).Count(&n).Error; err != nil || n == 0 {
		return err
	}
	return s.EndSession(ctx, g.UserID, g.SessionID)
}
