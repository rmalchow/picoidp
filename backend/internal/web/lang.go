package web

import (
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// langCookie keeps the language picked on a page (i18n-sign-in design.md Decision 5): the tag, a
// year, host-bound; no script reads it.
const langCookie = "__Host-idp_lang"

// langCookieAge is the picked language's lifetime, one year.
const langCookieAge = 365 * 24 * 60 * 60

// picked is the language the browser picked: the request's lang parameter, else the cookie; ""
// when neither names an offered language.
func picked(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); i18n.IsOffered(l) {
		return l
	}
	if c, err := r.Cookie(langCookie); err == nil && i18n.IsOffered(c.Value) {
		return c.Value
	}
	return ""
}

// setPick keeps a lang parameter naming an offered language in the cookie.
func setPick(w http.ResponseWriter, r *http.Request) {
	if l := r.URL.Query().Get("lang"); i18n.IsOffered(l) {
		cookie(w, langCookie, l, langCookieAge, http.SameSiteLaxMode)
	}
}

// pageLang decides the language of a page, or of the mails a request causes, from the state as
// it is when asked (i18n-sign-in design.md Decision 4): the pick; the ui_locales of the
// authorization request the page continues (ret, else the state's return target; the request
// itself on /oauth2/authorize and /oauth2/logout), tag by tag; the language of the user signed in
// for the page's application, never of a user only named in a flow; Accept-Language; the default.
// st may be nil.
func (h *handler) pageLang(r *http.Request, st *state, ret string) string {
	if l := picked(r); l != "" {
		return l
	}
	var hint string
	switch r.URL.Path {
	case "/oauth2/authorize", "/oauth2/logout":
		hint = r.FormValue("ui_locales")
	default:
		if ret == "" && st != nil {
			ret = st.ret
		}
		if q, ok := authorizeQuery(ret); ok {
			hint = q.Get("ui_locales")
		}
	}
	if l, ok := i18n.MatchEach(hint); ok {
		return l
	}
	if st != nil && st.cur != nil && i18n.IsOffered(st.cur.User.Locale) {
		return st.cur.User.Locale
	}
	if l, ok := i18n.MatchAcceptLanguage(r.Header.Get("Accept-Language")); ok {
		return l
	}
	if h.defaultLang == "" {
		return "en"
	}
	return h.defaultLang
}

// appLang is the language an app (My profile, the admin app) starts in, for the user signed in to it
// with the stored language locale (i18n-profile design.md Decision 2): the pick, as on the pages,
// a lang parameter keeping it in the cookie; the user's language; Accept-Language; the default.
func (h *handler) appLang(w http.ResponseWriter, r *http.Request, locale string) string {
	setPick(w, r)
	if l := picked(r); l != "" {
		return l
	}
	if i18n.IsOffered(locale) {
		return locale
	}
	if l, ok := i18n.MatchAcceptLanguage(r.Header.Get("Accept-Language")); ok {
		return l
	}
	if h.defaultLang == "" {
		return "en"
	}
	return h.defaultLang
}

// langLink is one language of the picker: its tag, its name in itself, and the page's address in
// it; the page's own language is Current and no link.
type langLink struct {
	Tag, Name, Href string
	Current         bool
}

// rebuilt are the paths whose page a GET rebuilds from the return target and the sign-in flow
// alone, so that the picker of the page answering their POST leads there (i18n-sign-in design.md
// Decision 5). Any other POST's picker leads to the sign-in page with the return target.
var rebuilt = map[string]bool{"/login": true, "/login/password": true, "/login/code": true, "/login/password-new": true,
	"/login/mfa": true, "/login/enrol": true, "/login/enrol/totp": true, "/login/enrol/passkey": true,
	"/login/resume": true, "/signup": true}

// languageLinks is the picker of the page r renders with v and status in lang: every offered
// language, the others leading to the page's own address with lang set. For a page answering a
// POST, or a GET that was refused (status 400 and up: its values are not echoed, request-limits
// Decision 7) or carries a token, the address for GET with the page's return target instead; for a
// device page the address its handler set (device-code design.md Decision 13).
func languageLinks(r *http.Request, v *view, status int, lang string) []langLink {
	if len(i18n.Offered) < 2 {
		return nil
	}
	path, q := r.URL.Path, url.Values{}
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && status < 400 && !r.URL.Query().Has("token") {
		q = r.URL.Query()
	} else if v.picker != "" {
		u, _ := url.Parse(v.picker)
		path, q = u.Path, u.Query()
	} else {
		if !rebuilt[path] {
			path = "/login"
		}
		if ret := viewReturn(v); ret != "" {
			q.Set("return", ret)
		}
	}
	out := make([]langLink, 0, len(i18n.Offered))
	for _, l := range i18n.Offered {
		q.Set("lang", l)
		out = append(out, langLink{Tag: l, Name: i18n.Endonyms[l], Href: path + "?" + q.Encode(), Current: l == lang})
	}
	return out
}

// viewReturn is the return target a page carries: its own, its flow's or its second-factor
// page's, else the one its state was looked up for.
func viewReturn(v *view) string {
	switch {
	case v.Return != "":
		return v.Return
	case v.Flow != nil && v.Flow.Return != "":
		return v.Flow.Return
	case v.MFA != nil && v.MFA.Return != "":
		return v.MFA.Return
	case v.st != nil:
		return v.st.ret
	}
	return ""
}
