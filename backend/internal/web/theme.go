package web

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The built-in look's wordmark, shown where no theme sets one, in every language; the built-in
// heading is the catalog's (i18n-sign-in design.md Decision 9).
const builtinWordmark = "PicoIDP"

// pageTheme is what the templates show of the merged theme (login-theming design.md Decision 6).
type pageTheme struct {
	Wordmark     string    // never empty: the theme's, else "PicoIDP"; the title and the logo's text alternative
	WordmarkText string    // the theme's own wordmark, shown as text beside the logo; "" when the theme sets none
	Heading      i18n.Text // never empty: the theme's as written, else the catalog's "Sign in"
	Message      string    // "" for none
	Logo         string    // "/theme/{key}/logo?v=…", "" for none
	CSS          string    // "/theme/{key}.css?v=…", "" when the merged theme has no accent, background or font of its own
	FontPreload  string    // the head font's latin slice under /static/fonts/, preloaded (theme-fonts)
	Accent       bool      // body class "accent"
	Backdrop     bool      // body class "backdrop"
	Look         string    // body classes of the preset, corners and shadow: "bg-aurora corners-medium shadow-soft"
	Bar          string    // the top bar's class: "bar-follow", "bar-dark" or "bar-accent" (topbar-style design.md Decision 2)
	Plate        string    // the logo plate: "none" or "light" (Decision 3)
}

func builtinTheme() pageTheme {
	return pageTheme{Wordmark: builtinWordmark, Heading: i18n.Of(i18n.LoginHeading), FontPreload: fontPreload[""], Look: lookClasses("", "", "", false),
		Bar: barClass(""), Plate: plateValue("")}
}

// barClass is the top bar's class for a style, "" for the built-in one (follow).
func barClass(topbar string) string {
	return "bar-" + lookOr(topbar, "topbar")
}

// plateValue is the logo plate for a stored value, "" for the built-in one (none).
func plateValue(plate string) string {
	return lookOr(plate, "logo_plate")
}

// lookOr is v, or the built-in value of field when v is "".
func lookOr(v, field string) string {
	if v == "" {
		return directory.BuiltinLooks[field]
	}
	return v
}

// lookClasses are the body classes of the preset, corners and shadow (theme-looks design.md Decision
// 1), the built-in value for "": no preset class where a background image is shown. Dots and Grid
// also get one of turn-0 … turn-23, drawn at random for every page, which turns their patches
// (Decision 3): each load shows another arrangement.
func lookClasses(preset, corners, shadow string, image bool) string {
	or := func(v, field string) string {
		if v == "" {
			return directory.BuiltinLooks[field]
		}
		return v
	}
	c := "corners-" + or(corners, "corners") + " shadow-" + or(shadow, "shadow")
	if image {
		return c
	}
	bg := "bg-" + or(preset, "background_preset")
	if bg == "bg-dots" || bg == "bg-grid" {
		bg += fmt.Sprintf(" turn-%d", patchTurn())
	}
	return bg + " " + c
}

// patchTurn picks the patches' arrangement, one of 24; tests replace it. Not security-relevant.
var patchTurn = func() int { return rand.IntN(24) }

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
	font                               string // "noto-sans", else "" (Roboto Condensed, the built-in head)
	corners, shadow, preset            string // a value of the choice's list, "" for the built-in one
	topbar, logoPlate                  string // a value of the choice's list, "" for the built-in one
	logoKey, logoDigest                string
	backgroundKey, backgroundDigest    string
	cssKey                             string // the stylesheet's key: the client's when it has a theme, else default
}

var accentPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// merge lays own (a client's settings, or empty) over def, a field the default locks taken from
// def. An accent that is not exactly
// #rrggbb (a hand-edited row) is left out and logged: this is where a stored string becomes CSS.
func (h *handler) merge(ctx context.Context, def, own directory.Settings) mergedTheme {
	pick := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	d, o := def.Theme, own.Theme
	// A client's value of a field the default does not let clients override is kept but not
	// applied (theming-follow-default design.md Decision 3). The stylesheet's key below still
	// follows the stored row.
	stored := !o.IsZero()
	for _, f := range []struct {
		name string
		v    *string
	}{
		{"wordmark", &o.Wordmark}, {"heading", &o.Heading}, {"message", &o.Message}, {"accent", &o.Accent}, {"font", &o.Font},
		{"corners", &o.Corners}, {"shadow", &o.Shadow}, {"topbar", &o.Topbar}, {"logo_plate", &o.LogoPlate},
		{"logo", &o.LogoDigest}, {"background", &o.BackgroundDigest}, {"background", &o.BackgroundPreset},
	} {
		if d.IsLocked(f.name) {
			*f.v = ""
		}
	}
	m := mergedTheme{
		wordmark: pick(o.Wordmark, d.Wordmark), heading: pick(o.Heading, d.Heading),
		message: pick(o.Message, d.Message), accent: pick(o.Accent, d.Accent), cssKey: "default",
	}
	// Only Noto Sans changes the stylesheet; roboto-condensed, the built-in head, and a value that is no
	// font (a hand-edited row) write nothing.
	if pick(o.Font, d.Font) == "noto-sans" {
		m.font = "noto-sans"
	}
	if stored {
		m.cssKey = themeKey(own.ID)
	}
	// A value outside its list (a hand-edited row) is left out and logged, as an accent is: class
	// names are made from these.
	for _, f := range []struct {
		field string
		dst   *string
		v     string
	}{
		{"corners", &m.corners, pick(o.Corners, d.Corners)}, {"shadow", &m.shadow, pick(o.Shadow, d.Shadow)},
		{"topbar", &m.topbar, pick(o.Topbar, d.Topbar)}, {"logo_plate", &m.logoPlate, pick(o.LogoPlate, d.LogoPlate)},
	} {
		if v, err := directory.NormalizeLook(f.field, f.v); err == nil {
			*f.dst = v
		} else {
			h.log.ErrorContext(ctx, "theme value not used", "field", f.field, "settings", m.cssKey)
		}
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
	// The background is one unit, image or preset (theme-looks design.md Decision 2): the client's,
	// else the default's, else the built-in preset.
	switch {
	case o.BackgroundDigest != "":
		m.backgroundKey, m.backgroundDigest = themeKey(own.ID), o.BackgroundDigest
	case o.BackgroundPreset != "":
		m.preset = o.BackgroundPreset
	case d.BackgroundDigest != "":
		m.backgroundKey, m.backgroundDigest = "default", d.BackgroundDigest
	default:
		m.preset = d.BackgroundPreset
	}
	if v, err := directory.NormalizeLook("background_preset", m.preset); err == nil {
		m.preset = v
	} else {
		h.log.ErrorContext(ctx, "theme value not used", "field", "background_preset", "settings", m.cssKey)
		m.preset = ""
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

// css is the generated stylesheet: data only, every rule using it is in idp.css (Decision 7)
// and the kit's _tokens.scss. Its values need no escaping: the accent is #rrggbb (merge checked
// it), the derived shades are formatted here, the URL a key and a hex digest.
func (m mergedTheme) css() string {
	var b strings.Builder
	b.WriteString(":root {\n")
	if rgb, ok := directory.ParseAccent(m.accent); ok {
		d := deriveAccent(rgb)
		b.WriteString("  --accent: " + m.accent + ";\n")
		b.WriteString("  --accent-on: " + d.on.hex() + ";\n")
		b.WriteString("  --accent-hover: " + d.hover.hex() + ";\n")
		b.WriteString("  --accent-text: " + d.text.hex() + ";\n")
		b.WriteString("  --accent-text-dark: " + d.textDark.hex() + ";\n")
	}
	if u := m.backgroundURL(); u != "" {
		b.WriteString(`  --backdrop: url("` + u + "\");\n")
	}
	if m.font == "noto-sans" { // the head of fonts.css's --font-sans (theme-fonts design.md Decision 1)
		b.WriteString("  --font: 'Noto Sans';\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// colour is an sRGB colour, gamma-encoded channels 0 to 255; unrounded where the browser mixes
// it (the tints), rounded where the stylesheet names it.
type colour [3]float64

var (
	white        = colour{0xff, 0xff, 0xff}
	black        = colour{0, 0, 0}
	hoverRow     = colour{0xec, 0xee, 0xf2} // the kit's --color-surface-hover, light
	hoverRowDark = colour{0x23, 0x29, 0x32} // the same, dark
	darkSurface  = colour{0x16, 0x1a, 0x20}
)

const minTextContrast = 4.5 // WCAG 2's AA threshold for normal text

// accentShades are the colours the pages derive from an accent (accent-any-colour design.md
// Decision 1): on is the text on an accent fill, hover the hovered fill, text and textDark the
// accent's shade for text and lines in the light and the dark scheme.
type accentShades struct{ on, hover, text, textDark colour }

// deriveAccent computes a's shades so that text reaches 4.5:1 whatever the accent: white text on
// the fill where white reaches it, else black (which then has more than 4.67:1); the text shades
// move towards black (white) in 5 % steps until they reach it against the darkest (lightest)
// backgrounds they sit on, the hovered row and the accent's tint (--color-primary-subtle).
func deriveAccent(rgb [3]uint8) accentShades {
	a := colour{float64(rgb[0]), float64(rgb[1]), float64(rgb[2])}
	var d accentShades
	if contrast(white, a) >= minTextContrast {
		d.on, d.hover = white, mix(a, 80, black).rounded()
	} else {
		d.on, d.hover = black, mix(a, 80, white).rounded()
	}
	d.text = readableShade(a, black, hoverRow, mix(a, 10, white))
	d.textDark = readableShade(a, white, hoverRowDark, mix(a, 22, darkSurface))
	return d
}

// readableShade mixes a with towards in 5 % steps and returns the first mix with at least 4.5:1
// against both backgrounds; towards itself (black or white) always has.
func readableShade(a, towards, bg1, bg2 colour) colour {
	for keep := 100.0; keep > 0; keep -= 5 {
		if c := mix(a, keep, towards).rounded(); contrast(c, bg1) >= minTextContrast && contrast(c, bg2) >= minTextContrast {
			return c
		}
	}
	return towards
}

// mix is color-mix(in srgb, a keep%, b): the gamma-encoded channels mixed.
func mix(a colour, keep float64, b colour) colour {
	var c colour
	for i := range c {
		c[i] = (a[i]*keep + b[i]*(100-keep)) / 100
	}
	return c
}

func (c colour) rounded() colour { return colour{math.Round(c[0]), math.Round(c[1]), math.Round(c[2])} }

func (c colour) hex() string {
	r := c.rounded()
	return fmt.Sprintf("#%02x%02x%02x", int(r[0]), int(r[1]), int(r[2]))
}

// luminance is the relative luminance of c as WCAG 2 defines it: 0 black, 1 white.
func luminance(c colour) float64 {
	var lin [3]float64
	for i, v := range c {
		s := v / 255
		if s <= 0.04045 {
			lin[i] = s / 12.92
		} else {
			lin[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// contrast is the WCAG 2 contrast ratio of a and b, 1 to 21.
func contrast(a, b colour) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// page is what the templates show of m.
func (m mergedTheme) page() pageTheme {
	p := builtinTheme()
	if m.wordmark != "" {
		p.Wordmark, p.WordmarkText = m.wordmark, m.wordmark
	}
	if m.heading != "" {
		p.Heading = i18n.Plain(m.heading)
	}
	p.Message, p.Logo = m.message, m.logoURL()
	p.Accent, p.Backdrop = m.accent != "", m.backgroundDigest != ""
	p.FontPreload = fontPreload[m.font]
	p.Look = lookClasses(m.preset, m.corners, m.shadow, p.Backdrop)
	p.Bar, p.Plate = barClass(m.topbar), plateValue(m.logoPlate)
	if p.Accent || p.Backdrop || m.font != "" {
		p.CSS = "/theme/" + m.cssKey + ".css?v=" + version(kek.Hash(m.css()))
	}
	return p
}

// pageClient is the client_id of the client a page belongs to, "" for the default
// (Decision 4). It picks a look and nothing else.
func (h *handler) pageClient(r *http.Request, v *view) string {
	ctx := r.Context()
	switch {
	case v.builtin:
		return ""
	case v.client != nil: // rpLogout's own pages
		return *v.client
	case v.MFA != nil: // /login/mfa: the opened pending sign-in
		return h.returnSlug(ctx, v.MFA.Return)
	case v.Flow != nil: // /login/code, /login/password-new: the opened flow
		return h.returnSlug(ctx, v.Flow.Return)
	case r.URL.Path == "/oauth2/authorize":
		return r.URL.Query().Get("client_id")
	case r.URL.Path == "/oauth2/consent": // the request its sealed value carries, when it authenticated
		if v.st != nil {
			return authorizeClient(v.st.ret)
		}
	case r.URL.Path == "/oauth2/logout": // the confirmation form's hidden client_id
		return r.FormValue("client_id")
	case r.URL.Path == "/device/confirm": // the confirmation's own device authorization
		return h.returnSlug(ctx, deviceConfirmTarget(r))
	case r.URL.Path == "/login", r.URL.Path == "/login/password", r.URL.Path == "/login/passkey", r.URL.Path == "/signup":
		return h.returnSlug(ctx, safeReturn(r.FormValue("return")))
	}
	return ""
}

// deviceConfirmTarget is the confirmation r is for, as a return target; "" for a malformed id.
func deviceConfirmTarget(r *http.Request) string {
	id, err := uuid.Parse(r.FormValue("id"))
	if err != nil {
		return ""
	}
	return oidc.DeviceTarget(id)
}

// authorizeClient is the client_id of a return target that is an authorization request, "" for
// any other.
func authorizeClient(ret string) string {
	q, ok := authorizeQuery(ret)
	if !ok {
		return ""
	}
	return q.Get("client_id")
}

// authorizeQuery is the query of a return target that is an authorization request; false for any
// other.
func authorizeQuery(ret string) (url.Values, bool) {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return nil, false
	}
	return u.Query(), true
}

// pageRequest is the authorization request or device confirmation a page continues, "" for none
// (signin-client-chip design.md Decision 1): the same cases as pageClient, keep the two in step, but
// the whole target rather than its client_id, and no sign-out page. Its client is not checked here:
// clientBand does.
func pageRequest(r *http.Request, v *view) string {
	switch {
	case v.builtin:
		return ""
	case r.URL.Path == "/oauth2/logout": // sign-out, themed but not a sign-in
		return ""
	case v.MFA != nil: // /login/mfa: the pending sign-in, or the step-up's target
		return v.MFA.Return
	case v.Flow != nil: // /login/code, /login/password-new: the flow
		return v.Flow.Return
	case r.URL.Path == "/oauth2/authorize":
		return "/oauth2/authorize?" + r.URL.RawQuery
	case r.URL.Path == "/oauth2/consent":
		if v.st != nil {
			return v.st.ret
		}
	case r.URL.Path == "/device/confirm":
		return deviceConfirmTarget(r)
	case r.URL.Path == "/login", r.URL.Path == "/login/password", r.URL.Path == "/login/passkey", r.URL.Path == "/signup":
		return safeReturn(r.FormValue("return"))
	case r.URL.Path == "/signup/verify": // the pending sign-up's stored return target
		return v.Return
	}
	return ""
}

// clientBand is the band naming the client at the top of the card, nil for none: only for a
// request the authorization endpoint identifies (client known, redirect URI registered), checked
// now, and never for the built-in admin client (signin-client-chip design.md Decisions 2 to 4). A
// lookup error is logged and the page served without it.
func (h *handler) clientBand(r *http.Request, v *view) *clientBand {
	ret := pageRequest(r, v)
	var c directory.Client
	var ok bool
	var err error
	if q, isReq := authorizeQuery(ret); isReq {
		c, ok, err = h.oidc.Identify(r.Context(), q)
	} else if _, isDevice := deviceTargetID(ret); isDevice {
		c, _, ok, err = h.returnClient(r.Context(), ret) // a device confirmation's client (device-code design.md Decision 6)
	}
	if err != nil {
		// The error only: the request carries state, nonce and code_challenge.
		h.log.ErrorContext(r.Context(), "client band not read", "error", err)
		return nil
	}
	if !ok || c.ID == directory.AdminClientID {
		return nil
	}
	b := &clientBand{Lead: i18n.BandSigningIn, Name: c.Name}
	if strings.HasPrefix(r.URL.Path, "/signup") {
		b.Lead = i18n.BandCreatingAccount
	}
	if u := clientLogoURL(c.ID, c.Logo); u != nil {
		b.Logo = *u
	}
	return b
}

// pageTheme looks up the theme of the page r renders with v: the built-in look for the error
// page, and when the themes cannot be read.
func (h *handler) pageTheme(r *http.Request, v *view) pageTheme {
	if v.builtin {
		return builtinTheme()
	}
	def, own, err := h.dir.PageSettings(r.Context(), h.pageClient(r, v))
	if err != nil {
		h.log.ErrorContext(r.Context(), "theme not read", "error", err)
		return builtinTheme()
	}
	return h.merge(r.Context(), def, own).page()
}

// brandOut is the default theme's brand, for the top bars of the profile and admin apps
// (apps-use-theme): its wordmark ("" when unset) and its logo's URL (null without one). The apps
// draw the built-in mark without a logo, and the wordmark beside the logo or mark when set (one-top-bar).
// Accent and BackgroundURL are the account API contract's fields (api-account-contract design.md
// Decision 3): the accent as the stylesheet reads it ("" when unset), the background image's URL
// (null for none, or a preset).
type brandOut struct {
	Wordmark      string  `json:"wordmark"`
	LogoURL       *string `json:"logo_url"`
	Accent        string  `json:"accent"`
	BackgroundURL *string `json:"background_url"`
	// Topbar and LogoPlate are the default theme's top bar style and logo plate, "follow" and "none"
	// where nothing sets them (topbar-style design.md Decision 4).
	Topbar    string `json:"topbar"`
	LogoPlate string `json:"logo_plate"`
}

// defaultAccent is the built-in accent: the blue of the kit, for a theme that sets none.
const defaultAccent = "#0b5cad"

func (h *handler) brand(ctx context.Context) (brandOut, error) {
	def, _, err := h.dir.PageSettings(ctx, "")
	if err != nil {
		return brandOut{}, err
	}
	m := h.merge(ctx, def, directory.Settings{})
	out := brandOut{Wordmark: m.wordmark, Accent: m.accent, Topbar: lookOr(m.topbar, "topbar"), LogoPlate: plateValue(m.logoPlate)}
	if out.Accent == "" {
		out.Accent = defaultAccent // the built-in blue, always, when no theme sets one (api-account contract)
	}
	if u := m.logoURL(); u != "" {
		out.LogoURL = &u
	}
	if u := m.backgroundURL(); u != "" {
		out.BackgroundURL = &u
	}
	return out, nil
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
	cacheFor(w, r, kek.Hash(css))
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(css))
}

// themeImage serves GET /theme/{key}/logo and …/background. The 404, the caching headers and a
// 304 are decided on the digest alone; only a 200 reads the image.
func (h *handler) themeImage(which string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseThemeKey(r.PathValue("key"))
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		h.serveImage(w, r, "same-origin", true,
			func() (imageHead, error) {
				ct, digest, err := h.dir.ThemeImageDigest(r.Context(), id, which)
				return imageHead{ContentType: ct, Digest: digest}, err
			},
			func() ([]byte, string, error) {
				img, err := h.dir.ThemeImage(r.Context(), id, which)
				return img.Data, img.Digest, err
			})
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
