// Package web is every browser-facing endpoint of the idp: the server-rendered pages (sign-in,
// second factor, email verification, sign-out, password reset, the resume of a remembered sign-in;
// html/template escapes every value; scripts only for passkeys, the recovery codes' copy button and
// the browser key of "Remember me"), the public attributions page at
// /attributions with its licence files, the profile app under /profile/,
// its self-service JSON API under /api/me/, the public avatar URL, and the admin app under
// /admin/ with the admin API under the rest of /api/, on the base host or on a separate admin
// host with its own sign-in (admin-api design.md).
package web

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/docs"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
	"gitlab.rand0m.me/share/idp/backend/internal/spa"
)

const cookieName = "__Host-idp_session"

const csp = "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'"

// cspScripts is the policy of the pages that carry the passkey script, the recovery codes' copy
// script, the browser key's script, the mail code's script or the authenticator code's boxes: csp plus the idp's own
// scripts, no inline script.
const cspScripts = csp + "; script-src 'self'"

// scripted are the templates rendered with cspScripts, whichever route and status renders them:
// the pages offering a passkey or "Remember me", the resume page, the recovery codes page, the
// mail code page and the device code page.
var scripted = map[string]bool{"login": true, "login-password": true, "mfa": true, "enrol-passkey": true, "recovery": true,
	"password-new": true, "resume": true, "code": true, "device": true}

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/idp.css
var stylesheet []byte

//go:embed static/passkey.js
var passkeyScript []byte

//go:embed static/recovery.js
var recoveryScript []byte

//go:embed static/code.js
var codeScript []byte

//go:embed static/digits.js
var digitsScript []byte

//go:embed static/remember.js
var rememberScript []byte

// staticFiles are the pages' stylesheet and scripts under /static/, served by name.
var staticFiles = map[string]http.HandlerFunc{
	"idp.css":     revalidated("text/css; charset=utf-8", stylesheet),
	"passkey.js":  revalidated("text/javascript; charset=utf-8", passkeyScript),
	"code.js":     revalidated("text/javascript; charset=utf-8", codeScript),
	"digits.js":   revalidated("text/javascript; charset=utf-8", digitsScript),
	"recovery.js": revalidated("text/javascript; charset=utf-8", recoveryScript),
	"remember.js": revalidated("text/javascript; charset=utf-8", rememberScript),
}

// The punch mark (docs/brand/favicon.svg), as the pages' and the apps' icon; also at /favicon.ico, which browsers ask for
// on pages without an icon link (SVG: every current browser takes it there).
//
//go:embed static/favicon.svg
var favicon []byte

// Lucide's licence (the ISC part of its LICENSE, 1.70.0), shown on /attributions: the sign-in
// pages draw its icons inline (plug, copy, the account menu's, the chip's and the pages' marks), also in a binary built without the web apps.
//
//go:embed static/lucide-ISC.txt
var iconLicence string

// pages are parsed once per offered language, at start, with t and tn bound to the language
// (i18n-sign-in design.md Decision 2): a broken template stops the binary, not a request.
var pages = func() map[string]map[string]*template.Template {
	all := map[string]map[string]*template.Template{}
	for _, lang := range i18n.Offered {
		all[lang] = parsePages(lang)
	}
	return all
}()

func parsePages(lang string) map[string]*template.Template {
	m := map[string]*template.Template{}
	for _, name := range []string{"login", "login-password", "mfa", "logout", "code", "password-new", "notice", "signup", "signup-confirm", "attributions",
		"enrol", "enrol-totp", "enrol-passkey", "recovery", "unavailable", "resume", "consent", "device", "device-confirm"} {
		files := []string{"templates/layout.html", "templates/" + name + ".html"}
		if name == "login" || name == "login-password" {
			files = append(files, "templates/passkey-signin.html") // the sign-in pages' passkey form
		}
		m[name] = template.Must(template.New("layout.html").Funcs(pageFuncs).Funcs(i18n.Funcs(lang)).ParseFS(templateFS, files...))
	}
	return m
}

