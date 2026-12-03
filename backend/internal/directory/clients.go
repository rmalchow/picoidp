package directory

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"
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
	maxURIs, maxURILen             = 20, 512
	maxSlug                        = 64
)

// Client is an OIDC client. Slug is the protocol's client_id; ID is the object id. Slug and
// Confidential are fixed at creation.
type Client struct {
	ID             uuid.UUID `gorm:"column:id;primaryKey"`
	FolderID       uuid.UUID `gorm:"column:folder_id"`
	Slug           string    `gorm:"column:slug"`
	Name           string    `gorm:"column:name"`
	Confidential   bool      `gorm:"column:confidential"`
	SecretHash     *string   `gorm:"column:secret_hash"`
	Restricted     bool      `gorm:"column:restricted"`
	RedirectURIs   []string  `gorm:"column:redirect_uris;serializer:json"`
	PostLogoutURIs []string  `gorm:"column:post_logout_uris;serializer:json"`
	GrantTypes     string    `gorm:"column:grant_types"` // space-separated, canonical order
	LaunchURL      string    `gorm:"column:launch_url"`
	GroupsClaim    string    `gorm:"column:groups_claim"`  // "client" or "all"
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

// ClientGroup admits a group to a restricted client.
type ClientGroup struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	ClientID  uuid.UUID `gorm:"column:client_id"`
	GroupID   uuid.UUID `gorm:"column:group_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (ClientGroup) TableName() string { return "client_groups" }

// ClientInput are the settings of a new client. Empty GroupsClaim and GroupsFormat mean
// "client" and "name"; nil lifetimes mean the defaults.
type ClientInput struct {
	Slug           string
	Name           string
	Confidential   bool
	Restricted     bool
	RedirectURIs   []string
	PostLogoutURIs []string
	GrantTypes     []string
	LaunchURL      string
	GroupsClaim    string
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
	Restricted     *bool
	RedirectURIs   *[]string
	PostLogoutURIs *[]string
	GrantTypes     *[]string
	LaunchURL      *string
	GroupsClaim    *string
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

func validateSlug(v string) error {
	const f = "client_id"
	if v == "" {
		return invalid(f, "required")
	}
	if len(v) > maxSlug {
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
	if len(v) > maxURILen || strings.IndexFunc(v, func(r rune) bool { return unicode.IsSpace(r) || isCcCf(r) }) >= 0 {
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
	case c.Allows(GrantAuthorizationCode) && len(c.RedirectURIs) == 0:
		return invalid("redirect_uris", "authorization_code needs at least one redirect URI")
	}
	if c.GroupsClaim != "client" && c.GroupsClaim != "all" {
		return invalid("groups_claim", `must be "client" or "all"`)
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
	"name", "restricted", "redirect_uris", "post_logout_uris", "grant_types", "launch_url", "groups_claim",
	"groups_format", "access_token_ttl", "online_ttl", "offline_idle_ttl", "offline_max_ttl", "updated_at",
}

func clientAttrs(c *Client) map[string]any {
	return map[string]any{
		"client_id": c.Slug, "name": c.Name, "confidential": c.Confidential, "restricted": c.Restricted,
		"redirect_uris": c.RedirectURIs, "post_logout_uris": c.PostLogoutURIs, "grant_types": c.GrantTypes,
		"launch_url": c.LaunchURL, "groups_claim": c.GroupsClaim, "groups_format": c.GroupsFormat,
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
		ID: uuid.Must(uuid.NewV7()), FolderID: folderID, Slug: in.Slug, Name: in.Name,
		Confidential: in.Confidential, Restricted: in.Restricted,
		RedirectURIs: orEmpty(in.RedirectURIs), PostLogoutURIs: orEmpty(in.PostLogoutURIs),
		GrantTypes: canonicalGrantTypes(in.GrantTypes), LaunchURL: in.LaunchURL,
		GroupsClaim: or(in.GroupsClaim, "client"), GroupsFormat: or(in.GroupsFormat, "name"),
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
		if p.Restricted != nil && *p.Restricted != c.Restricted {
			changes["restricted"] = [2]any{c.Restricted, *p.Restricted}
			c.Restricted = *p.Restricted
		}
		setList("redirect_uris", &c.RedirectURIs, p.RedirectURIs)
		setList("post_logout_uris", &c.PostLogoutURIs, p.PostLogoutURIs)
		if p.GrantTypes != nil {
			gt := canonicalGrantTypes(*p.GrantTypes)
			setStr("grant_types", &c.GrantTypes, &gt)
		}
		setStr("launch_url", &c.LaunchURL, p.LaunchURL)
		setStr("groups_claim", &c.GroupsClaim, p.GroupsClaim)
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
		c.UpdatedAt = s.ts()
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

// DeleteClient deletes a client and, through the foreign keys, its admitted groups and every
// sign-in to it.
func (s *Service) DeleteClient(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		var c Client
		if err := takeClient(tx, &c, id); err != nil {
			return err
		}
		if err := tx.Delete(&Client{}, "id = ?", id).Error; err != nil {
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

// SetClientGroups replaces the groups admitted to a client.
func (s *Service) SetClientGroups(ctx context.Context, actor Actor, clientID uuid.UUID, groupIDs []uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var c Client
		if err := takeClient(tx, &c, clientID); err != nil {
			return err
		}
		ids := slices.Compact(slices.SortedFunc(slices.Values(groupIDs), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }))
		want, err := groupsByID(tx, ids)
		if err != nil {
			return err
		}
		if len(want) != len(ids) {
			return ErrNotFound
		}
		have, err := clientGroups(tx, clientID)
		if err != nil {
			return err
		}
		var added, removed []string
		now := s.ts()
		for _, g := range want {
			if !slices.ContainsFunc(have, func(h Group) bool { return h.ID == g.ID }) {
				added = append(added, g.Name)
				if err := tx.Create(&ClientGroup{ID: uuid.Must(uuid.NewV7()), ClientID: clientID, GroupID: g.ID, CreatedAt: now}).Error; err != nil {
					return err
				}
			}
		}
		for _, h := range have {
			if !slices.ContainsFunc(want, func(g Group) bool { return h.ID == g.ID }) {
				removed = append(removed, h.Name)
				if err := tx.Delete(&ClientGroup{}, "client_id = ? AND group_id = ?", clientID, h.ID).Error; err != nil {
					return err
				}
			}
		}
		if len(added)+len(removed) == 0 {
			return nil
		}
		return s.record(tx, actor, "client.groups", c.ID, KindClient, nil, map[string]any{
			"client_id": c.Slug, "added": orEmpty(added), "removed": orEmpty(removed),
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
	var c Client
	err := s.db.WithContext(ctx).Where("slug = ? AND id <> ?", slug, AdminClientID).Take(&c).Error
	return c, mapErr(err, ErrNotFound)
}

// ClientGroups returns the groups admitted to a client, by name.
func (s *Service) ClientGroups(ctx context.Context, clientID uuid.UUID) ([]Group, error) {
	return clientGroups(s.db.WithContext(ctx), clientID)
}

func clientGroups(tx *gorm.DB, clientID uuid.UUID) ([]Group, error) {
	var ids []uuid.UUID
	if err := tx.Model(&ClientGroup{}).Where("client_id = ?", clientID).Pluck("group_id", &ids).Error; err != nil {
		return nil, err
	}
	return groupsByID(tx, ids)
}

// unadmitGroup removes a group being deleted from every client admitting it, recording one
// client.groups event per client. It never changes Restricted.
func (s *Service) unadmitGroup(tx *gorm.DB, actor Actor, g Group) error {
	var cs []Client
	if err := tx.Where("id IN (?)", tx.Model(&ClientGroup{}).Select("client_id").Where("group_id = ?", g.ID)).Find(&cs).Error; err != nil {
		return err
	}
	if err := tx.Delete(&ClientGroup{}, "group_id = ?", g.ID).Error; err != nil {
		return err
	}
	for _, c := range cs {
		if err := s.record(tx, actor, "client.groups", c.ID, KindClient, nil, map[string]any{
			"client_id": c.Slug, "added": []string{}, "removed": []string{g.Name}, "reason": "group deleted",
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
