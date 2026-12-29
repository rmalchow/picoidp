package oidc

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
)

// protoError is an OAuth error answer.
type protoError struct {
	status int
	code   string
	desc   string
	basic  bool // add WWW-Authenticate: Basic
}

func (e *protoError) Error() string { return e.code + ": " + e.desc }

// noConsent is the refusal of a code or refresh token whose grant the user's stored consent no
// longer covers, logged as its reason under the refused token requests.
const noConsent = "no consent covers the sign-in"

func invalidGrant(desc string) error {
	return &protoError{status: http.StatusBadRequest, code: "invalid_grant", desc: desc}
}

func badRequest(code, desc string) error {
	return &protoError{status: http.StatusBadRequest, code: code, desc: desc}
}

func invalidClient(basic bool) error {
	return &protoError{status: http.StatusUnauthorized, code: "invalid_client", desc: "client authentication failed", basic: basic}
}

// tokenResponse is the token endpoint's answer.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

// authenticate identifies the calling client (design.md Decision 9): a confidential client by
// Basic or by form parameters, not both; a public client by client_id alone.
func (s *Service) authenticate(ctx context.Context, r *http.Request, form url.Values) (directory.Client, error) {
	var id, secret string
	user, pass, basic := r.BasicAuth()
	withSecret := basic
	if basic {
		var e1, e2 error
		id, e1 = url.QueryUnescape(user)
		secret, e2 = url.QueryUnescape(pass)
		if e1 != nil || e2 != nil || form.Has("client_secret") || (form.Has("client_id") && form.Get("client_id") != id) {
			return directory.Client{}, invalidClient(true)
		}
	} else {
		id, secret, withSecret = form.Get("client_id"), form.Get("client_secret"), form.Has("client_secret")
	}
	if id == "" {
		return directory.Client{}, invalidClient(basic)
	}
	c, err := s.dir.ClientBySlug(ctx, id)
	if errors.Is(err, directory.ErrNotFound) {
		return c, invalidClient(basic)
	} else if err != nil {
		return c, err
	}
	if !c.Confidential {
		if withSecret {
			return c, invalidClient(basic)
		}
		return c, nil
	}
	if !withSecret || c.SecretHash == nil ||
		subtle.ConstantTimeCompare([]byte(kek.Hash(secret)), []byte(*c.SecretHash)) != 1 {
		return c, invalidClient(basic)
	}
	return c, nil
}

// grantTypes are the grant types the token endpoint supports.
var grantTypes = []string{directory.GrantAuthorizationCode, directory.GrantRefreshToken, directory.GrantClientCredentials, directory.GrantDeviceCode}

// token answers a token request whose form is already parsed and authenticated.
func (s *Service) token(ctx context.Context, c directory.Client, form url.Values) (tokenResponse, error) {
	gt := form.Get("grant_type")
	if !slices.Contains(grantTypes, gt) {
		return tokenResponse{}, badRequest("unsupported_grant_type", "")
	}
	if !c.Allows(gt) || (gt == directory.GrantClientCredentials && !c.Confidential) {
		return tokenResponse{}, badRequest("unauthorized_client", "the client may not use "+gt)
	}
	var resp tokenResponse
	var err error
	switch gt {
	case directory.GrantAuthorizationCode:
		resp, err = s.exchangeCode(ctx, c, form)
	case directory.GrantRefreshToken:
		resp, err = s.refresh(ctx, c, form)
	case directory.GrantDeviceCode:
		resp, err = s.deviceToken(ctx, c, form)
	default:
		resp, err = s.clientCredentials(ctx, c)
	}
	if err == nil {
		metrics.TokenIssued(gt)
	}
	return resp, err
}

