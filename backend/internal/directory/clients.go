package directory

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// KindClient is an OIDC client (a relying party), a directory object like a user or group.
const KindClient = "client"

// Grant types a client may be allowed, in their canonical order.
const (
	GrantAuthorizationCode = "authorization_code"
	GrantRefreshToken      = "refresh_token"
	GrantClientCredentials = "client_credentials"
)

var grantTypes = []string{GrantAuthorizationCode, GrantRefreshToken, GrantClientCredentials}

// Lifetime bounds in seconds (design.md Decision 3). The defaults are applied by oidc.
const (
	minAccessTTL, maxAccessTTL     = 60, 3600
	minOnlineTTL, maxOnlineTTL     = 300, 86400
	minOfflineIdle, maxOfflineIdle = 3600, 7776000
	maxOfflineMax                  = 31536000
	DefaultOfflineIdleTTL          = 2592000
	maxURIs, MaxURILen             = 20, 512
	MaxSlug                        = 64
)

// Client is an OIDC client. Slug is the protocol's client_id; ID is the object id. Slug and
// Confidential are fixed at creation.
type Client struct {
	ID             uuid.UUID `gorm:"column:id;primaryKey"`
	FolderID       uuid.UUID `gorm:"column:folder_id"`
	Slug           string    `gorm:"column:slug"`
	Name           string    `gorm:"column:name"`
	NameKey        string    `gorm:"column:name_key"` // Key(Name), for search
	Confidential   bool      `gorm:"column:confidential"`
	SecretHash     *string   `gorm:"column:secret_hash"`
	RedirectURIs   []string  `gorm:"column:redirect_uris;serializer:json"`
	PostLogoutURIs []string  `gorm:"column:post_logout_uris;serializer:json"`
	GrantTypes     string    `gorm:"column:grant_types"` // space-separated, canonical order
	LaunchURL      string    `gorm:"column:launch_url"`
	SendGroups     bool      `gorm:"column:send_groups"`   // groups scope gives the listed groups
	GroupsFormat   string    `gorm:"column:groups_format"` // "name" or "path"
	AccessTokenTTL *int      `gorm:"column:access_token_ttl"`
	OnlineTTL      *int      `gorm:"column:online_ttl"`
	OfflineIdleTTL *int      `gorm:"column:offline_idle_ttl"`
	OfflineMaxTTL  *int      `gorm:"column:offline_max_ttl"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (Client) TableName() string { return "clients" }

// Allows reports whether the client may use grant type gt.
func (c Client) Allows(gt string) bool { return slices.Contains(strings.Fields(c.GrantTypes), gt) }

// ClientPrincipal lists a user, group or folder on a client: the client admits that user, the
// group's members, or the users at or below that folder. PrincipalID has no foreign key; the
// deletes of users, groups and folders remove their rows (unadmit).
type ClientPrincipal struct {
	ClientID      uuid.UUID `gorm:"column:client_id;primaryKey"`
	PrincipalID   uuid.UUID `gorm:"column:principal_id;primaryKey"`
	PrincipalKind string    `gorm:"column:principal_kind"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (ClientPrincipal) TableName() string { return "client_principals" }

// ClientInput are the settings of a new client. Nil SendGroups means true, empty GroupsFormat
// means "name"; nil lifetimes mean the defaults.
type ClientInput struct {
	Slug           string
	Name           string
	Confidential   bool
	RedirectURIs   []string
	PostLogoutURIs []string
	GrantTypes     []string
	LaunchURL      string
	SendGroups     *bool
	GroupsFormat   string
	AccessTokenTTL *int
	OnlineTTL      *int
	OfflineIdleTTL *int
	OfflineMaxTTL  *int
}

// ClientPatch changes the non-nil fields. Slug and Confidential cannot change: a patch that
// sets them to another value is refused naming the field. A lifetime set to a pointer to nil
// means "the default".
type ClientPatch struct {
	Slug           *string
	Confidential   *bool
	Name           *string
	RedirectURIs   *[]string
	PostLogoutURIs *[]string
	GrantTypes     *[]string
	LaunchURL      *string
	SendGroups     *bool
	GroupsFormat   *string
	AccessTokenTTL **int
	OnlineTTL      **int
	OfflineIdleTTL **int
	OfflineMaxTTL  **int
}

// ClientSecretHash is how a client secret is stored and compared: hex SHA-256.
func ClientSecretHash(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

func newSecret() (secret, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret = base64.RawURLEncoding.EncodeToString(b)
	return secret, ClientSecretHash(secret)
}

// canonicalGrantTypes orders and de-duplicates gts; unknown values are kept for validation.
func canonicalGrantTypes(gts []string) string {
	var out []string
	for _, k := range grantTypes {
		if slices.Contains(gts, k) {
			out = append(out, k)
		}
	}
	for _, g := range gts {
		if !slices.Contains(grantTypes, g) {
			return strings.Join(gts, " ") // refused by validation
		}
	}
	return strings.Join(out, " ")
}

// ValidateClientID is the admin API's client_id rule, for settings configuration.
func ValidateClientID(v string) error { return validateSlug(v) }

func validateSlug(v string) error {
	const f = "client_id"
	if v == "" {
		return invalid(f, "required")
	}
	if len(v) > MaxSlug {
		return invalid(f, "too long")
	}
	for i, r := range v {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || i > 0 && (r == '.' || r == '_' || r == '-')
		if !ok {
			return invalid(f, "only a-z, 0-9, '.', '_' and '-', starting with a letter or digit")
		}
	}
	return nil
}

// ValidClientURL checks a redirect, post-logout or launch URL: absolute, no fragment, no user
// information, https, or http for localhost and loopback addresses.
func ValidClientURL(v string) bool {
	if len(v) > MaxURILen || strings.IndexFunc(v, func(r rune) bool { return unicode.IsSpace(r) || isCcCf(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Opaque != "" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.Contains(v, "#") {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		ip := net.ParseIP(h)
		return h == "localhost" || (ip != nil && ip.IsLoopback())
	}
	return false
}

func validateURIs(field string, vs []string) error {
	if len(vs) > maxURIs {
		return invalid(field, "too many entries")
	}
	for _, v := range vs {
		if !ValidClientURL(v) {
			return invalid(field, "each must be an absolute https URL without fragment (http only for localhost)")
		}
	}
	return nil
}

func validateTTL(field string, v *int, lo, hi int) error {
	if v != nil && (*v < lo || *v > hi) {
		return invalid(field, "out of bounds")
	}
	return nil
}

// validateClient checks a client row as it will be stored.
func validateClient(c *Client) error {
	if err := validateSlug(c.Slug); err != nil {
		return err
	}
	if err := validateText("name", c.Name, 1); err != nil {
		return err
	}
	if err := validateURIs("redirect_uris", c.RedirectURIs); err != nil {
		return err
	}
	if err := validateURIs("post_logout_uris", c.PostLogoutURIs); err != nil {
		return err
	}
	if c.LaunchURL != "" && !ValidClientURL(c.LaunchURL) {
		return invalid("launch_url", "must be an absolute https URL without fragment (http only for localhost)")
	}
	gts := strings.Fields(c.GrantTypes)
	switch {
	case len(gts) == 0:
		return invalid("grant_types", "required")
	case slices.ContainsFunc(gts, func(g string) bool { return !slices.Contains(grantTypes, g) }):
		return invalid("grant_types", "unknown grant type")
	case c.Allows(GrantRefreshToken) && !c.Allows(GrantAuthorizationCode):
		return invalid("grant_types", "refresh_token needs authorization_code")
	case c.Allows(GrantClientCredentials) && !c.Confidential:
		return invalid("grant_types", "client_credentials needs a confidential client")
	}
	if c.GroupsFormat != "name" && c.GroupsFormat != "path" {
		return invalid("groups_format", `must be "name" or "path"`)
	}
	if err := validateTTL("access_token_ttl", c.AccessTokenTTL, minAccessTTL, maxAccessTTL); err != nil {
		return err
	}
	if err := validateTTL("online_ttl", c.OnlineTTL, minOnlineTTL, maxOnlineTTL); err != nil {
		return err
	}
	if err := validateTTL("offline_idle_ttl", c.OfflineIdleTTL, minOfflineIdle, maxOfflineIdle); err != nil {
		return err
	}
	idle := DefaultOfflineIdleTTL
	if c.OfflineIdleTTL != nil {
		idle = *c.OfflineIdleTTL
	}
	if err := validateTTL("offline_max_ttl", c.OfflineMaxTTL, idle, maxOfflineMax); err != nil {
		return err
	}
	return nil
}

// clientSettingsCols are the columns UpdateClient writes.
var clientSettingsCols = []string{
	"name", "name_key", "redirect_uris", "post_logout_uris", "grant_types", "launch_url", "send_groups",
	"groups_format", "access_token_ttl", "online_ttl", "offline_idle_ttl", "offline_max_ttl", "updated_at",
}

func clientAttrs(c *Client) map[string]any {
	return map[string]any{
		"client_id": c.Slug, "name": c.Name, "confidential": c.Confidential,
		"redirect_uris": c.RedirectURIs, "post_logout_uris": c.PostLogoutURIs, "grant_types": c.GrantTypes,
		"launch_url": c.LaunchURL, "send_groups": c.SendGroups, "groups_format": c.GroupsFormat,
		"access_token_ttl": c.AccessTokenTTL, "online_ttl": c.OnlineTTL,
		"offline_idle_ttl": c.OfflineIdleTTL, "offline_max_ttl": c.OfflineMaxTTL, "folder_id": c.FolderID,
	}
}

func orEmpty(vs []string) []string {
	if vs == nil {
		return []string{}
	}
	return vs
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func slugConflict(tx *gorm.DB, c *Client) error {
	if found, err := exists(tx, &Client{}, "slug = ? AND id <> ?", c.Slug, c.ID); err != nil {
		return err
	} else if found {
		return &ConflictError{Field: "client_id"}
	}
	return nil
}

// CreateClient creates a client in folderID. For a confidential client it returns the secret,
// which is stored only as a hash and shown nowhere else.
func (s *Service) CreateClient(ctx context.Context, actor Actor, folderID uuid.UUID, in ClientInput) (Client, string, error) {
	c := Client{
		ID: uuid.Must(uuid.NewV7()), FolderID: folderID, Slug: in.Slug, Name: in.Name, NameKey: db.Key(in.Name),
		Confidential: in.Confidential,
		RedirectURIs: orEmpty(in.RedirectURIs), PostLogoutURIs: orEmpty(in.PostLogoutURIs),
		GrantTypes: canonicalGrantTypes(in.GrantTypes), LaunchURL: in.LaunchURL,
		SendGroups: in.SendGroups == nil || *in.SendGroups, GroupsFormat: or(in.GroupsFormat, "name"),
		AccessTokenTTL: in.AccessTokenTTL, OnlineTTL: in.OnlineTTL,
		OfflineIdleTTL: in.OfflineIdleTTL, OfflineMaxTTL: in.OfflineMaxTTL,
	}
	if err := validateClient(&c); err != nil {
		return Client{}, "", err
	}
	var secret string
	if c.Confidential {
		var h string
		secret, h = newSecret()
		c.SecretHash = &h
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var f Folder
		if err := take(tx, &f, folderID); err != nil {
			return err
		}
		if err := slugConflict(tx, &c); err != nil {
			return err
		}
		c.CreatedAt = s.ts()
		c.UpdatedAt = c.CreatedAt
		if err := tx.Create(&c).Error; err != nil {
			return err
		}
		d := clientAttrs(&c)
		d["folder"] = ref(f.ID, f.Name)
		return s.record(tx, actor, "client.create", c.ID, KindClient, nil, d)
	})
	if err != nil {
		return Client{}, "", err
	}
	return c, secret, nil
}

// UpdateClient applies p. The audit event lists each changed field with its old and new value.
func (s *Service) UpdateClient(ctx context.Context, actor Actor, id uuid.UUID, p ClientPatch) (Client, error) {
	var c Client
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := takeClient(tx, &c, id); err != nil {
			return err
		}
		if p.Slug != nil && *p.Slug != c.Slug {
			return invalid("client_id", "cannot be changed")
		}
		if p.Confidential != nil && *p.Confidential != c.Confidential {
			return invalid("confidential", "cannot be changed")
		}
		changes := map[string][2]any{}
		setStr := func(name string, dst *string, v *string) {
			if v != nil && *v != *dst {
				changes[name] = [2]any{*dst, *v}
				*dst = *v
			}
		}
		setList := func(name string, dst *[]string, v *[]string) {
			if v != nil && !slices.Equal(*v, *dst) {
				changes[name] = [2]any{*dst, orEmpty(*v)}
				*dst = orEmpty(*v)
			}
		}
		setTTL := func(name string, dst **int, v **int) {
			if v == nil {
				return
			}
			if (*v == nil) != (*dst == nil) || (*v != nil && **v != **dst) {
				changes[name] = [2]any{*dst, *v}
				*dst = *v
			}
		}
		setStr("name", &c.Name, p.Name)
		setList("redirect_uris", &c.RedirectURIs, p.RedirectURIs)
		setList("post_logout_uris", &c.PostLogoutURIs, p.PostLogoutURIs)
		if p.GrantTypes != nil {
			gt := canonicalGrantTypes(*p.GrantTypes)
			setStr("grant_types", &c.GrantTypes, &gt)
		}
		setStr("launch_url", &c.LaunchURL, p.LaunchURL)
		if p.SendGroups != nil && *p.SendGroups != c.SendGroups {
			changes["send_groups"] = [2]any{c.SendGroups, *p.SendGroups}
			c.SendGroups = *p.SendGroups
		}
		setStr("groups_format", &c.GroupsFormat, p.GroupsFormat)
		setTTL("access_token_ttl", &c.AccessTokenTTL, p.AccessTokenTTL)
		setTTL("online_ttl", &c.OnlineTTL, p.OnlineTTL)
		setTTL("offline_idle_ttl", &c.OfflineIdleTTL, p.OfflineIdleTTL)
		setTTL("offline_max_ttl", &c.OfflineMaxTTL, p.OfflineMaxTTL)
		if len(changes) == 0 {
			return nil
		}
		if err := validateClient(&c); err != nil {
			return err
		}
		c.NameKey, c.UpdatedAt = db.Key(c.Name), s.ts()
		if err := tx.Model(&Client{}).Where("id = ?", c.ID).Select(clientSettingsCols).Updates(&c).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "client.update", c.ID, KindClient, nil, map[string]any{
			"client_id": c.Slug, "changes": changes,
		})
	})
	if err != nil {
		return Client{}, err
	}
	return c, nil
}

// DeleteClient deletes a client, its settings and, through the foreign keys, its list of
// principals and every sign-in to it.
func (s *Service) DeleteClient(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		// A locking read: a plain one would fix MariaDB's snapshot here, and the settings row a
		// theme write commits while this waits for the client's lock would then fail the delete
		// below with "record has changed since last read".
		var c Client
		if err := takeClient(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &c, id); err != nil {
			return err
		}
		if err := tx.Delete(&Client{}, "id = ?", id).Error; err != nil {
			return err
		}
		// Its settings go with it, recorded by client.delete alone (no foreign key: login-theming
		// design.md Decision 1).
		if err := tx.Delete(&Settings{}, "id = ?", id).Error; err != nil {
			return err
		}
		d := clientAttrs(&c)
		if err := s.deleted(tx, id, d); err != nil {
			return err
		}
		return s.record(tx, actor, "client.delete", c.ID, KindClient, nil, d)
	})
}