// pageFuncs are the templates' functions: initial is what a chip shows in its disc, the first letter
// of a name, upper-cased (sign-in-pages-situation design.md Decision 2).
// back is the flow's way back to the sign-in page: it never resumes the remembered sign-in behind
// the user's back, keeps a forced sign-in forced, and keeps the return target (remember-me
// design.md Decision 7).
var pageFuncs = template.FuncMap{"initial": func(name string) string {
	r, _ := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError {
		return ""
	}
	return strings.ToUpper(string(r))
}, "back": backToLogin}

// backToLogin is the sign-in page for ret ("" for none) with noresume=1, and prompt=login when
// forced, with another=1 when the forced page was the account choice's "Another account"
// (account-choice design.md Decision 6).
func backToLogin(ret string, forced bool, another ...bool) string {
	v := "/login?noresume=1"
	if forced {
		v += "&prompt=login"
		if len(another) > 0 && another[0] {
			v += "&another=1"
		}
	}
	if ret != "" {
		v += "&return=" + url.QueryEscape(ret)
	}
	return v
}

// Deps is what the pages and the self-service API need.
type Deps struct {
	Auth           *auth.Service
	Dir            *directory.Service
	Access         *access.Service
	OIDC           *oidc.Service  // nil: no /oauth2/authorize, /oauth2/logout or /api/me/applications
	TrustedProxies []netip.Prefix // IDP_TRUSTED_PROXIES
	Log            *slog.Logger
	BaseURL        string       // IDP_BASE_URL, the issuer
	AdminURL       string       // IDP_ADMIN_URL; "" for one host. Needs OIDC and Keys.
	Keys           *kek.Keyring // seals the admin host's sign-in flow
	// Profile and Admin are the apps' builds, Docs the documentation site's; nil means the one
	// embedded in the binary, if any.
	Profile, Admin, Docs fs.FS
	Version              string // the build's version, shown in the apps' footer
	// DefaultLanguage is IDP_DEFAULT_LANGUAGE: the pages' language where nothing else decides one;
	// "" means "en".
	DefaultLanguage string
}

type handler struct {
	auth   *auth.Service
	dir    *directory.Service
	access *access.Service
	oidc   *oidc.Service
	ip     *clientIP
	log    *slog.Logger
	keys   *kek.Keyring

	baseURL, adminURL string
	version           string
	defaultLang       string // IDP_DEFAULT_LANGUAGE

	profileBuilt, adminBuilt bool // the apps' builds are in the binary (or Deps)
}

// state is what the middleware found out about a request (per-app-sign-ins design.md Decisions 2,
// 5): the browser token and the browser's session for the application the page acts for.
type state struct {
	cookie string        // the raw browser token (the session cookie), "" when none
	app    string        // the application the page acts for: auth.AppProfile or a client's object id; "" for none yet
	cur    *auth.Current // the browser's valid session for app, nil when there is none
	// ret is a return target naming app (an authorization request of its client), "" for My
	// profile: where the top bar's "Sign out" acts when the page has no return target of its own.
	ret string
	// remembered is the remembered sign-in the remembered cookie names (remember-me design.md
	// Decision 2), nil for none or a value the idp did not seal; rememberRaw the cookie's value,
	// "" for none, resent as it is when a resume renews it.
	remembered  *uuid.UUID
	rememberRaw string
}

// Mounts are the routes of each host: Base for the base host, Admin for the admin host (nil in
// the one-host layout, where Base serves the admin app and API too).
type Mounts struct {
	Base, Admin func(*http.ServeMux)
	// ClientAddr resolves a request's client address as the pages do (IDP_TRUSTED_PROXIES), for
	// the server's access log and the audit trail.
	ClientAddr func(*http.Request) netip.Addr
}

