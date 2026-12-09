// Package oidc is the OpenID Connect provider: client authentication, the client gate, grants
// (authorization codes and refresh tokens), JWT signing with rotating keys, claims, and the
// machine-facing endpoints (discovery, JWKS, token, userinfo, revocation, introspection). The
// browser endpoints /oauth2/authorize and /oauth2/logout live in package web and call this one
// for every protocol decision.
package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// Default lifetimes in seconds, applied where a client's column is NULL.
const (
	defaultAccessTTL      = 300
	defaultOnlineTTL      = 28800
	defaultOfflineIdleTTL = directory.DefaultOfflineIdleTTL
	defaultOfflineMaxTTL  = 7776000
	codeTTL               = 60 * time.Second
)

// Service is the provider.
type Service struct {
	db     *gorm.DB
	dir    *directory.Service
	auth   *auth.Service
	keys   *kek.Keyring
	issuer string
	admin  *directory.Client // the built-in admin client, in both layouts
	log    *slog.Logger
	now    func() time.Time

	mu    sync.Mutex
	cache *keyCache

	discovery []byte
}

// AdminClientSlug is the client id of the built-in admin client.
const AdminClientSlug = "idp-admin"

// New returns the provider for issuer (IDP_BASE_URL) with the built-in admin client, whose
// callback is on adminURL (IDP_ADMIN_URL), or on the issuer when that is "". It subscribes to the
// directory's UserInactive (an inactive user's sign-ins end for good) and PasswordlessOff (passkey
// sign-in switched off), and installs auth's SessionRotated hook (signing in again as the same user
// keeps the browser's sign-ins) and auth's CredentialChanged hook (any password or factor change
// revokes the user's offline sign-ins and admin sessions, but those of the session making the
// change that stays).
func New(gdb *gorm.DB, dir *directory.Service, authn *auth.Service, keys *kek.Keyring, issuer, adminURL string, log *slog.Logger) *Service {
	s := &Service{db: gdb, dir: dir, auth: authn, keys: keys, issuer: issuer, log: log, now: time.Now}
	origin := adminURL
	if origin == "" {
		origin = issuer
	}
	// Public, code flow only, no post-logout redirect (admin-api design.md Decision 6); its
	// grants are admin sessions with lifetimes of their own (admin-session design.md). It has no
	// list of principals: Admitted lets every active user in (client-admission design.md
	// Decision 4).
	s.admin = &directory.Client{
		ID: directory.AdminClientID, FolderID: directory.RootID, Slug: AdminClientSlug, Name: "Administration",
		RedirectURIs: []string{AdminCallback(origin)}, PostLogoutURIs: []string{},
		GrantTypes: directory.GrantAuthorizationCode, SendGroups: true, GroupsFormat: "name",
	}
	s.discovery = discoveryDocument(issuer)
	dir.UserInactive = append(dir.UserInactive, func(tx *gorm.DB, userID uuid.UUID) error {
		return tx.Where("user_id = ?", userID).Delete(&grant{}).Error
	})
	// A grant's factors start with the password exactly when its session was made with it.
	dir.PasswordlessOff = append(dir.PasswordlessOff, func(tx *gorm.DB) error {
		return tx.Where("factors NOT LIKE ?", directory.FactorPassword+"%").Delete(&grant{}).Error
	})
	if authn != nil {
		authn.SessionRotated = func(tx *gorm.DB, oldID, newID, userID uuid.UUID) error {
			return tx.Model(&grant{}).Where("session_id = ? AND user_id = ?", oldID, userID).
				Updates(map[string]any{"session_id": newID, "updated_at": db.UTC(s.now())}).Error
		}
		authn.CredentialChanged = func(tx *gorm.DB, userID uuid.UUID, keep *uuid.UUID) error {
			var gs []grant
			if err := tx.Select("id", "scope", "client_id", "session_id").Where("user_id = ?", userID).Find(&gs).Error; err != nil {
				return err
			}
			var ids []uuid.UUID
			for _, g := range gs {
				// Offline sign-ins all go; admin sessions but those made from the session that
				// makes the change and stays (My profile's removal keeps its own).
				admin := g.ClientID == directory.AdminClientID && (keep == nil || g.SessionID != *keep)
				if g.offline() || admin {
					ids = append(ids, g.ID)
				}
			}
			if len(ids) == 0 {
				return nil
			}
			return tx.Where("id IN ?", ids).Delete(&grant{}).Error
		}
	}
	return s
}