func (s *Service) exchangeCode(ctx context.Context, c directory.Client, form url.Values) (tokenResponse, error) {
	gdb := s.db.WithContext(ctx)
	var gs []grant
	if err := gdb.Where("code_hash = ?", kek.Hash(form.Get("code"))).Limit(1).Find(&gs).Error; err != nil {
		return tokenResponse{}, err
	}
	if len(gs) == 0 || form.Get("code") == "" {
		return tokenResponse{}, invalidGrant("unknown code")
	}
	g := gs[0]
	now := s.ts()
	// A device grant (no redirect URI) is never an authorization code: without PKCE nothing else
	// would tell its device code from one.
	if g.CodeUsedAt != nil || !now.Before(g.ExpiresAt) || g.ClientID != c.ID || g.RedirectURI == "" ||
		g.RedirectURI != form.Get("redirect_uri") || !verifierOK(c, g, form) {
		// A code seen twice, late or with the wrong binding: someone else may have it.
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("the code is invalid, expired or already used"))
	}
	return s.redeem(ctx, c, g, now)
}

// verifierOK checks the code exchange's PKCE binding (oidc-conformance design.md Decision 2): a
// code_verifier hashing to the grant's challenge; for a code issued without one, no code_verifier
// (RFC 9700 section 2.1.1: a verifier there means the challenge was stripped) and a client that does
// not require PKCE now.
func verifierOK(c directory.Client, g grant, form url.Values) bool {
	if g.CodeChallenge == "" {
		return !form.Has("code_verifier") && !c.RequirePKCE
	}
	return subtle.ConstantTimeCompare([]byte(s256(form.Get("code_verifier"))), []byte(g.CodeChallenge)) == 1
}

// redeem issues the first tokens of grant g, whose code client c presented with its binding
// checked: what every use of a grant checks (grantAlive), consent at use, then the code consumed
// once, minting the refresh token. Shared by the code exchange and the device grant (device-code
// design.md Decision 7).
func (s *Service) redeem(ctx context.Context, c directory.Client, g grant, now time.Time) (tokenResponse, error) {
	gdb := s.db.WithContext(ctx)
	ok, meets, u, groups, err := s.grantAlive(ctx, c, g)
	if err != nil {
		return tokenResponse{}, err
	}
	if !ok {
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("no access"))
	}
	if !meets {
		return tokenResponse{}, invalidGrant("the sign-in does not meet the sign-in setting")
	}
	// Consent at use (client-consent design.md Decision 9): a refused exchange ends its grant, as
	// every failed exchange does.
	if ok, err := s.consented(gdb, c, g.UserID, g.Scope); err != nil {
		return tokenResponse{}, err
	} else if !ok {
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant(noConsent))
	}
	var refresh string
	var refreshHash *string
	exp, maxExp := now.Add(accessTTL), now.Add(accessTTL)
	if c.Allows(directory.GrantRefreshToken) {
		refresh = newRefreshToken(g.ID)
		h := kek.Hash(refresh)
		refreshHash = &h
		exp, maxExp = s.refreshExpiry(c, g, now)
	}
	done, err := consume(gdb.Model(&grant{}).
		Where("code_hash = ? AND code_used_at IS NULL AND expires_at > ?", g.CodeHash, now).
		Updates(map[string]any{"code_used_at": now, "refresh_hash": refreshHash, "expires_at": exp, "max_expires_at": maxExp, "updated_at": now}))
	if err != nil {
		return tokenResponse{}, err
	}
	if !done {
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("the code is already used"))
	}
	return s.userTokens(ctx, c, g, g.Scope, u, groups, refresh)
}

// revoke deletes sign-in g, which client c presented, and returns answer; it logs why, before
// the delete, so a failed delete still leaves a trace.
func (s *Service) revoke(ctx context.Context, c directory.Client, g grant, answer error) error {
	s.log.WarnContext(ctx, "sign-in revoked", "reason", reason(answer), "presented_by", c.Slug, "user_id", g.UserID)
	if err := s.deleteGrant(ctx, g.ID); err != nil {
		return err
	}
	return answer
}