// Mount returns the routes of the pages, the apps and their APIs.
func Mount(d Deps) Mounts {
	// A sign-up's scope is its return target's client, as the page's theme (self-signup
	// design.md Decision 3).
	h := &handler{auth: d.Auth, dir: d.Dir, access: d.Access, oidc: d.OIDC, ip: &clientIP{trusted: d.TrustedProxies, log: d.Log}, log: d.Log,
		keys: d.Keys, baseURL: d.BaseURL, adminURL: d.AdminURL, version: d.Version, defaultLang: d.DefaultLanguage}
	if !i18n.IsOffered(h.defaultLang) {
		h.defaultLang = "en"
	}
	profile, admin := d.Profile, d.Admin
	if profile == nil {
		profile, _ = spa.App("profile")
	}
	if admin == nil {
		admin, _ = spa.App("admin")
	}
	h.profileBuilt, h.adminBuilt = profile != nil, admin != nil
	if d.Auth != nil {
		d.Auth.Requirement = h.requirementOf
		d.Auth.App = h.appOf
		if d.OIDC != nil {
			d.Auth.Asks = d.OIDC.Asks
			d.Auth.Chosen = d.OIDC.Chosen
		}
	}
	site := d.Docs
	if site == nil {
		site, _ = docs.Site()
	}
	m := Mounts{ClientAddr: h.ip.of, Base: func(mux *http.ServeMux) {
		cop := http.NewCrossOriginProtection()
		routes := map[string]func(http.ResponseWriter, *http.Request, *state){
			"GET /{$}":                  h.root,
			"GET /login":                h.loginForm,
			"POST /login":               h.login,
			"GET /login/password":       h.passwordForm,
			"POST /login/password":      h.password,
			"POST /login/choose":        h.choose,
			"GET /logout":               h.logoutForm,
			"POST /logout":              h.logout,
			"POST /login/forgot":        h.forgot,
			"GET /login/code":           h.codeForm,
			"POST /login/code":          h.code,
			"GET /login/password-new":   h.newPasswordForm,
			"POST /login/password-new":  h.newPassword,
			"GET /account":              h.account,
			"GET /login/mfa":            h.mfaForm,
			"GET /login/unavailable":    h.unavailable,
			"POST /login/mfa":           h.mfa,
			"POST /login/passkey":       h.passkeyLogin,
			"GET /login/enrol":          h.enrolForm,
			"POST /login/enrol":         h.enrolSkip,
			"GET /login/enrol/totp":     h.enrolTOTPForm,
			"POST /login/enrol/totp":    h.enrolTOTP,
			"GET /login/enrol/passkey":  h.enrolPasskeyForm,
			"POST /login/enrol/passkey": h.enrolPasskey,
			"GET /signup":               h.signupForm,
			"POST /signup":              h.signup,
			"GET /signup/verify":        h.signupVerifyForm,
			"POST /signup/verify":       h.signupVerify,
			"GET /login/resume":         h.resumeForm,
			"POST /login/resume":        h.resume,
			"POST /login/continue":      h.continueAs,
			"POST /login/forget":        h.forget,
		}
		if h.oidc != nil {
			routes["GET /oauth2/authorize"] = h.authorize
			routes["GET /oauth2/logout"] = h.rpLogout
			routes["POST /oauth2/logout"] = h.rpLogout
			routes["POST /oauth2/consent"] = h.consent
			routes["GET /device"] = h.deviceForm
			routes["POST /device"] = h.device
			routes["GET /device/confirm"] = h.deviceConfirmForm
			routes["POST /device/confirm"] = h.deviceConfirm
		}
		for pattern, fn := range routes {
			mux.Handle(pattern, cop.Handler(h.page(fn)))
		}
		if h.oidc != nil {
			// Cross-site by design (OIDC Core 3.1.2.1): outside CrossOriginProtection, it only
			// redirects to the GET (oidc-conformance design.md Decision 3).
			mux.Handle("POST /oauth2/authorize", h.page(h.authorizePost))
		}
		h.mountAPI(mux)
		mux.Handle("GET /profile/{path...}", spa.Handler("profile", profile, h.gate))
		// The documentation, public, on the base host only (docs-site design.md Decision 7).
		docs.Mount(mux, site)
		if h.adminURL == "" {
			h.mountAdminAPI(mux)
			h.mountAdminEntry(mux)
			h.mountAdminApp(mux, admin, h.adminGate)
		} else {
			// The admin app lives on the admin host (design.md Decision 18).
			mux.HandleFunc("GET /admin", h.toAdminHost)
			mux.HandleFunc("GET /admin/{path...}", h.toAdminHost)
		}
		h.mountShared(mux, false)
	}}
	if h.adminURL != "" {
		m.Admin = func(mux *http.ServeMux) {
			h.mountAdminHost(mux)
			h.mountAdminEntry(mux)
			h.mountAdminApp(mux, admin, h.adminGate)
			h.mountShared(mux, true)
		}
	}
	return m
}

