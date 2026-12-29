package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// maxJSON caps the JSON request bodies of the self-service API.
const maxJSON = 64 << 10

// me is a request of the self-service API: the caller's valid session for My profile and the
// browser token that names it.
type me struct {
	cur    *auth.Current
	cookie string
	// remembered is the remembered sign-in the browser's remembered cookie names, nil for none.
	remembered *uuid.UUID
}

func (m me) actor() directory.Actor {
	return directory.Actor{ID: m.cur.User.ID, Name: m.cur.User.Username}
}

// mountAPI adds /api/me/… with explicit patterns, so that an admin API mounted at /api/ later
// leaves them alone (Go's mux prefers the longer pattern).
func (h *handler) mountAPI(mux *http.ServeMux) {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiError(w, http.StatusForbidden, "forbidden", "cross_origin", "")
	}))
	for pattern, fn := range map[string]func(http.ResponseWriter, *http.Request, me){
		"GET /api/me":                          h.getMe,
		"PATCH /api/me":                        h.patchMe,
		"PUT /api/me/avatar":                   h.putAvatar,
		"DELETE /api/me/avatar":                h.deleteAvatar,
		"GET /api/me/sessions":                 h.sessions,
		"DELETE /api/me/sessions/{id}":         h.endSession,
		"GET /api/me/device-sign-ins":          h.deviceSignIns,
		"DELETE /api/me/device-sign-ins/{ref}": h.endDeviceSignIn,

		"GET /api/me/groups":                 h.myGroups,
		"GET /api/me/groups/available":       h.availableGroups,
		"POST /api/me/groups/{id}/request":   h.requestGroup,
		"DELETE /api/me/groups/{id}/request": h.withdrawRequest,

		"GET /api/me/remembered":         h.rememberedList,
		"DELETE /api/me/remembered/{id}": h.forgetRemembered,

		"GET /api/me/mfa":                  h.getMFA,
		"DELETE /api/me/mfa/totp":          h.deleteTOTP,
		"PATCH /api/me/mfa/passkeys/{id}":  h.renamePasskey,
		"DELETE /api/me/mfa/passkeys/{id}": h.deletePasskey,
		"POST /api/me/mfa/recovery-codes":  h.issueRecoveryCodes,

		"POST /api/me/proof":              h.prove,
		"POST /api/me/proof/passkey":      h.proofPasskey,
		"POST /api/me/proof/mail":         h.proofMail,
		"POST /api/me/mfa/totp/setup":     h.totpSetup,
		"POST /api/me/mfa/totp":           h.addTOTP,
		"POST /api/me/mfa/passkeys/setup": h.passkeySetup,
		"POST /api/me/mfa/passkeys":       h.addPasskey,
	} {
		mux.Handle(pattern, cop.Handler(h.api(fn)))
	}
	mux.Handle("GET /api/me/applications", cop.Handler(h.api(h.applications)))
	mux.Handle("GET /api/me/consents", cop.Handler(h.api(h.consents)))
	mux.Handle("DELETE /api/me/consents/{id}", cop.Handler(h.api(h.revokeConsent)))
}