// reason is the logged reason of a refusal: a protocol error's fixed description, else the
// error's text (ErrAdminSignIn's fixed sentence).
func reason(err error) string {
	var pe *protoError
	if errors.As(err, &pe) {
		return pe.desc
	}
	return err.Error()
}

func (s *Service) refresh(ctx context.Context, c directory.Client, form url.Values) (tokenResponse, error) {
	t := form.Get("refresh_token")
	id, ok := parseRefreshToken(t)
	if !ok {
		return tokenResponse{}, invalidGrant("unknown refresh token")
	}
	gdb := s.db.WithContext(ctx)
	var gs []grant
	if err := gdb.Where("id = ?", id).Limit(1).Find(&gs).Error; err != nil {
		return tokenResponse{}, err
	}
	now := s.ts()
	if len(gs) == 0 || gs[0].ClientID != c.ID || gs[0].RefreshHash == nil || !now.Before(s.grantEnd(gs[0])) {
		return tokenResponse{}, invalidGrant("unknown or expired refresh token")
	}
	g := gs[0]
	th := kek.Hash(t)
	reused := func() (tokenResponse, error) {
		metrics.RefreshReuse()
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("refresh token already used"))
	}
	if subtle.ConstantTimeCompare([]byte(th), []byte(*g.RefreshHash)) != 1 {
		return reused()
	}
	scope := g.Scope
	if form.Has("scope") {
		var want []string
		for sc := range strings.FieldsSeq(form.Get("scope")) {
			if !hasScope(g.Scope, sc) {
				return tokenResponse{}, badRequest("invalid_scope", "scope beyond the grant")
			}
			if !slices.Contains(want, sc) {
				want = append(want, sc)
			}
		}
		scope = strings.Join(want, " ")
	}
	alive, meets, u, groups, err := s.grantAlive(ctx, c, g)
	if err != nil {
		return tokenResponse{}, err
	}
	if !alive {
		return tokenResponse{}, s.revoke(ctx, c, g, invalidGrant("the sign-in has ended"))
	}
	if !meets {
		return tokenResponse{}, invalidGrant("the sign-in does not meet the sign-in setting")
	}
	// A refresh refused for want of consent keeps its grant: it works again once the stored
	// consent covers it (client-consent design.md Decision 9).
	if ok, err := s.consented(gdb, c, g.UserID, g.Scope); err != nil {
		return tokenResponse{}, err
	} else if !ok {
		return tokenResponse{}, invalidGrant(noConsent)
	}
	next := newRefreshToken(g.ID)
	exp, _ := s.refreshExpiry(c, g, now)
	// The end was judged above with the limits in force: no stored expiry is compared here, so that a
	// device sign-in whose stored expiry is older than a lengthened limit is not refused by the update.
	done, err := consume(gdb.Model(&grant{}).Where("id = ? AND refresh_hash = ?", g.ID, th).
		Updates(map[string]any{"refresh_hash": kek.Hash(next), "expires_at": exp, "updated_at": now}))
	if err != nil {
		return tokenResponse{}, err
	}
	if !done {
		return reused()
	}
	return s.userTokens(ctx, c, g, scope, u, groups, next)
}

func (s *Service) clientCredentials(ctx context.Context, c directory.Client) (tokenResponse, error) {
	now := s.now()
	empty := ""
	ttl := accessTTL
	at, err := s.signToken(ctx, typAccess, claims{
		Iss: s.issuer, Sub: c.ID.String(), Aud: c.Slug, Iat: now.Unix(), Exp: now.Add(ttl).Unix(),
		ClientID: c.Slug, Scope: &empty, JTI: kek.Token(),
	}, nil)
	if err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: at, TokenType: "Bearer", ExpiresIn: int(ttl.Seconds()), Scope: ""}, nil
}

