package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The admin app's entry (admin-api design.md Decision 5, admin-session design.md Decision 1): an
// authorization-code flow of the built-in admin client against the base host, the same in both
// layouts, under /admin/login on the origin that serves the admin app. One cookie per flow, named
// by the first 8 characters of its state, sealed for 10 minutes. A callback that finds no valid flow
// cookie restarts the flow once; the restarted flow's state ends in restartMark, which the base
// host echoes, so a second failure ends at the error page even without cookies (admin-flow-restart
// design.md Decisions 1, 2).
const (
	adminFlowPrefix  = "__Host-idp_admin_flow_"
	adminFlowTTL     = 10 * time.Minute
	adminFlowPurpose = "idp/admin-flow"
	adminDefault     = "/admin/"
	adminEntry       = "/admin/login"
	restartMark      = ".r"
)

type adminFlow struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Return   string `json:"r"`
	// Made orders a browser's flows: only the newest earlier one is kept (admin-flow-cookies).
	Made int64 `json:"m,omitempty"`
}

var b64 = base64.RawURLEncoding

// mountAdminHost adds the admin host's own routes: / and the admin API.
func (h *handler) mountAdminHost(mux *http.ServeMux) {
	mux.Handle("GET /{$}", h.plain(func(w http.ResponseWriter, _ *http.Request) { redirect(w, adminDefault) }))
	h.mountAdminAPI(mux)
}

// mountAdminEntry adds the admin app's entry and sign-out on the origin that serves it.
func (h *handler) mountAdminEntry(mux *http.ServeMux) {
	cop := http.NewCrossOriginProtection()
	mux.Handle("GET "+adminEntry, h.plain(h.adminLogin))
	mux.Handle("GET "+adminEntry+"/callback", h.plain(h.adminCallback))
	mux.Handle("POST /admin/logout", cop.Handler(h.plain(h.adminLogout)))
}

// plain sets the page headers; the admin entry never reads the idp session cookie.
func (h *handler) plain(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Cache-Control", "no-store")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", csp)
		readForm(w, r)
		h.setPick(w, r, "")
		fn(w, r)
	})
}

// adminGate lets a request with an admin session through to the admin app, in the language appLang
// decides for the browser, and starts the entry for any other. The admin cookie is SameSite=Strict, so a navigation that arrives from another
// site (a link in a mail, the base host of the separate layout after the callback) does not carry
// it: such a request is answered by a page that loads the same address again from this origin,
// which does (admin-session design.md Decision 3).
func (h *handler) adminGate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	u, err := h.caller(w, r)
	if err != nil {
		h.fail(w, r, err)
		return "", "", false
	}
	if u != nil {
		h.setPick(w, r, "")
		lang := h.appLang(r)
		return lang, i18n.Dir(lang), true
	}
	if _, err := r.Cookie(adminCookie); err != nil && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", csp)
		self := r.URL.RequestURI()
		h.render(w, r, http.StatusOK, "notice", &view{Notice: i18n.MsgAdminOpening, Link: self, LinkText: i18n.LinkContinue, Refresh: self})
		return "", "", false
	}
	// The whole path with its query, so that a deep link keeps its filters (review L8).
	redirect(w, adminEntry+"?return="+strings.ReplaceAll(url.QueryEscape(r.URL.RequestURI()), "%2F", "/"))
	return "", "", false
}

// toAdminHost answers /admin… on the base host of the separate layout: 308 to the admin host.
func (h *handler) toAdminHost(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Location", h.adminURL+r.URL.EscapedPath())
	w.WriteHeader(http.StatusPermanentRedirect)
}

// mountDocsRedirect answers /docs and /docs/… on the admin host with 302 to the same path and query on the base
// host, where the documentation is served (platform spec: Embedded documentation). A temporary answer: the
// documentation may move.
func (h *handler) mountDocsRedirect(mux *http.ServeMux) {
	to := func(w http.ResponseWriter, r *http.Request) {
		target := h.baseURL + r.URL.EscapedPath()
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", target)
		w.WriteHeader(http.StatusFound)
	}
	mux.HandleFunc("GET /docs", to)
	mux.HandleFunc("GET /docs/{path...}", to)
}

