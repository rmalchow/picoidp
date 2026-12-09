package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// newRefreshToken is base64url(grant id ‖ 32 random bytes): opaque to the client, and the
// embedded id finds the grant for reuse detection (design.md Decision 8).
func newRefreshToken(grantID uuid.UUID) string {
	b := make([]byte, 48)
	copy(b, grantID[:])
	_, _ = rand.Read(b[16:])
	return b64.EncodeToString(b)
}

// parseRefreshToken returns the grant id a refresh token names.
func parseRefreshToken(t string) (uuid.UUID, bool) {
	b, err := b64.DecodeString(t)
	if len(t) != 64 || err != nil || len(b) != 48 {
		return uuid.Nil, false
	}
	id, err := uuid.FromBytes(b[:16])
	return id, err == nil
}

func s256(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return b64.EncodeToString(h[:])
}

// deleteGrant revokes a sign-in: the whole token family.
func (s *Service) deleteGrant(ctx context.Context, id uuid.UUID) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&grant{}).Error
}

// grantAlive checks what every use of a grant checks: the user is active and admitted, and an
// online grant's session is still valid (alive; when not, the grant is revoked); and the
// grant's stored factor kinds meet the client's effective requirement now (meets; when not, the
// use is refused but the grant kept, sign-in-requirement design.md Decision 4). It returns the user and their groups.
func (s *Service) grantAlive(ctx context.Context, c directory.Client, g grant) (alive, meets bool, u directory.User, groups []directory.Group, err error) {
	ok, u, groups, err := Admitted(s.db.WithContext(ctx), c, g.UserID, s.now())
	if err != nil || !ok {
		return false, false, u, nil, err
	}
	if !g.offline() {
		if ok, err := s.auth.SessionValid(ctx, g.SessionID); err != nil || !ok {
			return false, false, u, nil, err
		}
	}
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return false, false, u, nil, err
	}
	return true, requirementFor(pol, c).Meets(g.Factors), u, groups, nil
}

// refreshExpiry is the end of a refresh token issued now for g.
func refreshExpiry(c directory.Client, g grant, now time.Time) (exp, maxExp time.Time) {
	if !g.offline() {
		end := g.CreatedAt.Add(ttl(c.OnlineTTL, defaultOnlineTTL))
		return end, end
	}
	maxExp = g.MaxExpiresAt
	if g.CodeUsedAt == nil {
		maxExp = now.Add(ttl(c.OfflineMaxTTL, defaultOfflineMaxTTL))
	}
	exp = now.Add(ttl(c.OfflineIdleTTL, defaultOfflineIdleTTL))
	if exp.After(maxExp) {
		exp = maxExp
	}
	return exp, maxExp
}

// EndSessionGrants revokes every sign-in made in a session (RP-initiated logout).
func (s *Service) EndSessionGrants(ctx context.Context, sessionID uuid.UUID) error {
	return s.db.WithContext(ctx).Where("session_id = ?", sessionID).Delete(&grant{}).Error
}

// EndClientGrants revokes the sign-ins of one client made in a session: an application signing
// the user out while the idp session stays.
func (s *Service) EndClientGrants(ctx context.Context, sessionID, clientID uuid.UUID) error {
	return s.db.WithContext(ctx).Where("session_id = ? AND client_id = ?", sessionID, clientID).Delete(&grant{}).Error
}

// consume runs a conditional update and reports whether exactly one row changed.
func consume(res *gorm.DB) (bool, error) {
	return res.RowsAffected == 1, res.Error
}