// userTokens issues the access and ID tokens of grant g for scope.
func (s *Service) userTokens(ctx context.Context, c directory.Client, g grant, scope string, u directory.User, groups []directory.Group, refresh string) (tokenResponse, error) {
	pol, err := s.dir.Policy(ctx)
	if err != nil {
		return tokenResponse{}, err
	}
	now := s.now()
	ttl := accessTTL
	base := claims{
		Iss: s.issuer, Sub: u.ID.String(), Aud: c.Slug, Iat: now.Unix(), Exp: now.Add(ttl).Unix(),
		AuthTime: g.AuthTime.Unix(), AMR: strings.Fields(g.AMR), ACR: g.acr(pol, c), SID: g.SessionID.String(),
	}
	access := base
	access.ClientID, access.Scope, access.JTI, access.GrantRef = c.Slug, &scope, kek.Token(), s.grantRef(g.ID)
	at, err := s.signToken(ctx, typAccess, access, nil)
	if err != nil {
		return tokenResponse{}, err
	}
	extra, err := s.scopeClaims(ctx, s.db.WithContext(ctx), c, u, groups, scope)
	if err != nil {
		return tokenResponse{}, err
	}
	id := base
	id.Nonce = g.Nonce
	it, err := s.signToken(ctx, typID, id, extra)
	if err != nil {
		return tokenResponse{}, err
	}
	return tokenResponse{AccessToken: at, TokenType: "Bearer", ExpiresIn: int(ttl.Seconds()), Scope: scope, IDToken: it, RefreshToken: refresh}, nil
}

// tokenClient finds the client of a verified access token as it is now (design.md Decision 13):
// it exists, was created before the token, and still allows one of the grant types gts that issue
// such a token (a user's token: the authorization code or the device grant, device-code design.md
// Decision 9).
func (s *Service) tokenClient(ctx context.Context, cl claims, gts ...string) (directory.Client, bool, error) {
	c, err := s.dir.ClientBySlug(ctx, cl.Aud)
	if errors.Is(err, directory.ErrNotFound) {
		return c, false, nil
	} else if err != nil {
		return c, false, err
	}
	return c, cl.Iat >= c.CreatedAt.Unix() && slices.ContainsFunc(gts, c.Allows), nil
}

// userGrants are the grant types that issue a user's access token.
var userGrants = []string{directory.GrantAuthorizationCode, directory.GrantDeviceCode}

// verifyAccess verifies an access token; a token that does not verify is errToken.
func (s *Service) verifyAccess(ctx context.Context, t string) (claims, error) {
	return s.verifyToken(ctx, t, typAccess, false)
}

// UserInfo answers the claims of a user access token, read now; errToken for any refusal.
func (s *Service) UserInfo(ctx context.Context, t string) (map[string]any, error) {
	cl, err := s.verifyAccess(ctx, t)
	if err != nil {
		return nil, err
	}
	userID, err := uuid.Parse(cl.Sub)
	if cl.SID == "" || cl.Scope == nil || err != nil {
		return nil, errToken // a machine token
	}
	c, ok, err := s.tokenClient(ctx, cl, userGrants...)
	if err != nil {
		return nil, err
	} else if !ok {
		return nil, errToken
	}
	if ok, err := s.grantExists(ctx, cl, c); err != nil {
		return nil, err
	} else if !ok {
		return nil, errToken
	}
	tx := s.db.WithContext(ctx)
	ok, u, groups, err := Admitted(tx, c, userID, s.now())
	if err != nil {
		return nil, err
	} else if !ok {
		return nil, errToken
	}
	// Consent of the token's audience for the token's scope (client-consent design.md Decision 9).
	if ok, err := s.consented(tx, c, userID, *cl.Scope); err != nil {
		return nil, err
	} else if !ok {
		return nil, errToken
	}
	m, err := s.scopeClaims(ctx, tx, c, u, groups, *cl.Scope)
	if err != nil {
		return nil, err
	}
	m["sub"] = cl.Sub
	return m, nil
}