// RotateClientSecret replaces a confidential client's secret and returns the new one.
func (s *Service) RotateClientSecret(ctx context.Context, actor Actor, id uuid.UUID) (string, error) {
	secret, h := newSecret()
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var c Client
		if err := takeClient(tx, &c, id); err != nil {
			return err
		}
		if !c.Confidential {
			return invalid("confidential", "a public client has no secret")
		}
		if err := tx.Model(&Client{}).Where("id = ?", id).
			Updates(map[string]any{"secret_hash": h, "updated_at": s.ts()}).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "client.secret.rotate", c.ID, KindClient, nil, map[string]any{
			"client_id": c.Slug, "secret": "rotated",
		})
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// principalRef is how a client's principals are named in audit details and answers.
func principalRef(o Object) map[string]any {
	return map[string]any{"id": o.ID, "kind": o.Kind, "name": o.Name}
}

// AddClientPrincipal lists a user, group or folder on a client. Listing one already there changes
// nothing and records nothing. ErrNotFound when the principal does not exist; a client as
// principal is invalid on principal_id.
func (s *Service) AddClientPrincipal(ctx context.Context, actor Actor, clientID, principalID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The tree lock first: principal_id has no foreign key, so no add may commit after a
		// concurrent delete of the principal has unadmitted it (design.md Decision 8).
		if err := LockTree(tx); err != nil {
			return err
		}
		var c Client
		if err := takeClient(tx, &c, clientID); err != nil {
			return err
		}
		if principalID == AdminClientID {
			return invalid("principal_id", "must be a user, a group or a folder")
		}
		o, err := Locate(tx, principalID)
		if err != nil {
			return err
		}
		if o.Kind == KindClient {
			return invalid("principal_id", "must be a user, a group or a folder")
		}
		if found, err := exists(tx, &ClientPrincipal{}, "client_id = ? AND principal_id = ?", clientID, principalID); err != nil || found {
			return err
		}
		if err := tx.Create(&ClientPrincipal{ClientID: clientID, PrincipalID: principalID, PrincipalKind: o.Kind, CreatedAt: s.ts()}).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "client.principals", c.ID, KindClient, &o.ID, map[string]any{
			"client_id": c.Slug, "added": []any{principalRef(o)}, "removed": []any{},
		})
	})
}