// AdminCallback is the built-in admin client's redirect URI on the origin serving the admin app.
func AdminCallback(origin string) string { return origin + "/admin/login/callback" }

// Client finds a client by client id for the authorization endpoint: the built-in admin client
// first, then the directory's. The other endpoints ask the directory only.
func (s *Service) Client(ctx context.Context, clientID string) (directory.Client, error) {
	if clientID == AdminClientSlug {
		return *s.admin, nil
	}
	return s.dir.ClientBySlug(ctx, clientID)
}

func (s *Service) ts() time.Time { return db.UTC(s.now()) }

func hash(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

func ttl(v *int, def int) time.Duration {
	if v != nil {
		return time.Duration(*v) * time.Second
	}
	return time.Duration(def) * time.Second
}

func accessTTL(c directory.Client) time.Duration { return ttl(c.AccessTokenTTL, defaultAccessTTL) }

// grant is one sign-in of one user to one client: its code while fresh, then the hash of its
// current refresh token. Its id is never exposed outside the refresh token (design.md Decision 8).
type grant struct {
	ID            uuid.UUID         `gorm:"column:id;primaryKey"`
	ClientID      uuid.UUID         `gorm:"column:client_id"`
	UserID        uuid.UUID         `gorm:"column:user_id"`
	SessionID     uuid.UUID         `gorm:"column:session_id"`
	Scope         string            `gorm:"column:scope"`
	Nonce         string            `gorm:"column:nonce"`
	RedirectURI   string            `gorm:"column:redirect_uri"`
	CodeChallenge string            `gorm:"column:code_challenge"`
	CodeHash      string            `gorm:"column:code_hash"`
	CodeUsedAt    *time.Time        `gorm:"column:code_used_at"`
	RefreshHash   *string           `gorm:"column:refresh_hash"`
	AuthTime      time.Time         `gorm:"column:auth_time"`
	AMR           string            `gorm:"column:amr"`
	Factors       directory.Factors `gorm:"column:factors"` // the session's, copied with AMR
	ExpiresAt     time.Time         `gorm:"column:expires_at"`
	MaxExpiresAt  time.Time         `gorm:"column:max_expires_at"`
	CreatedAt     time.Time         `gorm:"column:created_at"`
	UpdatedAt     time.Time         `gorm:"column:updated_at"`
}

func (grant) TableName() string { return "grants" }

func (g grant) offline() bool { return hasScope(g.Scope, "offline_access") }

func hasScope(scope, v string) bool {
	for f := range strings.FieldsSeq(scope) {
		if f == v {
			return true
		}
	}
	return false
}

// requirementFor is the effective requirement of the client c under the sign-in setting pol
// (sign-in-requirement design.md Decision 4): the admin app's for the built-in admin client, the
// setting tightened by the client's columns for any other. Every judgement goes through it, so
// that none can forget the admin case.
func requirementFor(pol directory.SignInPolicy, c directory.Client) directory.Requirement {
	if c.ID == directory.AdminClientID {
		return pol.Admin()
	}
	return pol.For(c.Req)
}

// acr is the acr claim of a grant of the client c under the sign-in setting pol: from its factor
// kinds, never its methods, under c's requirement now.
func (g grant) acr(pol directory.SignInPolicy, c directory.Client) string {
	return requirementFor(pol, c).ACR(g.Factors)
}
