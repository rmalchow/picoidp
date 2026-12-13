package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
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

// grantRef is the reference a user's access token carries to its grant: a keyed hash of the grant
// id, so that the id itself stays in no token (userinfo-hardening design.md Decision 2).
func (s *Service) grantRef(id uuid.UUID) string {
	return b64.EncodeToString(s.keys.HMAC(kek.GrantRef, id[:])[:16])
}

// grantExists reports whether the grant of verified user access token cl, of client c, still
// exists: a revoked grant (code reuse, revocation, sign-out, consent withdrawn) ends its access
// tokens at once, and so does the end of an online grant's session (deleted, idle or expired), as
// refresh already judges it. The candidates are the grants of the token's session and client (one
// indexed lookup), matched by reference. A token without a reference was issued before references
// existed and is judged as before (userinfo-hardening design.md Decision 3).
func (s *Service) grantExists(ctx context.Context, cl claims, c directory.Client) (bool, error) {
	if cl.GrantRef == "" {
		return true, nil
	}
	sid, err := uuid.Parse(cl.SID)
	if err != nil {
		return false, nil
	}
	var gs []grant
	if err := s.db.WithContext(ctx).Select("id", "scope").Where("session_id = ? AND client_id = ?", sid, c.ID).Find(&gs).Error; err != nil {
		return false, err
	}
	for _, g := range gs {
		if subtle.ConstantTimeCompare([]byte(s.grantRef(g.ID)), []byte(cl.GrantRef)) == 1 {
			if g.offline() {
				return true, nil
			}
			return s.auth.SessionValid(ctx, sid)
		}
	}
	return false, nil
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
		end := g.CreatedAt.Add(onlineTTL)
		return end, end
	}
	maxExp = g.MaxExpiresAt
	if g.CodeUsedAt == nil {
		maxExp = now.Add(offlineMaxTTL)
	}
	exp = now.Add(offlineIdleTTL)
	if exp.After(maxExp) {
		exp = maxExp
	}
	return exp, maxExp
}

// EndSession is every explicit end of a session (per-app-sign-ins design.md Decision 9): the
// user's session sessionID and every sign-in made in it, offline ones and admin sessions included,
// end in one transaction. Another user's session id ends nothing and revokes nothing.
func (s *Service) EndSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ended, err := auth.DeleteSession(tx, userID, sessionID)
		if err != nil || !ended {
			return err
		}
		return tx.Where("session_id = ? AND user_id = ?", sessionID, userID).Delete(&grant{}).Error
	})
}

// consume runs a conditional update and reports whether exactly one row changed.
func consume(res *gorm.DB) (bool, error) {
	return res.RowsAffected == 1, res.Error
}
