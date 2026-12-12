package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

const maxForm = 64 << 10

// discoveryDocument is built once, from the configured issuer (design.md Decision 15).
func discoveryDocument(issuer string) []byte {
	auth := []string{"client_secret_basic", "client_secret_post", "none"}
	b, _ := json.Marshal(map[string]any{
		"issuer":                                        issuer,
		"authorization_endpoint":                        issuer + "/oauth2/authorize",
		"token_endpoint":                                issuer + "/oauth2/token",
		"userinfo_endpoint":                             issuer + "/oauth2/userinfo",
		"jwks_uri":                                      issuer + "/oauth2/jwks",
		"revocation_endpoint":                           issuer + "/oauth2/revoke",
		"introspection_endpoint":                        issuer + "/oauth2/introspect",
		"end_session_endpoint":                          issuer + "/oauth2/logout",
		"response_types_supported":                      []string{"code"},
		"response_modes_supported":                      []string{"query"},
		"grant_types_supported":                         grantTypes,
		"device_authorization_endpoint":                 issuer + "/oauth2/device_authorization",
		"subject_types_supported":                       []string{"public"},
		"id_token_signing_alg_values_supported":         []string{"RS256"},
		"token_endpoint_auth_methods_supported":         auth,
		"revocation_endpoint_auth_methods_supported":    auth,
		"introspection_endpoint_auth_methods_supported": auth[:2],
		"code_challenge_methods_supported":              []string{"S256"},
		"ui_locales_supported":                          i18n.Offered,
		"scopes_supported":                              knownScopes,
		"claims_supported": []string{"sub", "iss", "aud", "exp", "iat", "auth_time", "nonce", "amr", "acr", "sid",
			"name", "preferred_username", "given_name", "family_name", "picture", "locale", "updated_at", "email", "email_verified", "groups"},
		"acr_values_supported":                           []string{"pwd", "mfa"},
		"prompt_values_supported":                        []string{"none", "login", "select_account", "consent"},
		"authorization_response_iss_parameter_supported": true,
		"claims_parameter_supported":                     false,
		"request_parameter_supported":                    false,
		"request_uri_parameter_supported":                false,
	})
	return b
}

// Mount adds the machine endpoints to mux: no session cookie, no CrossOriginProtection, CORS
// for any origin without credentials (design.md Decision 15).
func (s *Service) Mount(mux *http.ServeMux) {
	for path, routes := range map[string]map[string]http.HandlerFunc{
		"/.well-known/openid-configuration": {"GET": s.handleDiscovery},
		"/oauth2/jwks":                      {"GET": s.handleJWKS},
		"/oauth2/token":                     {"POST": s.handleToken},
		"/oauth2/userinfo":                  {"GET": s.handleUserInfo, "POST": s.handleUserInfo},
		"/oauth2/revoke":                    {"POST": s.handleRevoke},
		"/oauth2/introspect":                {"POST": s.handleIntrospect},
		"/oauth2/device_authorization":      {"POST": s.handleDeviceAuthorization},
	} {
		for method, fn := range routes {
			mux.Handle(method+" "+path, cors(fn))
		}
		mux.HandleFunc("OPTIONS "+path, func(w http.ResponseWriter, _ *http.Request) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Access-Control-Allow-Methods", "GET, POST")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
		})
	}
}

func cors(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fn(w, r)
	})
}

// writeJSON writes a JSON answer, never cached: every one carries tokens or per-caller state.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// answer writes a protocol error, or a 500 for anything else.
func (s *Service) answer(w http.ResponseWriter, r *http.Request, err error) {
	var pe *protoError
	if errors.As(err, &pe) {
		if pe.basic {
			w.Header().Set("WWW-Authenticate", `Basic realm="idp"`)
		}
		body := map[string]string{"error": pe.code}
		if pe.desc != "" {
			body["error_description"] = pe.desc
		}
		writeJSON(w, pe.status, body)
		return
	}
	if !errors.Is(err, context.Canceled) {
		s.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "method", r.Method, "error", err)
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
}

