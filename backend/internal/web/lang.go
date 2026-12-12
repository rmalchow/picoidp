package web

import (
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// langCookie keeps the language picked in this browser (i18n-sign-in design.md Decision 5,
// language-pick design.md): the tag, a year, host-bound; no script reads it. It is held only while the
// pick differs from the browser's default (browserLang).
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

// browserLang is the language the server gives a browser that picked none: Accept-Language matched
// against the offered languages, else the default.
func (h *handler) browserLang(r *http.Request) string {
	if l, ok := i18n.MatchAcceptLanguage(r.Header.Get("Accept-Language")); ok {
		return l
	}
	if h.defaultLang == "" {
		return "en"
	}
	return h.defaultLang
}

// keepPick keeps the offered language l chosen in this browser (language-pick design.md Decision 1):
// in the cookie when it differs from browserLang, or from page, the language the page it is chosen on
// would have without a pick (Decision 3: a pick over an application's ui_locales must outlast the
// page); otherwise a cookie the browser holds is deleted.
func (h *handler) keepPick(w http.ResponseWriter, r *http.Request, l, page string) {
	if def := h.browserLang(r); l != def || l != page {
		cookie(w, langCookie, l, langCookieAge, http.SameSiteLaxMode)
	} else if _, err := r.Cookie(langCookie); err == nil {
		cookie(w, langCookie, "", -1, http.SameSiteLaxMode)
	}
}

// setPick keeps a lang parameter naming an offered language as the browser's pick, on a page
// continuing the return target ret ("" for none).
func (h *handler) setPick(w http.ResponseWriter, r *http.Request, ret string) {
	if l := r.URL.Query().Get("lang"); i18n.IsOffered(l) {
		page := h.browserLang(r)
		if hint, ok := hintLang(r, ret); ok {
			page = hint
		}
		h.keepPick(w, r, l, page)
	}
}

// hintLang is the first offered language, tag by tag, of the ui_locales of the authorization request
// a page continues: on /oauth2/authorize and /oauth2/logout the request itself, elsewhere the return
// target ret.
func hintLang(r *http.Request, ret string) (string, bool) {
	var hint string
	switch r.URL.Path {
	case "/oauth2/authorize", "/oauth2/logout":
		hint = r.FormValue("ui_locales")
	default:
		if q, ok := authorizeQuery(ret); ok {
			hint = q.Get("ui_locales")
		}
	}
	return i18n.MatchEach(hint)
}

// pageLang decides the language of a page, or of the mails a request causes, from the state as
// it is when asked (i18n-sign-in design.md Decision 4, language-pick design.md Decision 2): the pick;
// the ui_locales of the authorization request the page continues (ret, else the state's return
// target), hintLang; browserLang. The user's language decides no page: it is the language of their
// mails. st may be nil.
func (h *handler) pageLang(r *http.Request, st *state, ret string) string {
	if l := picked(r); l != "" {
		return l
	}
	if ret == "" && st != nil {
		ret = st.ret
	}
	if l, ok := hintLang(r, ret); ok {
		return l
	}
	return h.browserLang(r)
}

// appLang is the language an app (My profile, the admin app) runs in for this browser (i18n-profile
// design.md Decision 2, language-pick design.md Decision 2): the pick, as on the pages; browserLang.
// The entry page carries it on its root element, GET /api/me and GET /api/session as language.
func (h *handler) appLang(r *http.Request) string {
	if l := picked(r); l != "" {
		return l
	}
	return h.browserLang(r)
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