// mountAdminApp serves the admin app at /admin/ behind gate.
func (h *handler) mountAdminApp(mux *http.ServeMux, app fs.FS, gate func(http.ResponseWriter, *http.Request) (string, string, bool)) {
	mux.Handle("GET /admin/{path...}", spa.Handler("admin", app, gate))
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, _ *http.Request) { redirect(w, "/admin/") })
}

// mountShared adds what both hosts serve: avatars, client logos, the theme files, the pages'
// static files and the attributions page, which links the package lists of the apps this host
// serves (adminHost: the separate admin host).
func (h *handler) mountShared(mux *http.ServeMux, adminHost bool) {
	var apps []appList
	if !adminHost && h.profileBuilt {
		apps = append(apps, appList{"profile", "/profile/3rdpartylicenses.txt"})
	}
	if (adminHost || h.adminURL == "") && h.adminBuilt {
		apps = append(apps, appList{"admin", "/admin/3rdpartylicenses.txt"})
	}
	h.mountAttributions(mux, apps)
	mux.HandleFunc("GET /avatars/{id}", h.avatar)
	mux.HandleFunc("GET /client-logos/{id}", h.clientLogo)
	mux.HandleFunc("GET /static/app-logos/{file}", h.appLogo)
	// A wildcard fills a whole segment: /theme/{key}.css is no pattern, {name} is taken apart.
	mux.HandleFunc("GET /theme/{name}", h.themeStylesheet)
	mux.HandleFunc("GET /theme/{key}/logo", h.themeImage("logo"))
	mux.HandleFunc("GET /theme/{key}/background", h.themeImage("background"))
	// The embedded static files: the stylesheet and scripts revalidated and compressed, the icon
	// cached; the fonts (fonts.go) under /static/fonts/.
	for name, serve := range staticFiles {
		mux.HandleFunc("GET /static/"+name, serve)
	}
	icon := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=604800")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(favicon)
	}
	mux.HandleFunc("GET /static/favicon.svg", icon)
	mux.HandleFunc("GET /favicon.ico", icon)
	mux.HandleFunc("GET /static/fonts/{file}", fontFile)
}

// page sets the page headers and looks the session up before calling fn.
func (h *handler) page(fn func(http.ResponseWriter, *http.Request, *state)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Cache-Control", "no-store")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", csp)
		readForm(w, r)
		app, ret, err := h.pageApp(r)
		if err != nil {
			// The page is served as for a browser without a session for it: it opens and ends
			// nothing. Only the error is logged, never the return target (it carries state).
			h.log.WarnContext(r.Context(), "page application not read", "error", err)
			app, ret = "", ""
		}
		h.setPick(w, r, ret)
		st, err := h.lookup(r, app)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if app != auth.AppProfile {
			st.ret = ret
		}
		// Carried for render: every page drawn for a signed-in user shows the account menu.
		fn(w, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)), st)
	})
}

// maxFormBody caps the body of every form post to the pages (request-limits design Decision 1:
// the largest legitimate form, the second-factor passkey answer, is about 42 KiB at worst).
const maxFormBody = 64 << 10