// RemoveClientPrincipal takes a principal off a client's list; ErrNotFound when it is not listed.
func (s *Service) RemoveClientPrincipal(ctx context.Context, actor Actor, clientID, principalID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		var c Client
		if err := takeClient(tx, &c, clientID); err != nil {
			return err
		}
		var cp ClientPrincipal
		if err := tx.Where("client_id = ? AND principal_id = ?", clientID, principalID).Take(&cp).Error; err != nil {
			return err // ErrRecordNotFound maps to ErrNotFound
		}
		o, err := Locate(tx, principalID)
		if errors.Is(err, ErrNotFound) {
			o = Object{ID: principalID, Kind: cp.PrincipalKind} // a stray row; take it off all the same
		} else if err != nil {
			return err
		}
		if err := tx.Delete(&ClientPrincipal{}, "client_id = ? AND principal_id = ?", clientID, principalID).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "client.principals", c.ID, KindClient, &o.ID, map[string]any{
			"client_id": c.Slug, "added": []any{}, "removed": []any{principalRef(o)},
		})
	})
}

// Client returns one client.
func (s *Service) Client(ctx context.Context, id uuid.UUID) (Client, error) {
	var c Client
	if id == AdminClientID {
		return c, ErrNotFound
	}
	return c, take(s.db.WithContext(ctx), &c, id)
}