// form parses a form-encoded body of at most 64 KiB; a parameter given twice is refused.
func form(w http.ResponseWriter, r *http.Request) (url.Values, error) {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/x-www-form-urlencoded" {
		return nil, badRequest("invalid_request", "the body must be application/x-www-form-urlencoded")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		return nil, badRequest("invalid_request", "the body is not a valid form")
	}
	for _, v := range r.PostForm {
		if len(v) > 1 {
			return nil, badRequest("invalid_request", "a parameter is given more than once")
		}
	}
	return r.PostForm, nil
}

func (s *Service) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(s.discovery)
}

func (s *Service) handleJWKS(w http.ResponseWriter, r *http.Request) {
	ks, err := s.keyset(r.Context(), false)
	if err != nil {
		s.answer(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(ks.jwks)
}

func (s *Service) handleToken(w http.ResponseWriter, r *http.Request) {
	var c directory.Client
	f, err := form(w, r)
	if err == nil {
		c, err = s.authenticate(r.Context(), r, f)
	}
	var resp tokenResponse
	if err == nil {
		resp, err = s.token(r.Context(), c, f)
	}
	if err != nil {
		s.refused(r.Context(), "token request refused", c, f, err)
		s.answer(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// refused logs a protocol refusal of the token or the device authorization endpoint as msg.
// Nothing from the request is logged except a client id that resolved to a client and a grant type
// that is one of those supported: the rest is caller-controlled text, where secrets get pasted.
func (s *Service) refused(ctx context.Context, msg string, c directory.Client, f url.Values, err error) {
	var pe *protoError
	if !errors.As(err, &pe) {
		return // a 500: answer logs it as request failed
	}
	level := slog.LevelInfo
	switch {
	case pe.code == "invalid_client":
		level = slog.LevelWarn // a misconfigured relying party, or someone guessing secrets
	case deviceWaiting(f, pe):
		level = slog.LevelDebug // a device waiting for its user, every few seconds (device-code design.md Decision 11)
	}
	attrs := []any{"error", pe.code, "reason", pe.desc}
	if gt := f.Get("grant_type"); slices.Contains(grantTypes, gt) {
		attrs = append(attrs, "grant_type", gt)
	}
	if c.ID != uuid.Nil {
		attrs = append(attrs, "client_id", c.Slug)
	}
	s.log.Log(ctx, level, msg, attrs...)
}

// handleUserInfo answers OIDC UserInfo. The access token comes in the Authorization header or, on a
// POST with a form body, as its access_token parameter (RFC 6750 sections 2.1, 2.2); never in the
// query string, and never both ways at once (section 2: 400 invalid_request).
func (s *Service) handleUserInfo(w http.ResponseWriter, r *http.Request) {
	header := r.Header.Get("Authorization")
	scheme, t, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		t = ""
	}
	t = strings.TrimSpace(t)
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); r.Method == http.MethodPost && mt == "application/x-www-form-urlencoded" {
		f, err := form(w, r)
		if err != nil {
			s.answer(w, r, err)
			return
		}
		if f.Has("access_token") {
			if header != "" {
				s.answer(w, r, badRequest("invalid_request", "the access token is given more than one way"))
				return
			}
			t = f.Get("access_token")
		}
	}
	var m map[string]any
	err := errToken
	if t != "" {
		m, err = s.UserInfo(r.Context(), t)
	}
	switch {
	case errors.Is(err, errToken):
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{})
	case err != nil:
		s.answer(w, r, err)
	default:
		writeJSON(w, http.StatusOK, m)
	}
}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) {
	f, err := form(w, r)
	if err != nil {
		s.answer(w, r, err)
		return
	}
	c, err := s.authenticate(r.Context(), r, f)
	if err == nil {
		err = s.Revoke(r.Context(), c, f.Get("token"))
	}
	if err != nil {
		s.answer(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func (s *Service) handleIntrospect(w http.ResponseWriter, r *http.Request) {
	f, err := form(w, r)
	if err != nil {
		s.answer(w, r, err)
		return
	}
	c, err := s.authenticate(r.Context(), r, f)
	if err == nil && !c.Confidential {
		err = invalidClient(false)
	}
	if err != nil {
		s.answer(w, r, err)
		return
	}
	m, err := s.Introspect(r.Context(), c, f.Get("token"))
	if err != nil {
		s.answer(w, r, err)
		return
	}
	if m == nil {
		m = map[string]any{"active": false}
	}
	writeJSON(w, http.StatusOK, m)
}