// readForm parses the request's form through the body cap before anything else reads it. A
// body over the cap, or one that is not form-encoded (multipart included), leaves an empty
// form, which every page answers as missing input; because r.PostForm is then set, no later
// FormValue or PostFormValue falls back to parsing multipart.
func readForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBody)
	_ = r.ParseForm()
}

// stateKey carries a page request's state in its context (page), for render.
type stateKey struct{}

// pageApp is the application a page acts for, and the return target that names it (per-app-sign-ins
// design.md Decision 5): My profile for /; for the sign-in pages their return target, read from
// where the handler reads it (the posted form on a POST, the query otherwise), or else the open
// sign-in flow's, whose session the top bar shows; for /logout the return target only, My
// profile's without one: an open flow of another application never decides what a sign-out ends.
// "" for the authorization endpoint, the consent form, RP-initiated logout and the device pages,
// which look up the session of the client they name themselves.
func (h *handler) pageApp(r *http.Request) (app, ret string, err error) {
	switch r.URL.Path {
	case "/":
		return auth.AppProfile, "", nil
	case "/oauth2/authorize", "/oauth2/logout", "/oauth2/consent", "/device", "/device/confirm":
		return "", "", nil
	}
	if r.Method == http.MethodPost {
		ret = r.PostForm.Get("return")
	} else {
		ret = r.URL.Query().Get("return")
	}
	if ret == "" && r.URL.Path != "/logout" {
		ret = h.auth.FlowReturn(flowOf(r))
	}
	ret = safeReturn(ret)
	app, err = h.appOf(r.Context(), ret)
	return app, ret, err
}

// lookup finds the browser's session for app ("": none looked up). A cookie that names no valid
// session is ignored, never cleared: it opens nothing, and the next sign-in replaces it.
func (h *handler) lookup(r *http.Request, app string) (*state, error) {
	st := &state{app: app}
	if c, err := r.Cookie(rememberCookieName); err == nil && c.Value != "" {
		st.rememberRaw, st.remembered = c.Value, h.auth.OpenRemembered(c.Value)
	}
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		st.cookie = c.Value
		if app != "" {
			cur, err := h.auth.Session(r.Context(), c.Value, app)
			if err != nil {
				return nil, err
			}
			st.cur = cur
		}
	}
	return st, nil
}

// signOut is every explicit end of one of the user's sessions: the session and every grant made
// in it (per-app-sign-ins design.md Decision 9). It reports whether the browser of cookie still
// holds a valid session, so that the caller clears the cookie only when it holds none.
func (h *handler) signOut(r *http.Request, userID, sessionID uuid.UUID, cookie string) (bool, error) {
	var err error
	if h.oidc != nil {
		err = h.oidc.EndSession(r.Context(), userID, sessionID)
	} else {
		err = h.auth.EndSession(r.Context(), userID, sessionID)
	}
	if err != nil {
		return false, err
	}
	return h.auth.BrowserHasSession(r.Context(), cookie)
}

// gate lets a request of a browser holding a session for My profile through to the profile app's
// entry page and sends any other to the sign-in page, returning to the requested path. Every
// session has a first factor (one-sign-in-setting design.md Decision 7); a session for another
// application counts for nothing here.
func (h *handler) gate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	st, err := h.lookup(r, auth.AppProfile)
	if err != nil {
		h.fail(w, r, err)
		return "", "", false
	}
	if st.cur == nil {
		redirect(w, "/login?return="+strings.ReplaceAll(url.QueryEscape(r.URL.Path), "%2F", "/"))
		return "", "", false
	}
	h.setPick(w, r, "")
	lang := h.appLang(r)
	return lang, i18n.Dir(lang), true
}

// cookie sets a cookie the way the idp sets every one: host-wide, Secure, HttpOnly; maxAge as
// http.Cookie's (0 for the browser session, -1 deletes it).
func cookie(w http.ResponseWriter, name, value string, maxAge int, same http.SameSite) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: same})
}