// api sets the API headers and requires a valid session that meets My profile's requirement, the
// server's setting (sign-in-requirement design.md Decision 6), answering 401 otherwise: a session
// short of it is kept, and the app sends the browser to sign in again.
func (h *handler) api(fn func(http.ResponseWriter, *http.Request, me)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		st, err := h.lookup(r, auth.AppProfile)
		if err != nil {
			h.apiFail(w, r, err)
			return
		}
		if st.cur == nil {
			apiError(w, http.StatusUnauthorized, "unauthenticated", "", "")
			return
		}
		pol, err := h.dir.Policy(r.Context())
		if err != nil {
			h.apiFail(w, r, err)
			return
		}
		if !pol.Floor().Meets(st.cur.Session.Factors) {
			apiError(w, http.StatusUnauthorized, "unauthenticated", "", "")
			return
		}
		// A credential change made here keeps this browser's remembered sign-in (remember-me
		// design.md Decision 11).
		st.cur.Remembered = st.remembered
		st.cur.Addr = h.ip.of(r)
		fn(w, r, me{cur: st.cur, cookie: st.cookie, remembered: st.remembered})
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiErr is an API error: a code (the status's kind), a reason (a machine token that refines the code, named in
// the catalogue as api.<reason> or field.<reason>; "" when the code alone names the text), and the field.
type apiErr struct {
	Error  string `json:"error"`
	Reason string `json:"reason,omitempty"`
	Field  string `json:"field,omitempty"`
}

func apiError(w http.ResponseWriter, status int, code, reason, field string) {
	writeJSON(w, status, apiErr{Error: code, Reason: reason, Field: field})
}

// conflictReason names the taken field of a conflict ("username_taken"), the catalogue's entry for it; a conflict
// with no field is the generic one.
func conflictReason(c *directory.ConflictError) string {
	if c.Field == "" {
		return ""
	}
	return c.Field + "_taken"
}

// apiFail answers err with the error table of design.md Decision 4.
func (h *handler) apiFail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		inv  *directory.InvalidError
		conf *directory.ConflictError
		th   *auth.ThrottledError
	)
	switch {
	case errors.As(err, &inv):
		apiError(w, http.StatusUnprocessableEntity, "invalid", inv.Code, inv.Field)
	case errors.As(err, &conf):
		apiError(w, http.StatusConflict, "conflict", conflictReason(conf), conf.Field)
	case errors.As(err, &th):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(th.RetryAfter.Seconds()))))
		apiError(w, http.StatusTooManyRequests, "throttled", "", "")
	case errors.Is(err, auth.ErrProofRequired):
		apiError(w, http.StatusForbidden, "proof_required", "", "")
	case errors.Is(err, auth.ErrNoSecondFactor):
		apiError(w, http.StatusConflict, "no_second_factor", "", "")
	case errors.Is(err, auth.ErrWrongCode):
		apiError(w, http.StatusBadRequest, "wrong_code", "", "")
	case errors.Is(err, auth.ErrPasskeyFailed):
		apiError(w, http.StatusBadRequest, "passkey_failed", "", "")
	case errors.Is(err, auth.ErrInvalidState):
		apiError(w, http.StatusConflict, "expired", "", "")
	case errors.Is(err, auth.ErrTooManyPasskeys):
		apiError(w, http.StatusConflict, "too_many_passkeys", "", "")
	case errors.Is(err, auth.ErrTOTPExists):
		apiError(w, http.StatusConflict, "totp_exists", "", "")
	case errors.Is(err, auth.ErrMethodOff):
		apiError(w, http.StatusConflict, "method_off", "", "")
	case errors.Is(err, auth.ErrHasSecondFactor):
		apiError(w, http.StatusConflict, "has_second_factor", "", "")
	case errors.Is(err, auth.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found", "", "")
	case r.Context().Err() != nil && errors.Is(err, context.Canceled):
		// the client is gone
	default:
		h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "method", r.Method, "error", err)
		apiError(w, http.StatusInternalServerError, "internal", "", "")
	}
}

// hasType reports whether the request's Content-Type is one of types, answering 415 otherwise.
func hasType(w http.ResponseWriter, r *http.Request, types ...string) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	for _, t := range types {
		if err == nil && mt == t {
			return true
		}
	}
	apiError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "", "")
	return false
}

// decode reads a JSON body of at most maxJSON into dst, answering 415, 413 or 400 when it cannot.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !hasType(w, r, "application/json") {
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var te *json.UnmarshalTypeError
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			apiError(w, http.StatusRequestEntityTooLarge, "too_large", "", "")
			return false
		}
		if errors.As(err, &te) && te.Field != "" {
			badParam(w, te.Field)
			return false
		}
		apiError(w, http.StatusBadRequest, "bad_request", "", "")
		return false
	}
	return true
}

