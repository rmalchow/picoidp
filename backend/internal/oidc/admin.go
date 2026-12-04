package oidc

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// ErrAdminSignIn is a code the admin sign-in refuses: unknown, used, late, for another client or
// redirect URI, a wrong verifier, or a user or session no longer valid. The grant is gone.
var ErrAdminSignIn = errors.New("the admin sign-in was refused")

// AdminSession is a valid admin session: its user and the idp session it was signed in through.
type AdminSession struct {
	User      directory.User
	SessionID uuid.UUID
}

// AdminSignIn redeems a code of the built-in admin client inside the binary (admin-api design.md
// Decision 6): the checks of the token endpoint's code exchange, then, instead of tokens, a cookie
// value in the refresh-token format whose hash the grant keeps, valid for the online lifetime.
func (s *Service) AdminSignIn(ctx context.Context, code, verifier string) (string, error) {
	if s.admin == nil || code == "" {
		return "", ErrAdminSignIn
	}
	c := *s.admin
	gdb := s.db.WithContext(ctx)
	var gs []grant
	if err := gdb.Where("code_hash = ?", hash(code)).Limit(1).Find(&gs).Error; err != nil {
		return "", err
	}
	if len(gs) == 0 {
		return "", ErrAdminSignIn
	}
	g := gs[0]
	now := s.ts()
	if g.CodeUsedAt != nil || !now.Before(g.ExpiresAt) || g.ClientID != c.ID || g.RedirectURI != c.RedirectURIs[0] ||
		subtle.ConstantTimeCompare([]byte(s256(verifier)), []byte(g.CodeChallenge)) != 1 {
		return "", s.revoke(ctx, g.ID, ErrAdminSignIn)
	}
	ok, meets, _, _, err := s.grantAlive(ctx, c, g)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", s.revoke(ctx, g.ID, ErrAdminSignIn)
	}
	if !meets {
		return "", ErrAdminSignIn
	}
	cookie := newRefreshToken(g.ID)

	exp, maxExp := refreshExpiry(c, g, now)
	done, err := consume(gdb.Model(&grant{}).
		Where("code_hash = ? AND code_used_at IS NULL AND expires_at > ?", g.CodeHash, now).
		Updates(map[string]any{"code_used_at": now, "refresh_hash": hash(cookie), "expires_at": exp, "max_expires_at": maxExp, "updated_at": now}))
	if err != nil {
		return "", err
	}
	if !done {
		return "", s.revoke(ctx, g.ID, ErrAdminSignIn)
	}
	return cookie, nil
}

// AdminSession returns the admin session a cookie value names, nil when it names none that is
// valid: the grant of the built-in client, unexpired, its user admitted and its idp session valid.
// Each use counts as a use of that idp session. meets reports whether the admin session's
// methods meet the default's sign-in policy; a session that does not is still found (sign-out
// needs it) and is not revoked (sign-in-policy design.md Decision 8).
func (s *Service) AdminSession(ctx context.Context, cookie string) (sess *AdminSession, meets bool, err error) {
	if s.admin == nil {
		return nil, false, nil
	}
	id, ok := parseRefreshToken(cookie)
	if !ok {
		return nil, false, nil
	}
	var gs []grant
	if err := s.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&gs).Error; err != nil || len(gs) == 0 {
		return nil, false, err
	}
	g := gs[0]
	if g.RefreshHash == nil || subtle.ConstantTimeCompare([]byte(hash(cookie)), []byte(*g.RefreshHash)) != 1 ||
		g.ClientID != directory.AdminClientID || !s.ts().Before(g.ExpiresAt) {
		return nil, false, nil
	}
	ok, u, _, err := Admitted(s.db.WithContext(ctx), *s.admin, g.UserID, s.now())
	if err != nil || !ok {
		return nil, false, err
	}
	if ok, err := s.auth.UseSession(ctx, g.SessionID); err != nil || !ok {
		return nil, false, err
	}
	pol, err := s.dir.PolicyFor(ctx, directory.AdminClientID)
	if err != nil {
		return nil, false, err
	}
	return &AdminSession{User: u, SessionID: g.SessionID}, auth.Meets(g.AMR, pol.MFA(), pol.RequirePasskey), nil
}
