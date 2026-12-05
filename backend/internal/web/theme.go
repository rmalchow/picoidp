package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The built-in look's texts, shown where no theme sets them.
const (
	builtinWordmark = "PicoIDP"
	builtinHeading  = "Sign in"
)

// pageTheme is what the templates show of the merged theme (login-theming design.md Decision 6).
type pageTheme struct {
	Wordmark string // never empty: the theme's, else "PicoIDP"
	Heading  string // never empty: the theme's, else "Sign in"
	Message  string // "" for none
	Logo     string // "/theme/{key}/logo?v=…", "" for none
	CSS      string // "/theme/{key}.css?v=…", "" when the merged theme has neither accent nor background
	Accent   bool   // body class "accent"
	Backdrop bool   // body class "backdrop"
}

func builtinTheme() pageTheme { return pageTheme{Wordmark: builtinWordmark, Heading: builtinHeading} }

// themeKey spells a settings id in a theme URL: "default" for the default's.
func themeKey(id uuid.UUID) string {
	if id == directory.DefaultSettingsID {
		return "default"
	}
	return id.String()
}

// parseThemeKey reads a theme URL's key: "default", or a client's id spelled exactly as themeKey
// spells it, so that each theme has one URL. The nil UUID spelled out is no key.
func parseThemeKey(s string) (uuid.UUID, bool) {
	if s == "default" {
		return directory.DefaultSettingsID, true
	}
	id, err := uuid.Parse(s)
	if err != nil || id == uuid.Nil || id.String() != s {
		return uuid.Nil, false
	}
	return id, true
}

// version is the ?v= of a URL: the first 16 hex digits of the content's digest.
func version(digest string) string { return digest[:min(16, len(digest))] }

// mergedTheme is a client's theme over the default's, field by field; the images keep the key of
// the row that holds them.
type mergedTheme struct {
	wordmark, heading, message, accent string
	logoKey, logoDigest                string
	backgroundKey, backgroundDigest    string
	cssKey                             string // the stylesheet's key: the client's when it has a theme, else default
}

var accentPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// merge lays own (a client's settings, or empty) over def. An accent that is not exactly
// #rrggbb (a hand-edited row) is left out and logged: this is where a stored string becomes CSS.
func (h *handler) merge(ctx context.Context, def, own directory.Settings) mergedTheme {
	pick := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	d, o := def.Theme, own.Theme
	m := mergedTheme{
		wordmark: pick(o.Wordmark, d.Wordmark), heading: pick(o.Heading, d.Heading),
		message: pick(o.Message, d.Message), accent: pick(o.Accent, d.Accent), cssKey: "default",
	}
	if !o.IsZero() {
		m.cssKey = themeKey(own.ID)
	}
	if !accentPattern.MatchString(m.accent) {
		if m.accent != "" {
			h.log.ErrorContext(ctx, "theme accent not used: not #rrggbb", "settings", m.cssKey)
		}
		m.accent = ""
	}
	switch {
	case o.LogoDigest != "":
		m.logoKey, m.logoDigest = themeKey(own.ID), o.LogoDigest
	case d.LogoDigest != "":
		m.logoKey, m.logoDigest = "default", d.LogoDigest
	}
	switch {
	case o.BackgroundDigest != "":
		m.backgroundKey, m.backgroundDigest = themeKey(own.ID), o.BackgroundDigest
	case d.BackgroundDigest != "":
		m.backgroundKey, m.backgroundDigest = "default", d.BackgroundDigest
	}
	return m
}

func (m mergedTheme) logoURL() string {
	if m.logoDigest == "" {
		return ""
	}
	return "/theme/" + m.logoKey + "/logo?v=" + version(m.logoDigest)
}

func (m mergedTheme) backgroundURL() string {
	if m.backgroundDigest == "" {
		return ""
	}
	return "/theme/" + m.backgroundKey + "/background?v=" + version(m.backgroundDigest)
}