func setCookie(w http.ResponseWriter, value string) {
	cookie(w, cookieName, value, 0, http.SameSiteLaxMode)
}

// The remembered cookie names the browser's remembered sign-in, sealed; on its own it signs in
// nobody (remember-me design.md Decision 2). Persistent, 30 days, renewed with the same value.
const rememberCookieName = "__Host-idp_remember"

// setRemember sets or renews the remembered cookie with value.
func setRemember(w http.ResponseWriter, value string) {
	cookie(w, rememberCookieName, value, int(auth.RememberTTL.Seconds()), http.SameSiteLaxMode)
}

func clearRemember(w http.ResponseWriter) {
	cookie(w, rememberCookieName, "", -1, http.SameSiteLaxMode)
}

// The pending sign-in flow, from the first page's name to the session (sign-in-by-code design.md
// Decision 1).
const signInCookie = "__Host-idp_signin"

func setSignIn(w http.ResponseWriter, value string) {
	cookie(w, signInCookie, value, int(auth.FlowTTL.Seconds()), http.SameSiteLaxMode)
}

// flowOf is the request's sign-in flow cookie, "" for none.
func flowOf(r *http.Request) string {
	if c, err := r.Cookie(signInCookie); err == nil {
		return c.Value
	}
	return ""
}

func clearSignIn(w http.ResponseWriter) { cookie(w, signInCookie, "", -1, http.SameSiteLaxMode) }

func clearCookie(w http.ResponseWriter) { cookie(w, cookieName, "", -1, http.SameSiteLaxMode) }

// view is the data of every template.
type view struct {
	st           *state
	Passkey      *auth.PasskeyOptions // the passkey form's request options and state, nil for none
	PasskeyHint  i18n.Key             // sign-in page: why the passkey sign-in requires user verification
	MFA          *auth.Pending        // the second-factor page's factors
	Leaving      i18n.Text            // sign-out confirmation: the application signed out of, by name
	Cancel       string               // sign-out confirmation of /logout: where "Cancel" leads; "" for RP-initiated logout's submit
	UseRecovery  bool                 // the second-factor page shows the recovery-code form instead of the others
	Flow         *auth.FlowPage       // the code, new-password and enrolment pages: the flow's return target
	Enrol        *enrolView           // the enrolment pages
	EnrolWish    string               // sign-in page of an enrolment link: what it adds (auth.Enrol*)
	Locked       bool                 // sign-in pages of an enrolment link with a session: the name is the session's
	Error        i18n.Message
	Field        string // the input the Error is about, marked invalid; "" for none
	Notice       i18n.Message
	Return       string
	Login        string
	Token        string
	Link         string // notice page: a follow-up link
	LinkText     i18n.Key
	Refresh      string             // notice page: a same-origin address the page loads at once
	Denied       bool               // notice page: a refusal, with a no-entry sign and the signed-in account
	Action       string             // sign-out form: the action, "" for /logout
	Hidden       map[string]string  // sign-out form: hidden fields (RP-initiated logout)
	Requires     i18n.Text          // second-factor page: who requires the passkey ("This application"), or the factor of a step-up; the "can't sign in" page: the application
	StepUp       bool               // second-factor page: the step-up of a session, for Return
	Signup       *signupView        // sign-in page: the link to sign up; sign-up pages: the form
	Card         *cardView          // sign-in page: the remembered account; resume page: the same, without forms
	Resume       *resumeView        // the resume page's form
	Box          bool               // the page offers "Remember me" (remember-me design.md Decision 4)
	Remember     bool               // "Remember me" is ticked: the flow holds the choice, or the post had it
	Forced       bool               // the sign-in is forced (prompt=login): no card, and the flow's links back keep it
	Another      bool               // ... from the account choice's "Another account" (another=1): the chip "Back" to it, kept by the flow's links back
	Other        bool               // "Use a different account" (other=1), or a failed attempt on the name page: the name page without the card
	Choice       bool               // sign-in page: the account choice, the cards in place of the name form (account-choice design.md Decision 3)
	Session      *cardView          // the account choice: the user of the browser's session for the application, when not the remembered one
	Attributions *attributionsView  // the attributions page
	Consent      *consentView       // the consent page
	Device       *deviceConfirmView // the device confirmation page
	DeviceCode   [2]string          // the device code page: the boxes' prefill
	Theme        pageTheme          // filled by render
	Client       *clientBand        // the band naming the client at the top of the card, nil for none (filled by render)
	Avatar       string             // the signed-in user's avatar URL, "" for the initials (filled by render)
	Lang, Dir    string             // the page's language and writing direction (filled by render)
	Languages    []langLink         // the language picker, nil for none (filled by render)

	client  *string // when not nil, the client_id whose theme the page shows ("": the default)
	builtin bool    // the error page: the built-in look, no lookup
	picker  string  // the device pages: the address the language picker leads to when not the page's own
}