// ClientBySlug finds a client by its client_id.
func (s *Service) ClientBySlug(ctx context.Context, slug string) (Client, error) {
	if slug == "" || len(slug) > MaxSlug || unstorable(slug) {
		return Client{}, ErrNotFound // no client has such a slug; nothing is sent to the database
	}
	var c Client
	err := s.db.WithContext(ctx).Where("slug = ? AND id <> ?", slug, AdminClientID).Take(&c).Error
	return c, mapErr(err, ErrNotFound)
}

// ClientPrincipals returns a client's principals with their kind, name and path (Locate's:
// a folder's own path, a user's or group's LeafPath): folders, then groups, then users, each by
// name.
func (s *Service) ClientPrincipals(ctx context.Context, clientID uuid.UUID) ([]Object, error) {
	tx := s.db.WithContext(ctx)
	var ids []uuid.UUID
	if err := tx.Model(&ClientPrincipal{}).Where("client_id = ?", clientID).Pluck("principal_id", &ids).Error; err != nil {
		return nil, err
	}
	out := make([]Object, 0, len(ids))
	for _, id := range ids {
		o, err := Locate(tx, id)
		if errors.Is(err, ErrNotFound) {
			continue // deleted concurrently; its row goes with that delete
		} else if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	rank := map[string]int{KindFolder: 0, KindGroup: 1, KindUser: 2}
	slices.SortFunc(out, func(a, b Object) int {
		return cmp.Or(cmp.Compare(rank[a.Kind], rank[b.Kind]), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return out, nil
}

// FolderLine returns the ids of the folders from the root down to folderID, both included, read
// from the folder's materialized path.
func FolderLine(tx *gorm.DB, folderID uuid.UUID) ([]uuid.UUID, error) {
	var f Folder
	if err := take(tx, &f, folderID); err != nil {
		return nil, err
	}
	return PathIDs(f.Path)
}

// PathIDs parses a materialized path ("/<root-id>/…/<id>/") into its ids, root first.
func PathIDs(path string) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		id, err := uuid.Parse(seg)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// unadmit removes a user, group or folder being deleted from every client listing it, recording
// one client.principals event per client. An emptied list admits nobody.
func (s *Service) unadmit(tx *gorm.DB, actor Actor, id uuid.UUID, kind, name string) error {
	var cs []Client
	if err := tx.Where("id IN (?)", tx.Model(&ClientPrincipal{}).Select("client_id").Where("principal_id = ?", id)).Find(&cs).Error; err != nil {
		return err
	}
	if err := tx.Delete(&ClientPrincipal{}, "principal_id = ?", id).Error; err != nil {
		return err
	}
	o := Object{ID: id, Kind: kind, Name: name}
	for _, c := range cs {
		if err := s.record(tx, actor, "client.principals", c.ID, KindClient, &o.ID, map[string]any{
			"client_id": c.Slug, "added": []any{}, "removed": []any{principalRef(o)}, "reason": kind + " deleted",
		}); err != nil {
			return err
		}
	}
	return nil
}

// takeClient reads one client by id; the reserved row of the built-in admin client is ErrNotFound.
func takeClient(tx *gorm.DB, c *Client, id uuid.UUID) error {
	if id == AdminClientID {
		return ErrNotFound
	}
	return take(tx, c, id)
}