// adminLogin is GET /admin/login: the authorization-code flow with PKCE against the base host, for
// the built-in admin client.
func (h *handler) adminLogin(w http.ResponseWriter, r *http.Request) {
	ret := safeReturnOr(r.URL.Query().Get("return"), adminDefault)
	// Bounded as the sign-in flow's return is, so that a flow cookie stays far below the browser's
	// 4 KB per cookie (admin-flow-cookies design.md Decision 1).
	if b, err := json.Marshal(ret); err != nil || len(b) > auth.MaxFlowReturn {
		ret = adminDefault
	}
	f := adminFlow{State: kek.Token(), Verifier: kek.Token(), Return: ret, Made: time.Now().UnixNano()}
	h.expireAdminFlows(w, r)
	if r.URL.Query().Get("restart") == "1" {
		f.State += restartMark
	}
	sealed, err := h.keys.Seal(adminFlowPurpose, f, adminFlowTTL)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	cookie(w, adminFlowPrefix+f.State[:8], sealed, int(adminFlowTTL.Seconds()), http.SameSiteLaxMode)
	challenge := sha256.Sum256([]byte(f.Verifier))
	redirect(w, h.baseURL+"/oauth2/authorize?"+url.Values{
		"response_type": {"code"}, "client_id": {oidc.AdminClientSlug}, "redirect_uri": {oidc.AdminCallback(h.adminOrigin())},
		"scope": {"openid"}, "state": {f.State}, "code_challenge": {b64.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}.Encode())
}

// expireAdminFlows expires the browser's earlier admin flow cookies but the newest one, so that
// with the flow being started the browser holds two at most (admin-flow-cookies design.md
// Decision 2): a page that opens /admin/login over and over can no longer fill the Cookie header.
// Two tabs entering at once still both finish.
func (h *handler) expireAdminFlows(w http.ResponseWriter, r *http.Request) {
	keep, newest := "", int64(-1)
	var names []string
	for _, c := range r.Cookies() {
		if !strings.HasPrefix(c.Name, adminFlowPrefix) || slices.Contains(names, c.Name) {
			continue
		}
		names = append(names, c.Name)
		var f adminFlow
		if h.keys.Open(adminFlowPurpose, c.Value, &f) == nil && f.Made > newest {
			keep, newest = c.Name, f.Made
		}
	}
	for _, n := range names {
		if n != keep {
			cookie(w, n, "", -1, http.SameSiteLaxMode)
		}
	}
}

// adminCallback is GET /admin/login/callback: the flow's own cookie, its state and the issuer must
// match before the code is redeemed. A well-formed response (no error, our issuer) without a
// valid flow cookie redeems nothing and restarts the sign-in once (/admin/login?restart=1); any other
// failure, and a restarted flow failing again, sets nothing and offers to start again.
func (h *handler) adminCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	failed := func() {
		h.render(w, r, http.StatusBadRequest, "notice", &view{Notice: i18n.MsgAdminFailed, Link: adminEntry + "?return=" + adminDefault, LinkText: i18n.LinkTryAgain})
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
			redirect(w, adminEntry+"?restart=1")
		}
		return
	}
	session, err := h.oidc.AdminSignIn(r.Context(), q.Get("code"), f.Verifier)
	if errors.Is(err, oidc.ErrAdminSignIn) {
		failed()
		return
	} else if err != nil {
		h.fail(w, r, err)
		return
	}
	if c, err := r.Cookie(adminCookie); err == nil && c.Value != "" {
		// The browser's previous admin session ends with its cookie (review L3).
		if err := h.oidc.AdminReplaced(r.Context(), c.Value); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	setAdminCookie(w, session)
	cookie(w, name, "", -1, http.SameSiteLaxMode)
	redirect(w, f.Return)
}

// adminLogout is POST /admin/logout, the admin app's sign-out (per-app-sign-ins design.md Decision
// 8): it ends the admin session and the admin app's session it was made from, and goes to the
// admin entry, whose authorization request finds no session for the admin app and shows the
// sign-in page for the administration. The browser's other sessions, My profile's included, stay,
// and so does the idp session cookie.
func (h *handler) adminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(adminCookie); err == nil && c.Value != "" {
		if err := h.oidc.AdminSignOut(r.Context(), c.Value); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	clearAdminCookie(w)
	redirect(w, adminEntry)
}

// adminOrigin is the origin that serves the admin app: IDP_ADMIN_URL, else the base URL.
func (h *handler) adminOrigin() string {
	if h.adminURL != "" {
		return h.adminURL
	}
	return h.baseURL
}
