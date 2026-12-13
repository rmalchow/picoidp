package directory

import (
	"context"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// Grant types a client may be allowed, in their canonical order.
const (
	GrantAuthorizationCode = "authorization_code"
	GrantRefreshToken      = "refresh_token"
	GrantClientCredentials = "client_credentials"
	// GrantDeviceCode is the device authorization grant (RFC 8628), stored and named by its URN
	// everywhere (device-code design.md Decision 10).
	GrantDeviceCode = "urn:ietf:params:oauth:grant-type:device_code"
)

var grantTypes = []string{GrantAuthorizationCode, GrantRefreshToken, GrantClientCredentials, GrantDeviceCode}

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
// Confidential are fixed at creation. Assembled by the loaders (objects.go).
type Client struct {
	ID             uuid.UUID
	FolderID       uuid.UUID
	Path           string
	Slug           string
	Name           string
	NameKey        string // Key(Name), for search
	Confidential   bool
	SecretHash     *string
	RedirectURIs   []string
	PostLogoutURIs []string
	GrantTypes     string // space-separated, canonical order
	LaunchURL      string
	SendGroups     bool   // groups scope gives the listed groups
	GroupsFormat   string // "name" or "path"
	AskEveryTime   bool   // every authorization request asks for the account (account-choice)
	// ImplicitConsent: its users are never asked for consent (client-consent design.md Decision 4).
	// The built-in admin client carries none: it never asks.
	ImplicitConsent bool
	// RequirePKCE: its authorization requests must carry a code challenge; false only for a
	// confidential client (oidc-conformance design.md Decision 1).
	RequirePKCE    bool
	AccessTokenTTL *int
	OnlineTTL      *int
	OfflineIdleTTL *int
	OfflineMaxTTL  *int
	Logo           string            // "" or LogoUpload + digest; a name an earlier release stored counts as ""
	Req            ClientRequirement // its sign-in requirement; Methods nil for the server's
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Client) TableName() string { return "use directory loaders: Client" }

// LogoUpload prefixes the digest of an uploaded logo in Client.Logo; LogoUploadMarker is how the
// admin API names an upload.
const (
	LogoUpload       = "upload:"
	LogoUploadMarker = "upload"
)

// LogoDigest returns the digest of the client's uploaded logo, "" when it has none.
func (c Client) LogoDigest() string {
	if d, ok := strings.CutPrefix(c.Logo, LogoUpload); ok {
		return d
	}
	return ""
}

// LogoName is the client's logo as the admin API names it: LogoUploadMarker for an upload (the
// digest stays in the URL; client-logos design.md Decision 10), else "": a built-in name an earlier
// release stored counts as no logo (logo-catalogue-frontend design Decision 4).
func (c Client) LogoName() string {
	if c.LogoDigest() != "" {
		return LogoUploadMarker
	}
	return ""
}

// ClientLogo is a client's uploaded logo, re-encoded by NormalizeClientLogo.
type ClientLogo struct {
	ClientID    uuid.UUID `gorm:"column:client_id;primaryKey"`
	ContentType string    `gorm:"column:content_type"`
	Data        []byte    `gorm:"column:data"`
	Digest      string    `gorm:"column:digest"` // hex SHA-256 of Data
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (ClientLogo) TableName() string { return "client_logos" }

// Allows reports whether the client may use grant type gt.
func (c Client) Allows(gt string) bool { return slices.Contains(strings.Fields(c.GrantTypes), gt) }

// ClientPrincipal lists a user, group or folder on a client: the client admits that user, the
// group's members, or the users at or below that folder. Deleting the principal deletes the row
// (a cascade; recordUnadmit records it first).
type ClientPrincipal struct {
	ClientID    uuid.UUID `gorm:"column:client_id;primaryKey"`
	PrincipalID uuid.UUID `gorm:"column:principal_id;primaryKey"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (ClientPrincipal) TableName() string { return "client_principals" }

// ClientInput are the settings of a new client. Nil SendGroups and RequirePKCE mean true, nil
// AskEveryTime and ImplicitConsent false,
// empty GroupsFormat means "name"; nil lifetimes mean the defaults.
type ClientInput struct {
	Slug            string
	Name            string
	Confidential    bool
	RedirectURIs    []string
	PostLogoutURIs  []string
	GrantTypes      []string
	LaunchURL       string
	SendGroups      *bool
	GroupsFormat    string
	AskEveryTime    *bool
	ImplicitConsent *bool
	RequirePKCE     *bool
	Logo            string // must be ""; a logo is uploaded after creation
	AccessTokenTTL  *int
	OnlineTTL       *int
	OfflineIdleTTL  *int
	OfflineMaxTTL   *int
	// The sign-in requirement; SecondFactorMethods empty for the server's.
	RequireSecondFactor, RequireUserVerification, RefusePasskeyAlone, RefuseMailFallback bool
	SecondFactorMethods                                                                  []string
}

// ClientPatch changes the non-nil fields. Slug and Confidential cannot change: a patch that
// sets them to another value is refused naming the field. A lifetime set to null means "the
// default".
type ClientPatch struct {
	Slug            *string
	Confidential    *bool
	Name            *string
	RedirectURIs    *[]string
	PostLogoutURIs  *[]string
	GrantTypes      *[]string
	LaunchURL       *string
	SendGroups      *bool
	GroupsFormat    *string
	AskEveryTime    *bool
	ImplicitConsent *bool
	RequirePKCE     *bool
	Logo            *string // "" (removes the logo) or LogoUploadMarker (keeps an upload)
	AccessTokenTTL  Change[int]
	OnlineTTL       Change[int]
	OfflineIdleTTL  Change[int]
	OfflineMaxTTL   Change[int]
	// The sign-in requirement.
	RequireSecondFactor, RequireUserVerification, RefusePasskeyAlone, RefuseMailFallback *bool
	SecondFactorMethods                                                                  *[]string
}

func newSecret() (secret, hash string) {
	secret = kek.Token()
	return secret, kek.Hash(secret)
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

// ValidateSlug is the rule for a client's slug, the protocol's client_id; settings
// configuration names clients by it.
func ValidateSlug(v string) error {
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
	if err := ValidateSlug(c.Slug); err != nil {
		return err
	}
	if err := validateText("display_name", c.Name, 1); err != nil {
		return err
	}
	if err := validateURIs("redirect_uris", c.RedirectURIs); err != nil {
		return err
	}
	if err := validateURIs("post_logout_redirect_uris", c.PostLogoutURIs); err != nil {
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
	case c.Allows(GrantRefreshToken) && !c.Allows(GrantAuthorizationCode) && !c.Allows(GrantDeviceCode):
		return invalid("grant_types", "refresh_token needs authorization_code or the device grant")
	case c.Allows(GrantClientCredentials) && !c.Confidential:
		return invalid("grant_types", "client_credentials needs a confidential client")
	}
	if !c.RequirePKCE && !c.Confidential {
		return invalid("require_pkce", "a public client always requires PKCE")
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

// clientSettingsCols are the client-row columns UpdateClient writes; the slug never changes.
var clientSettingsCols = []string{
	"redirect_uris", "post_logout_uris", "grant_types", "send_groups",
	"groups_format", "ask_every_time", "implicit_consent", "require_pkce", "access_token_ttl", "online_ttl", "offline_idle_ttl", "offline_max_ttl",
	"require_second_factor", "second_factor_methods", "require_user_verification", "refuse_passkey_alone",
	"refuse_mail_fallback",
}

// clientMethods checks a client's second_factor_methods as written: known methods, each once,
// every one among the server's effective methods at the time of the write, read in tx
// (sign-in-requirement design.md Decision 3). It returns them in canonical order, nil for none.
func (s *Service) clientMethods(tx *gorm.DB, ms []string) ([]string, error) {
	out, ok := ParseMethods(ms)
	if !ok {
		return nil, invalid("second_factor_methods", "must name totp or passkey, each once")
	}
	if len(out) == 0 {
		return nil, nil
	}
	pol, err := s.policyIn(tx)
	if err != nil {
		return nil, err
	}
	for _, m := range out {
		if !pol.Allows(m) {
			return nil, invalid("second_factor_methods", "the server does not offer "+m)
		}
	}
	return out, nil
}

func clientAttrs(c *Client) map[string]any {
	return map[string]any{
		"client_id": c.Slug, "name": c.Name, "confidential": c.Confidential,
		"redirect_uris": c.RedirectURIs, "post_logout_uris": c.PostLogoutURIs, "grant_types": c.GrantTypes,
		"launch_url": c.LaunchURL, "send_groups": c.SendGroups, "groups_format": c.GroupsFormat,
		"ask_every_time": c.AskEveryTime, "implicit_consent": c.ImplicitConsent, "require_pkce": c.RequirePKCE,
		"access_token_ttl": c.AccessTokenTTL, "online_ttl": c.OnlineTTL,
		"offline_idle_ttl": c.OfflineIdleTTL, "offline_max_ttl": c.OfflineMaxTTL, "folder_id": c.FolderID,
		"logo":                  c.LogoName(),
		"require_second_factor": c.Req.RequireSecondFactor, "second_factor_methods": orEmpty(c.Req.Methods),
		"require_user_verification": c.Req.RequireUV, "refuse_passkey_alone": c.Req.RefusePasskeyAlone,
		"refuse_mail_fallback": c.Req.RefuseMailFallback,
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

// newClient builds a new client in folderID from in, validated, a confidential one with a new
// secret (returned; only its hash is kept), without times and path.
func newClient(id, folderID uuid.UUID, in ClientInput) (Client, string, error) {
	c := Client{
		ID: id, FolderID: folderID, Slug: in.Slug, Name: in.Name, NameKey: db.Key(in.Name),
		Confidential: in.Confidential,
		RedirectURIs: orEmpty(in.RedirectURIs), PostLogoutURIs: orEmpty(in.PostLogoutURIs),
		GrantTypes: canonicalGrantTypes(in.GrantTypes), LaunchURL: in.LaunchURL,
		SendGroups: in.SendGroups == nil || *in.SendGroups, GroupsFormat: or(in.GroupsFormat, "name"),
		AskEveryTime:    in.AskEveryTime != nil && *in.AskEveryTime,
		ImplicitConsent: in.ImplicitConsent != nil && *in.ImplicitConsent,
		RequirePKCE:     in.RequirePKCE == nil || *in.RequirePKCE,
		AccessTokenTTL:  in.AccessTokenTTL, OnlineTTL: in.OnlineTTL,
		OfflineIdleTTL: in.OfflineIdleTTL, OfflineMaxTTL: in.OfflineMaxTTL, Logo: in.Logo,
		Req: ClientRequirement{
			RequireSecondFactor: in.RequireSecondFactor, RequireUV: in.RequireUserVerification,
			RefusePasskeyAlone: in.RefusePasskeyAlone, RefuseMailFallback: in.RefuseMailFallback,
		},
	}
	if err := validateClient(&c); err != nil {
		return Client{}, "", err
	}
	if c.Logo != "" {
		return Client{}, "", invalid("logo", "upload an image with PUT /api/clients/{id}/logo")
	}
	var secret string
	if c.Confidential {
		var h string
		secret, h = newSecret()
		c.SecretHash = &h
	}
	return c, secret, nil
}

// CreateClient creates a client in folderID. For a confidential client it returns the secret,
// which is stored only as a hash and shown nowhere else.
func (s *Service) CreateClient(ctx context.Context, actor Actor, folderID uuid.UUID, in ClientInput) (Client, string, error) {
	c, secret, err := newClient(uuid.Must(uuid.NewV7()), folderID, in)
	if err != nil {
		return Client{}, "", err
	}
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		f, err := loadFolder(tx, folderID)
		if err != nil {
			return err
		}
		if c.Req.Methods, err = s.clientMethods(tx, in.SecondFactorMethods); err != nil {
			return err
		}
		if err := taken(tx, "client_id", KindClientN, nil, c.Slug, c.ID); err != nil {
			return err
		}
		c.CreatedAt = s.ts()
		c.UpdatedAt = c.CreatedAt
		c.Path = LeafPath(f.Path, c.ID)
		if err := insert(tx, clientObject(&c), ptr(clientKind(&c))); err != nil {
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
		// A locking read first, on every call: the update writes every settings column, logo
		// included, from this read, so a concurrent logo upload must not be overwritten with the
		// value read before it (client-logos design.md Decision 1); and a plain read first would
		// fix MariaDB's snapshot (see DeleteClient).
		var err error
		if c, err = lockClientRow(tx, id); err != nil {
			return err
		}
		if p.Slug != nil && *p.Slug != c.Slug {
			return invalid("client_id", "cannot be changed")
		}
		if p.Confidential != nil && *p.Confidential != c.Confidential {
			return invalid("confidential", "cannot be changed")
		}
		changes := map[string][2]any{}
		setList := func(name string, dst *[]string, v *[]string) {
			if v != nil && !slices.Equal(*v, *dst) {
				changes[name] = [2]any{*dst, orEmpty(*v)}
				*dst = orEmpty(*v)
			}
		}
		setTTL := func(name string, dst **int, v Change[int]) {
			if !v.Set {
				return
			}
			if (v.Value == nil) != (*dst == nil) || (v.Value != nil && *v.Value != **dst) {
				changes[name] = [2]any{*dst, v.Value}
				*dst = v.Value
			}
		}
		setChange(changes, "name", &c.Name, p.Name)
		setList("redirect_uris", &c.RedirectURIs, p.RedirectURIs)
		setList("post_logout_uris", &c.PostLogoutURIs, p.PostLogoutURIs)
		if p.GrantTypes != nil {
			gt := canonicalGrantTypes(*p.GrantTypes)
			setChange(changes, "grant_types", &c.GrantTypes, &gt)
		}
		setChange(changes, "launch_url", &c.LaunchURL, p.LaunchURL)
		setChange(changes, "send_groups", &c.SendGroups, p.SendGroups)
		setChange(changes, "groups_format", &c.GroupsFormat, p.GroupsFormat)
		setChange(changes, "ask_every_time", &c.AskEveryTime, p.AskEveryTime)
		setChange(changes, "implicit_consent", &c.ImplicitConsent, p.ImplicitConsent)
		setChange(changes, "require_pkce", &c.RequirePKCE, p.RequirePKCE)
		setTTL("access_token_ttl", &c.AccessTokenTTL, p.AccessTokenTTL)
		setTTL("online_ttl", &c.OnlineTTL, p.OnlineTTL)
		setTTL("offline_idle_ttl", &c.OfflineIdleTTL, p.OfflineIdleTTL)
		setTTL("offline_max_ttl", &c.OfflineMaxTTL, p.OfflineMaxTTL)
		setChange(changes, "require_second_factor", &c.Req.RequireSecondFactor, p.RequireSecondFactor)
		setChange(changes, "require_user_verification", &c.Req.RequireUV, p.RequireUserVerification)
		setChange(changes, "refuse_passkey_alone", &c.Req.RefusePasskeyAlone, p.RefusePasskeyAlone)
		setChange(changes, "refuse_mail_fallback", &c.Req.RefuseMailFallback, p.RefuseMailFallback)
		if v := p.SecondFactorMethods; v != nil {
			// Checked only when changed: a stored method the server no longer offers is kept.
			if ms, ok := ParseMethods(*v); !ok || !slices.Equal(ms, orEmpty(c.Req.Methods)) {
				ms, err := s.clientMethods(tx, *v)
				if err != nil {
					return err
				}
				changes["second_factor_methods"] = [2]any{orEmpty(c.Req.Methods), orEmpty(ms)}
				c.Req.Methods = ms
			}
		}
		if p.Logo != nil {
			if err := s.changeLogo(tx, &c, *p.Logo, changes); err != nil {
				return err
			}
		}
		if len(changes) == 0 {
			return nil
		}
		if err := validateClient(&c); err != nil {
			return err
		}
		c.NameKey, c.UpdatedAt = db.Key(c.Name), s.ts()
		if err := updateObject(tx, c.ID, map[string]any{
			"display_name": c.Name, "display_key": c.NameKey, "address": c.LaunchURL, "logo": c.Logo, "updated_at": c.UpdatedAt,
		}); err != nil {
			return err
		}
		if err := tx.Model(&clientRow{}).Where("id = ?", c.ID).Select(clientSettingsCols).Updates(&clientRow{
			RedirectURIs: c.RedirectURIs, PostLogoutURIs: c.PostLogoutURIs, GrantTypes: c.GrantTypes, SendGroups: c.SendGroups,
			GroupsFormat: c.GroupsFormat, AskEveryTime: c.AskEveryTime, ImplicitConsent: c.ImplicitConsent, RequirePKCE: c.RequirePKCE, AccessTokenTTL: c.AccessTokenTTL, OnlineTTL: c.OnlineTTL,
			OfflineIdleTTL: c.OfflineIdleTTL, OfflineMaxTTL: c.OfflineMaxTTL,
			RequireSecondFactor: c.Req.RequireSecondFactor, SecondFactorMethods: FormatMethods(c.Req.Methods),
			RequireUserVerification: c.Req.RequireUV, RefusePasskeyAlone: c.Req.RefusePasskeyAlone,
			RefuseMailFallback: c.Req.RefuseMailFallback,
		}).Error; err != nil {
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

// changeLogo removes the client's logo for v "", deleting an uploaded one and recording the change.
// LogoUploadMarker keeps an upload and is invalid without one; any other value is invalid
// (logo-catalogue-frontend design Decision 1).
func (s *Service) changeLogo(tx *gorm.DB, c *Client, v string, changes map[string][2]any) error {
	switch {
	case v == LogoUploadMarker:
		if c.LogoDigest() == "" {
			return invalid("logo", "the client has no uploaded logo; upload an image with PUT /api/clients/{id}/logo")
		}
		return nil
	case v != "":
		return invalid("logo", "is empty or upload; upload an image with PUT /api/clients/{id}/logo")
	case v == c.Logo:
		return nil
	}
	old, err := s.oldLogo(tx, c)
	if err != nil {
		return err
	}
	if err := tx.Delete(&ClientLogo{}, "client_id = ?", c.ID).Error; err != nil {
		return err
	}
	changes["logo"] = [2]any{old, v}
	c.Logo = v
	return nil
}

// oldLogo is the client's logo as the audit names it: "" (or a name an earlier release stored), or
// an upload by its content type and byte size.
func (s *Service) oldLogo(tx *gorm.DB, c *Client) (any, error) {
	if c.LogoDigest() == "" {
		return c.Logo, nil
	}
	var l ClientLogo
	err := tx.Where("client_id = ?", c.ID).Take(&l).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return map[string]any{}, nil // a marker without its row: nothing to describe
	} else if err != nil {
		return nil, err
	}
	return map[string]any{"content_type": l.ContentType, "bytes": len(l.Data)}, nil
}

// SetClientLogoImage replaces the client's logo with img, which
// NormalizeClientLogo produced, and returns the client.
func (s *Service) SetClientLogoImage(ctx context.Context, actor Actor, id uuid.UUID, img ThemeImage) (Client, error) {
	var c Client
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var err error
		if c, err = lockClientRow(tx, id); err != nil {
			return err
		}
		old, err := s.oldLogo(tx, &c)
		if err != nil {
			return err
		}
		if err := tx.Delete(&ClientLogo{}, "client_id = ?", id).Error; err != nil {
			return err
		}
		c.Logo, c.UpdatedAt = LogoUpload+img.Digest, s.ts()
		if err := tx.Create(&ClientLogo{ClientID: id, ContentType: img.ContentType, Data: img.Data, Digest: img.Digest, UpdatedAt: c.UpdatedAt}).Error; err != nil {
			return err
		}
		if err := updateObject(tx, id, map[string]any{"logo": c.Logo, "updated_at": c.UpdatedAt}); err != nil {
			return err
		}
		return s.record(tx, actor, "client.update", c.ID, KindClient, nil, map[string]any{
			"client_id": c.Slug, "changes": map[string][2]any{"logo": {old, map[string]any{
				"content_type": img.ContentType, "bytes": len(img.Data), "width": img.Width, "height": img.Height,
			}}},
		})
	})
	if err != nil {
		return Client{}, err
	}
	return c, nil
}

// ClientLogo returns the client's uploaded logo; ErrNotFound when the client has none or does not
// exist.
func (s *Service) ClientLogo(ctx context.Context, id uuid.UUID) (ClientLogo, error) {
	return s.clientLogo(ctx, id, "client_logos.*")
}

// ClientLogoHead is ClientLogo without the image's bytes: what a revalidation needs.
func (s *Service) ClientLogoHead(ctx context.Context, id uuid.UUID) (ClientLogo, error) {
	return s.clientLogo(ctx, id, "client_logos.client_id, client_logos.content_type, client_logos.digest, client_logos.updated_at")
}

func (s *Service) clientLogo(ctx context.Context, id uuid.UUID, cols string) (ClientLogo, error) {
	var row struct {
		ClientLogo
		Logo string `gorm:"column:logo"`
	}
	if id == AdminClientID {
		return ClientLogo{}, ErrNotFound
	}
	err := s.db.WithContext(ctx).Table("client_logos").
		Select(cols+", o.logo AS logo").
		Joins("JOIN directory_objects o ON o.id = client_logos.client_id").
		Where("client_logos.client_id = ?", id).Take(&row).Error
	if err != nil {
		return ClientLogo{}, mapErr(err, ErrNotFound)
	}
	if !strings.HasPrefix(row.Logo, LogoUpload) {
		return ClientLogo{}, ErrNotFound
	}
	return row.ClientLogo, nil
}

// DeleteClient deletes a client, its settings and, through the foreign keys, its list of
// principals and every sign-in to it; ClientRemoved's subscribers end its sessions.
func (s *Service) DeleteClient(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		// A locking read: a plain one would fix MariaDB's snapshot here, and the settings row a
		// theme write commits while this waits for the client's lock would then fail the delete
		// below with "record has changed since last read". It is also deleteObject's row lock.
		c, err := lockClientRow(tx, id)
		if err != nil {
			return err
		}
		if err := s.remove(tx, actor, Object{ID: c.ID, Kind: KindClient, Name: c.Slug}, clientAttrs(&c)); err != nil {
			return err
		}
		for _, end := range s.ClientRemoved {
			if err := end(tx, c.ID); err != nil {
				return err
			}
		}
		// Its settings go with it, recorded by client.delete alone (no foreign key: login-theming
		// design.md Decision 1).
		return tx.Delete(&Settings{}, "id = ?", id).Error
	})
}

// RotateClientSecret replaces a confidential client's secret and returns the new one.
func (s *Service) RotateClientSecret(ctx context.Context, actor Actor, id uuid.UUID) (string, error) {
	secret, h := newSecret()
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		c, err := loadClient(tx, id)
		if err != nil {
			return err
		}
		if !c.Confidential {
			return invalid("confidential", "a public client has no secret")
		}
		if err := tx.Model(&clientRow{}).Where("id = ?", id).Update("secret_hash", h).Error; err != nil {
			return err
		}
		if err := updateObject(tx, id, map[string]any{"updated_at": s.ts()}); err != nil {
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
		// The tree lock first (design.md Decision 8; object-query keeps it, follow-up
		// fk-tree-lock-scope): no add commits between a concurrent delete's record and its delete.
		if err := LockTree(tx); err != nil {
			return err
		}
		c, err := loadClient(tx, clientID)
		if err != nil {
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
		if err := tx.Create(&ClientPrincipal{ClientID: clientID, PrincipalID: principalID, CreatedAt: s.ts()}).Error; err != nil {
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
		c, err := loadClient(tx, clientID)
		if err != nil {
			return err
		}
		var cp ClientPrincipal
		if err := tx.Where("client_id = ? AND principal_id = ?", clientID, principalID).Take(&cp).Error; err != nil {
			return err // ErrRecordNotFound maps to ErrNotFound
		}
		o, err := Locate(tx, principalID) // the key keeps the principal while it is listed
		if err != nil {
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
	return loadClient(s.db.WithContext(ctx), id)
}

// ClientBySlug finds a client by its client_id.
func (s *Service) ClientBySlug(ctx context.Context, slug string) (Client, error) {
	if slug == "" || len(slug) > MaxSlug || unstorable(slug) {
		return Client{}, ErrNotFound // no client has such a slug; nothing is sent to the database
	}
	return one(loadClients(objects(s.db.WithContext(ctx)).Where("o.kind = ? AND o.name_unique = ?", KindClientN, slug)))
}

// recordUnadmit records, before a user, group or folder is deleted, its removal from every client
// listing it: one client.principals event per client. The delete's cascade removes the rows
// (object-query design.md Decision 5). An emptied list admits nobody.
func (s *Service) recordUnadmit(tx *gorm.DB, actor Actor, id uuid.UUID, kind, name string) error {
	var cs []objectRow
	if err := tx.Select("id", "name").Where("id IN (?)", tx.Model(&ClientPrincipal{}).Select("client_id").Where("principal_id = ?", id)).
		Order("id").Find(&cs).Error; err != nil {
		return err
	}
	o := Object{ID: id, Kind: kind, Name: name}
	for _, c := range cs {
		if err := s.record(tx, actor, "client.principals", c.ID, KindClient, &o.ID, map[string]any{
			"client_id": c.Name, "added": []any{}, "removed": []any{principalRef(o)}, "reason": kind + " deleted",
		}); err != nil {
			return err
		}
	}
	return nil
}

// lockClientRow reads a client with a row lock on its common row; ErrNotFound for none and for the
// admin client.
func lockClientRow(tx *gorm.DB, id uuid.UUID) (Client, error) {
	if _, err := lockAs(tx, id, KindClientN); err != nil {
		return Client{}, err
	}
	return loadClient(tx, id)
}