// css is the generated stylesheet: data only, every rule using it is in idp.css (Decision 7).
// Its values need no escaping: the accent is #rrggbb (merge checked it), the URL a key and a hex
// digest.
func (m mergedTheme) css() string {
	var b strings.Builder
	b.WriteString(":root {\n")
	if m.accent != "" {
		b.WriteString("  --accent: " + m.accent + ";\n")
	}
	if u := m.backgroundURL(); u != "" {
		b.WriteString(`  --backdrop: url("` + u + "\");\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// page is what the templates show of m.
func (m mergedTheme) page() pageTheme {
	p := builtinTheme()
	if m.wordmark != "" {
		p.Wordmark = m.wordmark
	}
	if m.heading != "" {
		p.Heading = m.heading
	}
	p.Message, p.Logo = m.message, m.logoURL()
	p.Accent, p.Backdrop = m.accent != "", m.backgroundDigest != ""
	if p.Accent || p.Backdrop {
		p.CSS = "/theme/" + m.cssKey + ".css?v=" + version(digestOf(m.css()))
	}
	return p
}

// pageClient is the client_id of the client a page belongs to, "" for the default
// (Decision 4). It picks a look and nothing else.
func pageClient(r *http.Request, v *view) string {
	switch {
	case v.builtin:
		return ""
	case v.client != nil: // rpLogout's own pages
		return *v.client
	case v.MFA != nil: // /login/mfa: the opened pending sign-in
		return authorizeClient(v.MFA.Return)
	case v.Verify != nil: // /login/email: the opened pending verification
		return authorizeClient(v.Verify.Return)
	case r.URL.Path == "/oauth2/authorize":
		return r.URL.Query().Get("client_id")
	case r.URL.Path == "/oauth2/logout": // the confirmation form's hidden client_id
		return r.FormValue("client_id")
	case r.URL.Path == "/login", r.URL.Path == "/login/passkey", r.URL.Path == "/signup":
		return authorizeClient(safeReturn(r.FormValue("return")))
	}
	return ""
}

// authorizeClient is the client_id of a return target that is an authorization request, "" for
// any other.
func authorizeClient(ret string) string {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return ""
	}
	return u.Query().Get("client_id")
}

// pageTheme looks up the theme of the page r renders with v: the built-in look for the error
// page, and when the themes cannot be read.
func (h *handler) pageTheme(r *http.Request, v *view) pageTheme {
	if v.builtin {
		return builtinTheme()
	}
	def, own, err := h.dir.PageSettings(r.Context(), pageClient(r, v))
	if err != nil {
		h.log.ErrorContext(r.Context(), "theme not read", "error", err)
		return builtinTheme()
	}
	return h.merge(r.Context(), def, own).page()
}

// cacheFor sets the caching headers of a theme file whose content has digest: a year when the
// request's v is the current version exactly, else revalidation (Decision 8).
func cacheFor(w http.ResponseWriter, r *http.Request, digest string) {
	w.Header().Set("ETag", `"`+digest+`"`)
	if r.URL.Query().Get("v") == version(digest) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
}

// themeStylesheet serves GET /theme/{name}: name is "default.css" or "<client id>.css". A
// client without a theme of its own is 404; the default always answers.
func (h *handler) themeStylesheet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	name, ok := strings.CutSuffix(r.PathValue("name"), ".css")
	id, valid := parseThemeKey(name)
	if !ok || !valid {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	def, own, found, err := h.dir.SettingsPair(r.Context(), id)
	if err != nil {
		h.log.ErrorContext(r.Context(), "theme not read", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if id != directory.DefaultSettingsID && (!found || own.Theme.IsZero()) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if id == directory.DefaultSettingsID {
		own = directory.Settings{}
	}
	css := h.merge(r.Context(), def, own).css()
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	cacheFor(w, r, digestOf(css))
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(css))
}

// themeImage serves GET /theme/{key}/logo and …/background. The 404, the caching headers and a
// 304 are decided on the digest alone; only a 200 reads the image.
func (h *handler) themeImage(which string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		id, ok := parseThemeKey(r.PathValue("key"))
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		ct, digest, err := h.dir.ThemeImageDigest(r.Context(), id, which)
		if errors.Is(err, directory.ErrNotFound) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		} else if err != nil {
			h.log.ErrorContext(r.Context(), "theme image not read", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		cacheFor(w, r, digest)
		if etagMatches(r.Header.Get("If-None-Match"), digest) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		img, err := h.dir.ThemeImage(r.Context(), id, which)
		if errors.Is(err, directory.ErrNotFound) { // removed in between
			http.Error(w, "not found", http.StatusNotFound)
			return
		} else if err != nil {
			h.log.ErrorContext(r.Context(), "theme image not read", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		hd.Set("Content-Type", ct)
		hd.Set("ETag", `"`+img.Digest+`"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.Data))
	}
}

// etagMatches reports whether an If-None-Match header names the entity tag "digest" (weak
// comparison, as for GET).
func etagMatches(header, digest string) bool {
	for t := range strings.SplitSeq(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == "*" || t == `"`+digest+`"` {
			return true
		}
	}
	return false
}