type profileOut struct {
	ID            uuid.UUID `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	EmailVerified bool      `json:"email_verified"`
	DisplayName   string    `json:"display_name"`
	GivenName     string    `json:"given_name"`
	FamilyName    string    `json:"family_name"`
	AvatarURL     *string   `json:"avatar_url"`
	Editable      []string  `json:"editable"`
	AdminURL      string    `json:"admin_url,omitempty"` // only for a user holding some ACL entry
	Version       string    `json:"version"`             // the build's, for the footer
	Brand         brandOut  `json:"brand"`               // the default theme's, for the top bar
	Language      string    `json:"language"`            // the app's language for this browser (appLang)
}

// avatarURL is the address of the user's avatar, versioned by its content; "" without one.
func (h *handler) avatarURL(ctx context.Context, id uuid.UUID) (string, error) {
	digest, err := h.dir.AvatarDigest(ctx, id)
	if err != nil || digest == "" {
		return "", err
	}
	return "/avatars/" + id.String() + "?v=" + digest[:8], nil
}

func (h *handler) profileOf(ctx context.Context, u directory.User) (profileOut, error) {
	p := profileOut{
		ID: u.ID, Username: u.Username, Email: u.Email, EmailVerified: u.EmailVerified,
		DisplayName: u.DisplayName, GivenName: u.GivenName, FamilyName: u.FamilyName,
		Editable: []string{"display_name", "given_name", "family_name"}, Version: h.version,
	}
	var err error
	if p.Brand, err = h.brand(ctx); err != nil {
		return p, err
	}
	url, err := h.avatarURL(ctx, u.ID)
	if err != nil {
		return p, err
	}
	if url != "" {
		p.AvatarURL = &url
	}
	// The username is changed only by an admin of the account, the user's own included (access-control); the
	// email is never changed here.
	admin, err := h.access.Can(ctx, u.ID, access.Admin, u.ID)
	if err != nil {
		return p, err
	}
	if admin {
		p.Editable = append(p.Editable, "username")
	}
	roots, err := h.access.Roots(ctx, u.ID)
	if err != nil {
		return p, err
	}
	if len(roots) > 0 {
		p.AdminURL = h.adminAppURL()
	}
	return p, nil
}

// adminAppURL is the admin app's absolute URL in either layout.
func (h *handler) adminAppURL() string {
	if h.adminURL != "" {
		return h.adminURL + "/admin/"
	}
	return h.baseURL + "/admin/"
}

func (h *handler) writeProfile(w http.ResponseWriter, r *http.Request, u directory.User) {
	h.writeProfileIn(w, r, u, h.appLang(r))
}

// writeProfileIn writes u's profile with lang as the app's language.
func (h *handler) writeProfileIn(w http.ResponseWriter, r *http.Request, u directory.User, lang string) {
	p, err := h.profileOf(r.Context(), u)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	p.Language = lang
	writeJSON(w, http.StatusOK, p)
}

func (h *handler) getMe(w http.ResponseWriter, r *http.Request, m me) {
	h.writeProfile(w, r, m.cur.User)
}

func (h *handler) patchMe(w http.ResponseWriter, r *http.Request, m me) {
	var in struct {
		Username    *string `json:"username"`
		Email       *string `json:"email"`
		DisplayName *string `json:"display_name"`
		GivenName   *string `json:"given_name"`
		FamilyName  *string `json:"family_name"`
		Language    *string `json:"language"`
	}
	if !decode(w, r, &in) {
		return
	}
	u := m.cur.User
	// The user's language: their own to choose, no permission; kept in the browser's pick as well, so
	// that the sign-in pages agree (i18n-profile design.md Decision 3, language-pick design.md).
	lang := h.appLang(r)
	if in.Language != nil {
		if !h.setLanguage(w, r, u.ID, *in.Language, "language") {
			return
		}
		u.Locale, lang = *in.Language, *in.Language
	}
	// Fields equal to the current value are no change, and need no permission.
	same := func(v *string, cur string) *string {
		if v == nil || *v == cur {
			return nil
		}
		return v
	}
	p := directory.UserPatch{
		Username: same(in.Username, u.Username), Email: same(in.Email, u.Email),
		DisplayName: same(in.DisplayName, u.DisplayName), GivenName: same(in.GivenName, u.GivenName),
		FamilyName: same(in.FamilyName, u.FamilyName),
	}
	if p == (directory.UserPatch{}) {
		h.writeProfileIn(w, r, u, lang)
		return
	}
	// The email is changed only through the admin API, whatever the caller holds on herself.
	if p.Email != nil {
		apiError(w, http.StatusForbidden, "forbidden", "email_admin_only", "email")
		return
	}
	ok, err := h.access.CanUpdateUser(r.Context(), m.actor(), u.ID, p)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	if !ok {
		apiError(w, http.StatusForbidden, "forbidden", "names_only", "")
		return
	}
	u, err = h.dir.UpdateUser(r.Context(), m.actor(), u.ID, p)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	h.writeProfileIn(w, r, u, lang)
}

// setLanguage stores an offered language as the user's and keeps it as the browser's pick (keepPick:
// deleted when it is the browser's default), answering 422 naming field (the name the caller sent)
// for any other value and the store's error otherwise; false when it answered.
func (h *handler) setLanguage(w http.ResponseWriter, r *http.Request, id uuid.UUID, lang, field string) bool {
	if !i18n.IsOffered(lang) {
		apiError(w, http.StatusUnprocessableEntity, "invalid", "not_offered_language", field)
		return false
	}
	if err := h.dir.SetLocale(r.Context(), id, lang); err != nil {
		h.apiFail(w, r, err)
		return false
	}
	h.keepPick(w, r, lang, h.browserLang(r))
	return true
}

func (h *handler) putAvatar(w http.ResponseWriter, r *http.Request, m me) {
	if !hasType(w, r, "image/png", "image/jpeg", "image/webp") {
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, directory.MaxAvatarBytes+1))
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	if len(data) > directory.MaxAvatarBytes {
		apiError(w, http.StatusRequestEntityTooLarge, "too_large", "image_256k", "avatar")
		return
	}
	a, err := directory.NormalizeAvatar(data)
	if err == nil {
		err = h.changeAvatar(r.Context(), m, func(actor directory.Actor) error {
			return h.dir.SetAvatar(r.Context(), actor, m.cur.User.ID, a)
		})
	}
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) deleteAvatar(w http.ResponseWriter, r *http.Request, m me) {
	err := h.changeAvatar(r.Context(), m, func(actor directory.Actor) error {
		return h.dir.RemoveAvatar(r.Context(), actor, m.cur.User.ID)
	})
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeAvatar runs fn under access's avatar rule, which always allows the caller's own.
func (h *handler) changeAvatar(ctx context.Context, m me, fn func(directory.Actor) error) error {
	ok, err := h.access.CanChangeAvatar(ctx, m.actor(), m.cur.User.ID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("own avatar refused")
	}
	return fn(m.actor())
}

type sessionOut struct {
	ID          uuid.UUID `json:"id"`
	App         string    `json:"app"`      // "profile", "admin", or the client's client id
	AppName     string    `json:"app_name"` // "My profile", "Administration", or the client's display name
	AuthTime    time.Time `json:"auth_time"`
	LastSeenAt  time.Time `json:"last_seen_at"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"user_agent"`
	Current     bool      `json:"current"`      // My profile's session of this browser, the request's
	ThisBrowser bool      `json:"this_browser"` // held by the requesting browser (the same browser token)
}

// sessions lists the caller's sessions, one per application and browser (per-app-sign-ins
// design.md Decision 12). Which are this browser's is told from the token hash, which never
// leaves the server.
func (h *handler) sessions(w http.ResponseWriter, r *http.Request, m me) {
	list, err := h.auth.Sessions(r.Context(), m.cur.User.ID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	type named struct{ app, name string }
	names := map[string]named{}
	out := make([]sessionOut, 0, len(list))
	for _, s := range list {
		n, ok := names[s.App]
		if !ok {
			if n.app, err = h.auth.AppLabel(r.Context(), s.App); err == nil {
				n.name, err = h.appName(r.Context(), s.App)
			}
			if err != nil {
				h.apiFail(w, r, err)
				return
			}
			names[s.App] = n
		}
		out = append(out, sessionOut{
			ID: s.ID, App: n.app, AppName: n.name, AuthTime: s.AuthTime, LastSeenAt: s.LastSeenAt, IP: s.IP, UserAgent: s.UserAgent,
			Current: s.ID == m.cur.Session.ID, ThisBrowser: s.TokenHash == m.cur.Session.TokenHash,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// deviceSignInOut is one device sign-in of the caller as My profile lists it.
type deviceSignInOut struct {
	Ref        string    `json:"ref"`
	Client     string    `json:"client"`
	ClientName string    `json:"client_name"`
	Allowed    time.Time `json:"allowed"`
	LastUsed   time.Time `json:"last_used"`
	ValidUntil time.Time `json:"valid_until"`
}

// deviceSignIns lists the caller's device sign-ins with offline_access, newest first
// (device-sign-ins design.md Decision 3). They survive the sign-out of their session.
func (h *handler) deviceSignIns(w http.ResponseWriter, r *http.Request, m me) {
	list, err := h.oidc.DeviceSignIns(r.Context(), m.cur.User.ID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := make([]deviceSignInOut, 0, len(list))
	for _, d := range list {
		out = append(out, deviceSignInOut{Ref: d.Ref, Client: d.Client, ClientName: d.ClientName, Allowed: d.Allowed,
			LastUsed: d.LastUsed, ValidUntil: d.ValidUntil})
	}
	writeJSON(w, http.StatusOK, out)
}

// endDeviceSignIn ends one of the caller's device sign-ins by its reference. Another reference ends
// nothing and answers the same, as endSession does for sessions.
func (h *handler) endDeviceSignIn(w http.ResponseWriter, r *http.Request, m me) {
	if _, err := h.oidc.EndDeviceSignIn(r.Context(), m.cur.User.ID, r.PathValue("ref")); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// endSession ends one of the caller's sessions and every sign-in made in it, an admin session
// included; an unparsable or foreign id ends nothing and answers the same. Ending the current
// session clears the cookie when the browser then holds no valid session.
func (h *handler) endSession(w http.ResponseWriter, r *http.Request, m me) {
	if id, err := uuid.Parse(r.PathValue("id")); err == nil {
		holds, err := h.signOut(r, m.cur.User.ID, id, m.cookie)
		if err != nil {
			h.apiFail(w, r, err)
			return
		}
		if id == m.cur.Session.ID && !holds {
			clearCookie(w)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type rememberedOut struct {
	ID          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	LastUsedAt  time.Time `json:"last_used_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"user_agent"`
	ThisBrowser bool      `json:"this_browser"` // the one the requesting browser's remembered cookie names
}