// Revoke revokes the sign-in of a refresh token of client c when it is the current one
// (design.md Decision 13). Anything else changes nothing.
func (s *Service) Revoke(ctx context.Context, c directory.Client, t string) error {
	id, ok := parseRefreshToken(t)
	if !ok {
		return nil
	}
	return s.db.WithContext(ctx).Where("id = ? AND client_id = ? AND refresh_hash = ?", id, c.ID, kek.Hash(t)).Delete(&grant{}).Error
}

// Introspect answers RFC 7662 for a confidential caller; nil means {"active": false}.
func (s *Service) Introspect(ctx context.Context, caller directory.Client, t string) (map[string]any, error) {
	if strings.Count(t, ".") == 2 {
		cl, err := s.verifyAccess(ctx, t)
		if errors.Is(err, errToken) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		scope := ""
		if cl.Scope != nil {
			scope = *cl.Scope
		}
		active := map[string]any{"active": true, "sub": cl.Sub, "client_id": cl.ClientID, "scope": scope, "exp": cl.Exp, "iat": cl.Iat, "token_type": "Bearer"}
		if cl.SID == "" { // client credentials
			c, ok, err := s.tokenClient(ctx, cl, directory.GrantClientCredentials)
			if err != nil || !ok || c.ID.String() != cl.Sub {
				return nil, err
			}
			return active, nil
		}
		c, ok, err := s.tokenClient(ctx, cl, userGrants...)
		if err != nil || !ok {
			return nil, err
		}
		if ok, err := s.grantExists(ctx, cl, c); err != nil || !ok {
			return nil, err
		}
		userID, err := uuid.Parse(cl.Sub)
		if err != nil {
			return nil, nil
		}
		if ok, _, _, err := Admitted(s.db.WithContext(ctx), c, userID, s.now()); err != nil || !ok {
			return nil, err
		}
		// The consent judged is the token's audience's, whichever client introspects
		// (client-consent design.md Decision 9).
		if ok, err := s.consented(s.db.WithContext(ctx), c, userID, scope); err != nil || !ok {
			return nil, err
		}
		return active, nil
	}
	id, ok := parseRefreshToken(t)
	if !ok || !caller.Allows(directory.GrantRefreshToken) {
		return nil, nil
	}
	var gs []grant
	if err := s.db.WithContext(ctx).Where("id = ? AND client_id = ?", id, caller.ID).Limit(1).Find(&gs).Error; err != nil {
		return nil, err
	}
	if len(gs) == 0 || gs[0].RefreshHash == nil || subtle.ConstantTimeCompare([]byte(*gs[0].RefreshHash), []byte(kek.Hash(t))) != 1 || !s.ts().Before(gs[0].ExpiresAt) {
		return nil, nil
	}
	g := gs[0]
	if ok, meets, _, _, err := s.grantAlive(ctx, caller, g); err != nil || !ok || !meets {
		return nil, err
	}
	if ok, err := s.consented(s.db.WithContext(ctx), caller, g.UserID, g.Scope); err != nil || !ok {
		return nil, err
	}
	return map[string]any{
		"active": true, "sub": g.UserID.String(), "client_id": caller.Slug, "scope": g.Scope,
		"exp": g.ExpiresAt.Unix(), "iat": g.UpdatedAt.Unix(), "token_type": "refresh_token",
	}, nil
}

// ErrInvalidToken is a token or logout hint that the idp does not accept.
var ErrInvalidToken = errToken

// LogoutHint verifies an id_token_hint: an ID token signed by a published key of the idp,
// expired or not. It returns the client id (aud) and the session (sid) it names.
func (s *Service) LogoutHint(ctx context.Context, hint string) (clientID, sid string, err error) {
	cl, err := s.verifyToken(ctx, hint, typID, true)
	if err != nil {
		return "", "", err
	}
	return cl.Aud, cl.SID, nil
}