// clientBand is what the page shows of the client a sign-in is for (signin-client-chip design.md
// Decision 4).
type clientBand struct {
	Lead i18n.Key // the sentence assistive technology reads, with the name: "Signing in to {app}", "Creating an account for {app}"
	Name string   // the client's display name
	Logo string   // host-relative logo URL, "" for the generic icon
}

// SignedIn is the user shown in the top bar's account menu, nil when signed out.
func (v *view) SignedIn() *auth.Current {
	if v.st == nil {
		return nil
	}
	return v.st.cur
}

// Initials are what the account menu shows without an avatar, as the apps' <idp-avatar>: the
// first letters of the display name's first and last word ("Frank R. Weiss": FW).
func (v *view) Initials() string {
	cur := v.SignedIn()
	if cur == nil {
		return ""
	}
	w := strings.Fields(cur.User.DisplayName)
	if len(w) > 1 {
		w = []string{w[0], w[len(w)-1]}
	}
	var b strings.Builder
	for _, x := range w {
		r, _ := utf8.DecodeRuneInString(x)
		b.WriteString(strings.ToUpper(string(r)))
	}
	return b.String()
}

// SignOutURL is where the top bar's "Sign out" leads: /logout for the return target of the
// application whose session the menu shows (the page's, the flow's, or the one the page was
// looked up for); plain /logout (My profile) for any target but an authorization request or a
// device confirmation, which alone name another application.
func (v *view) SignOutURL() string {
	ret := v.Return
	if ret == "" && v.Flow != nil {
		ret = v.Flow.Return
	}
	if ret == "" && v.st != nil {
		ret = v.st.ret
	}
	_, isReq := authorizeQuery(ret)
	if _, isDevice := deviceTargetID(ret); !isReq && !isDevice {
		return "/logout"
	}
	return "/logout?return=" + url.QueryEscape(ret)
}

// AnotherLink is the account choice's "Another account": the name page for the same request,
// forced, with the way back (account-choice design.md Decision 6).
func (v *view) AnotherLink() string {
	return "/login?prompt=login&another=1&return=" + url.QueryEscape(v.Return)
}

// OtherLink is "Use a different account" beside the remembered card: the name page for the same
// request without the card.
func (v *view) OtherLink() string {
	l := "/login?noresume=1&other=1"
	if v.Return != "" {
		l += "&return=" + url.QueryEscape(v.Return)
	}
	return l
}

// ChoiceLink is the way back from "Another account" to the account choice.
func (v *view) ChoiceLink() string { return noResume(v.Return) }

// CSRF is the form token bound to the browser token, the same for every application's form.
func (v *view) CSRF() string {
	if v.st == nil || v.st.cookie == "" {
		return ""
	}
	return csrfToken(v.st.cookie)
}