// rememberedList is GET /api/me/remembered: the caller's remembered sign-ins, one per browser that
// remembers them (remember-me design.md Decision 13).
func (h *handler) rememberedList(w http.ResponseWriter, r *http.Request, m me) {
	list, err := h.auth.RememberedList(r.Context(), m.cur.User.ID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := make([]rememberedOut, 0, len(list))
	for _, x := range list {
		out = append(out, rememberedOut{ID: x.ID, CreatedAt: x.CreatedAt, LastUsedAt: x.LastUsedAt, ExpiresAt: x.ExpiresAt,
			IP: x.IP, UserAgent: x.UserAgent, ThisBrowser: m.remembered != nil && *m.remembered == x.ID})
	}
	writeJSON(w, http.StatusOK, out)
}

// forgetRemembered is DELETE /api/me/remembered/{id}. This browser's is "Forget this browser", as
// the sign-in page's ×: the caller's sessions in this browser end too and the cookies are
// cleared, so the app then goes to the sign-in page. Another browser's ends only that row; an
// unparsable or foreign id ends nothing and answers the same.
func (h *handler) forgetRemembered(w http.ResponseWriter, r *http.Request, m me) {
	id, err := uuid.Parse(r.PathValue("id"))
	switch {
	case err != nil:
	case m.remembered != nil && *m.remembered == id:
		req := auth.Requester{Addr: h.ip.of(r), UserAgent: r.UserAgent(), Remembered: m.remembered}
		if rv, err := h.auth.Remembered(r.Context(), m.remembered); err != nil {
			h.apiFail(w, r, err)
			return
		} else if rv != nil && rv.User.ID == m.cur.User.ID {
			if err := h.forgetBrowser(w, r, req, m.cookie, "profile"); err != nil {
				h.apiFail(w, r, err)
				return
			}
		}
	default:
		if _, err := h.auth.ForgetByID(r.Context(), m.cur.User, id); err != nil {
			h.apiFail(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// consentOut is one application the caller allowed, as "Allowed apps" lists it (client-consent
// design.md Decision 11).
type consentOut struct {
	ID        uuid.UUID `json:"id"` // the client's object id
	ClientID  string    `json:"client_id"`
	Name      string    `json:"name"`
	LogoURL   *string   `json:"logo_url,omitempty"`
	Scopes    []string  `json:"scopes"`
	GrantedAt time.Time `json:"granted_at"`
}

// consents is GET /api/me/consents: the caller's stored consents to clients that ask, by name. A
// consent to a client now implicit is not listed: its Revoke would change nothing the user could see.
func (h *handler) consents(w http.ResponseWriter, r *http.Request, m me) {
	list, err := h.dir.ListConsents(r.Context(), m.cur.User.ID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}
	out := []consentOut{}
	for _, a := range list {
		if a.Client.ImplicitConsent {
			continue
		}
		out = append(out, consentOut{ID: a.Client.ID, ClientID: a.Client.Slug, Name: a.Client.Name,
			LogoURL: clientLogoURL(a.Client.ID, a.Client.Logo), Scopes: a.Scope, GrantedAt: a.GrantedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

// revokeConsent is DELETE /api/me/consents/{id}: the caller's consent to the client goes, with every
// sign-in of the caller to it; the sessions stay (client-consent design.md Decision 10). 404 when
// the caller holds no listed consent to it.
func (h *handler) revokeConsent(w http.ResponseWriter, r *http.Request, m me) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err == nil {
		err = h.oidc.RevokeConsent(r.Context(), m.actor(), m.cur.User.ID, id)
	} else {
		err = directory.ErrNotFound
	}
	switch {
	case errors.Is(err, directory.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found", "", "")
	case err != nil:
		h.apiFail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
