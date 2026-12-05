package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The separate admin host's sign-in flow (admin-api design.md Decision 5): one cookie per flow,
// named by the first 8 characters of its state, sealed for 10 minutes. A callback that finds no
// valid flow cookie restarts the flow once; the restarted flow's state ends in restartMark, which
// the base host echoes, so a second failure ends at the error page even without cookies
// (admin-flow-restart design.md Decisions 1, 2).
const (
	adminFlowPrefix  = "__Host-idp_admin_flow_"
	adminFlowTTL     = 10 * time.Minute
	adminFlowPurpose = "idp/admin-flow"
	adminDefault     = "/admin/"
	msgAdminFailed   = "Signing in to the administration failed."
	restartMark      = ".r"
)

type adminFlow struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Return   string `json:"r"`
}

var b64 = base64.RawURLEncoding

func random32() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}

// mountAdminHost adds the admin host's own routes: its sign-in and sign-out, / and the admin API.
func (h *handler) mountAdminHost(mux *http.ServeMux) {
	cop := http.NewCrossOriginProtection()
	mux.Handle("GET /login", h.plain(h.adminLogin))
	mux.Handle("GET /login/callback", h.plain(h.adminCallback))
	mux.Handle("GET /logout", h.plain(func(w http.ResponseWriter, r *http.Request) {
		h.render(w, r, http.StatusOK, "logout", &view{})
	}))
	mux.Handle("POST /logout", cop.Handler(h.plain(h.adminLogout)))
	mux.Handle("GET /{$}", h.plain(func(w http.ResponseWriter, _ *http.Request) { redirect(w, adminDefault) }))
	h.mountAdminAPI(mux)
}

// plain sets the page headers; the admin host never reads the idp session cookie.
func (h *handler) plain(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Cache-Control", "no-store")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", csp)
		readForm(w, r)
		fn(w, r)
	})
}

// adminGate lets a request with an admin session through to the admin app and starts the
// sign-in for any other.
func (h *handler) adminGate(w http.ResponseWriter, r *http.Request) bool {
	u, err := h.caller(w, r)
	if err != nil {
		h.fail(w, r, err)
		return false
	}
	if u == nil {
		redirect(w, "/login?return="+strings.ReplaceAll(url.QueryEscape(r.URL.Path), "%2F", "/"))
		return false
	}
	return true
}

// toAdminHost answers /admin… on the base host of the separate layout: 308 to the admin host.
func (h *handler) toAdminHost(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Location", h.adminURL+r.URL.EscapedPath())
	w.WriteHeader(http.StatusPermanentRedirect)
}

// adminLogin is GET /login on the admin host: the authorization-code flow with PKCE against the
// base host, for the built-in admin client.
func (h *handler) adminLogin(w http.ResponseWriter, r *http.Request) {
	f := adminFlow{State: random32(), Verifier: random32(), Return: safeReturnOr(r.URL.Query().Get("return"), adminDefault)}
	if r.URL.Query().Get("restart") == "1" {
		f.State += restartMark
	}
	sealed, err := h.keys.Seal(adminFlowPurpose, f, adminFlowTTL)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: adminFlowPrefix + f.State[:8], Value: sealed, Path: "/", MaxAge: int(adminFlowTTL.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	challenge := sha256.Sum256([]byte(f.Verifier))
	redirect(w, h.baseURL+"/oauth2/authorize?"+url.Values{
		"response_type": {"code"}, "client_id": {oidc.AdminClientSlug}, "redirect_uri": {oidc.AdminCallback(h.adminURL)},
		"scope": {"openid"}, "state": {f.State}, "code_challenge": {b64.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}.Encode())
}

// adminCallback is GET /login/callback: the flow's own cookie, its state and the issuer must
// match before the code is redeemed. A well-formed response (no error, our issuer) without a
// valid flow cookie redeems nothing and restarts the sign-in once (/login?restart=1); any other
// failure, and a restarted flow failing again, sets nothing and offers to start again.
func (h *handler) adminCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	failed := func() {
		h.render(w, r, http.StatusBadRequest, "notice", &view{Notice: msgAdminFailed, Link: "/login?return=" + adminDefault, LinkText: "Try again"})
	}
	if q.Has("error") || q.Get("iss") != h.baseURL {
		failed()
		return
	}
	state := q.Get("state")
	var f adminFlow
	var name string
	if len(state) >= 8 {
		name = adminFlowPrefix + state[:8]
	}
	if c, err := r.Cookie(name); name == "" || err != nil || h.keys.Open(adminFlowPurpose, c.Value, &f) != nil ||
		subtle.ConstantTimeCompare([]byte(f.State), []byte(state)) != 1 {
		if strings.HasSuffix(state, restartMark) {
			failed()
		} else {
			redirect(w, "/login?restart=1")
		}
		return
	}
	cookie, err := h.oidc.AdminSignIn(r.Context(), q.Get("code"), f.Verifier)
	if errors.Is(err, oidc.ErrAdminSignIn) {
		failed()
		return
	} else if err != nil {
		h.fail(w, r, err)
		return
	}
	setAdminCookie(w, cookie)
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	redirect(w, f.Return)
}

// adminLogout is POST /logout on the admin host: it ends the idp session the admin session was
// signed in through, and with it every sign-in made in it (design.md Decision 7).
func (h *handler) adminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(adminCookie); err == nil && c.Value != "" {
		as, _, err := h.oidc.AdminSession(r.Context(), c.Value) // whether it meets the policy or not
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if as != nil {
			if err := h.oidc.EndSessionGrants(r.Context(), as.SessionID); err != nil {
				h.fail(w, r, err)
				return
			}
			if err := h.auth.Logout(r.Context(), as.SessionID); err != nil {
				h.fail(w, r, err)
				return
			}
		}
	}
	clearAdminCookie(w)
	redirect(w, adminDefault)
}