func (h *handler) render(w http.ResponseWriter, r *http.Request, status int, name string, v *view) {
	if scripted[name] {
		w.Header().Set("Content-Security-Policy", cspScripts)
	}
	if v.st == nil {
		v.st, _ = r.Context().Value(stateKey{}).(*state)
	}
	switch name {
	case "login-password", "code", "password-new", "mfa":
		// The flow's links back keep a forced sign-in forced (remember-me design.md Decision 12).
		if f := h.auth.Flags(flowOf(r)); f.Forced {
			v.Forced, v.Another = true, f.Another
			if v.Flow != nil {
				v.Flow.Forced, v.Flow.Another = true, f.Another
			}
		}
	}
	lang := h.pageLang(r, v.st, pageRequest(r, v))
	if name == "attributions" {
		lang = "en" // a legal page, exact in one language (i18n-sign-in design.md Decision 12)
	} else {
		v.Languages = languageLinks(r, v, status, lang)
	}
	v.Lang, v.Dir = lang, i18n.Dir(lang)
	v.Theme = h.pageTheme(r, v)
	v.Client = h.clientBand(r, v)
	if cur := v.SignedIn(); cur != nil && !v.builtin {
		// The picture is decoration: without it (and on the error page, which looks nothing up) the
		// menu shows the initials, and the page still renders.
		u, err := h.avatarURL(r.Context(), cur.User.ID)
		if err != nil {
			h.log.WarnContext(r.Context(), "avatar not looked up", "error", err)
		}
		v.Avatar = u
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pages[lang][name].ExecuteTemplate(w, "layout", v); err != nil {
		h.log.ErrorContext(r.Context(), "page not rendered", "page", name, "error", err)
	}
}

func (h *handler) notice(w http.ResponseWriter, r *http.Request, st *state, status int, msg i18n.Message) {
	h.render(w, r, status, "notice", &view{st: st, Notice: msg})
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil && errors.Is(err, context.Canceled) {
		return // the client is gone
	}
	if errors.Is(err, auth.ErrReturnTooLong) {
		// A crafted link, never one the idp makes: refused, not an error of ours.
		h.render(w, r, http.StatusBadRequest, "notice", &view{Notice: i18n.MsgReturnTooLong, Link: "/login", LinkText: i18n.LinkSignIn})
		return
	}
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "method", r.Method, "error", err)
	// The request id, set by the server's middleware; no full stop after it, so a copied id is exact.
	var msg i18n.Message = i18n.MsgError
	if id := w.Header().Get("X-Request-Id"); id != "" {
		msg = i18n.M(i18n.MsgErrorRef, "id", id)
	}
	h.render(w, r, http.StatusInternalServerError, "notice", &view{builtin: true, Notice: msg})
}

func (h *handler) throttled(w http.ResponseWriter, r *http.Request, st *state, wait time.Duration) {
	h.throttledView(w, r, &view{st: st}, wait)
}

// throttledView is throttled's notice drawn with v.
func (h *handler) throttledView(w http.ResponseWriter, r *http.Request, v *view, wait time.Duration) {
	secs := int(math.Ceil(wait.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	v.Notice = i18n.MN(i18n.MsgThrottled, secs)
	h.render(w, r, http.StatusTooManyRequests, "notice", v)
}

// requester is what the request tells about the browser: its address and user agent, the
// remembered sign-in its remembered cookie names, and on a post the "Remember me" choice of a
// first-factor page (remember-me design.md Decision 4) and the device value (known-browser
// design.md; never logged).
func (h *handler) requester(r *http.Request) auth.Requester {
	req := auth.Requester{Addr: h.ip.of(r), UserAgent: r.UserAgent(), Picked: picked(r)}
	st, _ := r.Context().Value(stateKey{}).(*state)
	if st != nil {
		req.Remembered = st.remembered
	}
	// The page's language, for the mails this request causes (i18n-sign-in design.md Decision 7).
	req.Lang = h.pageLang(r, st, "")
	if r.Method == http.MethodPost {
		req.Choice = auth.Choice{Remember: r.PostForm.Get("remember") != "", Key: r.PostForm.Get("remember_key"),
			Forced: r.PostForm.Get("prompt") == "login", Another: r.PostForm.Get("another") == "1"}
		req.Device = r.PostForm.Get("device")
	}
	return req
}
