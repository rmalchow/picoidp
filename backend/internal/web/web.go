// Package web is the server-rendered pages: sign-in, sign-out, password reset and the account
// page. No JavaScript; html/template escapes every value.
package web

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

const cookieName = "__Host-idp_session"

const csp = "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'"

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/idp.css
var stylesheet []byte

// Roboto Condensed, variable weight, latin subset (@fontsource-variable/roboto-condensed 5.3.0,
// SIL OFL 1.1: static/roboto-condensed-OFL.txt). Self-hosted: the pages make no outside requests.
//
//go:embed static/roboto-condensed.woff2
var font []byte

// pages are parsed once, at start: a broken template stops the binary, not a request.
var pages = func() map[string]*template.Template {
	m := map[string]*template.Template{}
	for _, name := range []string{"login", "logout", "forgot", "reset", "account", "notice"} {
		m[name] = template.Must(template.ParseFS(templateFS, "templates/layout.html", "templates/"+name+".html"))
	}
	return m
}()

// Deps is what the pages need.
type Deps struct {
	Auth           *auth.Service
	TrustedProxies []netip.Prefix // IDP_TRUSTED_PROXIES
	Log            *slog.Logger
}

type handler struct {
	auth *auth.Service
	ip   *clientIP
	log  *slog.Logger
}

// state is what the middleware found out about a request.
type state struct {
	cookie string        // the raw session cookie, "" when none or no longer valid
	cur    *auth.Current // the valid session, nil when signed out
}

// Mount returns the function that adds the pages to the server's mux.
func Mount(d Deps) func(*http.ServeMux) {
	h := &handler{auth: d.Auth, ip: &clientIP{trusted: d.TrustedProxies, log: d.Log}, log: d.Log}
	return func(mux *http.ServeMux) {
		cop := http.NewCrossOriginProtection()
		for pattern, fn := range map[string]func(http.ResponseWriter, *http.Request, *state){
			"GET /{$}":                   h.root,
			"GET /login":                 h.loginForm,
			"POST /login":                h.login,
			"GET /logout":                h.logoutForm,
			"POST /logout":               h.logout,
			"GET /password/forgot":       h.forgotForm,
			"POST /password/forgot":      h.forgot,
			"GET /password/reset":        h.resetForm,
			"POST /password/reset":       h.reset,
			"GET /account":               h.account,
			"POST /account/password":     h.changePassword,
			"POST /account/sessions/end": h.endSession,
		} {
			mux.Handle(pattern, cop.Handler(h.page(fn)))
		}
		mux.HandleFunc("GET /static/idp.css", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(stylesheet)
		})
		mux.HandleFunc("GET /static/roboto-condensed.woff2", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "public, max-age=604800")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(font)
		})
	}
}

// page sets the page headers and looks the session up before calling fn.
func (h *handler) page(fn func(http.ResponseWriter, *http.Request, *state)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Cache-Control", "no-store")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", csp)
		st := &state{}
		if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
			cur, err := h.auth.Session(r.Context(), c.Value)
			if err != nil {
				h.fail(w, r, err)
				return
			}
			if cur == nil {
				clearCookie(w)
			} else {
				st.cookie, st.cur = c.Value, cur
			}
		}
		fn(w, r, st)
	})
}

func setCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// view is the data of every template.
type view struct {
	st       *state
	Error    string
	Notice   string
	Return   string
	Login    string
	Token    string
	Link     string // notice page: a follow-up link
	LinkText string
	Sessions []sessionRow
}

type sessionRow struct {
	ID, AuthTime, LastSeen, IP, UserAgent string
	Current                               bool
}

// SignedIn is the user shown in the header, nil when signed out.
func (v *view) SignedIn() *auth.Current {
	if v.st == nil {
		return nil
	}
	return v.st.cur
}

// CSRF is the form token of the request's session.
func (v *view) CSRF() string {
	if v.st == nil || v.st.cookie == "" {
		return ""
	}
	return csrfToken(v.st.cookie)
}

func (h *handler) render(w http.ResponseWriter, r *http.Request, status int, name string, v *view) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pages[name].ExecuteTemplate(w, "layout", v); err != nil {
		h.log.ErrorContext(r.Context(), "page not rendered", "page", name, "error", err)
	}
}

func (h *handler) notice(w http.ResponseWriter, r *http.Request, st *state, status int, msg string) {
	h.render(w, r, status, "notice", &view{st: st, Notice: msg})
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil && errors.Is(err, context.Canceled) {
		return // the client is gone
	}
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	h.notice(w, r, nil, http.StatusInternalServerError, "Something went wrong. Please try again later.")
}

func (h *handler) throttled(w http.ResponseWriter, r *http.Request, st *state, wait time.Duration) {
	secs := int(math.Ceil(wait.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	h.notice(w, r, st, http.StatusTooManyRequests, "Too many attempts. Try again in "+strconv.Itoa(secs)+" seconds.")
}

func (h *handler) client(r *http.Request) auth.Client {
	return auth.Client{Addr: h.ip.of(r), UserAgent: r.UserAgent()}
}
