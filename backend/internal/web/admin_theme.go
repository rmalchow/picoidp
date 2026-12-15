package web

import (
	"context"
	"io"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The admin API of the login theme (login-theming design.md Decision 11): the default theme at
// /api/theme, checked on the root folder, and a client's at /api/clients/{id}/theme, checked on
// the client.

// normalizers decode an uploaded theme image; a variable so that a test can see whether one runs.
var normalizers = map[string]func(context.Context, []byte) (directory.ThemeImage, error){
	"logo":       directory.NormalizeLogo,
	"background": directory.NormalizeBackground,
}

type themeImageOut struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
}

// themeValues are a theme's values: "" and null where it inherits.
type themeValues struct {
	Wordmark         string         `json:"wordmark"`
	Heading          string         `json:"heading"`
	Message          string         `json:"message"`
	Accent           string         `json:"accent"`
	Font             string         `json:"font"`
	Corners          string         `json:"corners"`
	Shadow           string         `json:"shadow"`
	Topbar           string         `json:"topbar"`
	LogoPlate        string         `json:"logo_plate"`
	Logo             *themeImageOut `json:"logo"`
	Background       *themeImageOut `json:"background"`
	BackgroundPreset string         `json:"background_preset"`
}

// themeOut is a theme's own values with its last change and configured fields.
type themeOut struct {
	themeValues
	UpdatedAt  *time.Time        `json:"updated_at"`
	Configured map[string]string `json:"configured"` // field → source: IDP_SETTINGS_FILE or the variable
}

// defaultThemeOut is the default's answer: also the fields clients may override.
type defaultThemeOut struct {
	themeOut
	Overridable []string `json:"overridable"`
}

// clientThemeOut is a client's answer: also the fields it may not override and the default's
// values, so that its editor needs no read of the default (theming-follow-default design.md
// Decision 2).
type clientThemeOut struct {
	themeOut
	Locked  []string    `json:"locked"`
	Default themeValues `json:"default"`
}

// valuesOf are st's theme values.
func valuesOf(st directory.Settings) themeValues {
	t := st.Theme
	out := themeValues{Wordmark: t.Wordmark, Heading: t.Heading, Message: t.Message, Accent: t.Accent, Font: t.Font,
		Corners: t.Corners, Shadow: t.Shadow, BackgroundPreset: t.BackgroundPreset, Topbar: t.Topbar, LogoPlate: t.LogoPlate}
	image := func(which string) *themeImageOut {
		ct, digest := t.Image(which)
		if digest == "" {
			return nil
		}
		return &themeImageOut{URL: "/theme/" + themeKey(st.ID) + "/" + which + "?v=" + version(digest), ContentType: ct}
	}
	out.Logo, out.Background = image("logo"), image("background")
	return out
}

// themeOf is the theme of id's scope with its configured fields, from the default's settings and
// id's own (both the default's for the default); they must come from a read (configured values
// laid over), not from a write's stored row (settings-provisioning design.md Decision 10).
func (h *handler) themeOf(id uuid.UUID, def, own directory.Settings) any {
	out := themeOut{themeValues: valuesOf(own), Configured: h.configured(id, themeFields)}
	if !own.Theme.IsZero() && !own.UpdatedAt.IsZero() {
		u := own.UpdatedAt
		out.UpdatedAt = &u
	}
	if id == directory.DefaultSettingsID {
		// theme_overridable is reported under the answer's name (Decision 4).
		if src := h.dir.Configured(id)["theme_overridable"]; src != "" {
			out.Configured["overridable"] = src
		}
		return defaultThemeOut{out, def.Theme.OverridableTheme()}
	}
	return clientThemeOut{out, def.Theme.LockedList(), valuesOf(def)}
}

var (
	themeFields  = append(slices.Clone(directory.ThemeFields), "background_preset")
	policyFields = append(slices.Clone(directory.PolicyFields), "admin_require_second_factor")
)

// configured is the configured fields among fields of id's scope, with their sources: a theme
// answer names the theme's, a policy answer the policy's.
func (h *handler) configured(id uuid.UUID, fields []string) map[string]string {
	all := h.dir.Configured(id)
	maps.DeleteFunc(all, func(k, _ string) bool { return !slices.Contains(fields, k) })
	return all
}

// settingsTarget is the settings id a theme or policy route names, with the caller's permission p
// checked: the root folder's for the default, the client's for a client's. It has answered when
// ok is false.
func (h *handler) settingsTarget(w http.ResponseWriter, r *http.Request, a adm, p access.Permission) (uuid.UUID, bool) {
	var (
		set access.Set
		ok  bool
		id  = directory.DefaultSettingsID
	)
	if r.PathValue("id") == "" {
		_, set, ok = h.targetOf(w, r, a, directory.RootID, directory.KindFolder)
	} else {
		var obj directory.Object
		obj, set, ok = h.target(w, r, a, "id", directory.KindClient)
		id = obj.ID
	}
	if !ok || !need(w, set, p) {
		return id, false
	}
	return id, true
}

func (h *handler) getTheme(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Read)
	if !ok {
		return
	}
	h.writeTheme(w, r, id)
}

// writeTheme answers with id's theme as read, after a write too.
func (h *handler) writeTheme(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	def, own, _, err := h.dir.SettingsPair(r.Context(), id)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.themeOf(id, def, own))
}

func (h *handler) patchTheme(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Write)
	if !ok {
		return
	}
	var in struct {
		Wordmark    optional[string]   `json:"wordmark"`
		Heading     optional[string]   `json:"heading"`
		Message     optional[string]   `json:"message"`
		Accent      optional[string]   `json:"accent"`
		Font        optional[string]   `json:"font"`
		Corners     optional[string]   `json:"corners"`
		Shadow      optional[string]   `json:"shadow"`
		Topbar      optional[string]   `json:"topbar"`
		LogoPlate   optional[string]   `json:"logo_plate"`
		Preset      optional[string]   `json:"background_preset"`
		Overridable optional[[]string] `json:"overridable"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Overridable.set && (id != directory.DefaultSettingsID || in.Overridable.value == nil) {
		badParam(w, "overridable") // a client has none; [] is the one spelling of "none"
		return
	}
	p := directory.ThemePatch{Overridable: in.Overridable.value}
	for _, f := range []struct {
		name string
		in   optional[string]
		dst  **string
	}{
		{"wordmark", in.Wordmark, &p.Wordmark}, {"heading", in.Heading, &p.Heading},
		{"message", in.Message, &p.Message}, {"accent", in.Accent, &p.Accent},
		{"font", in.Font, &p.Font}, {"corners", in.Corners, &p.Corners}, {"shadow", in.Shadow, &p.Shadow},
		{"topbar", in.Topbar, &p.Topbar}, {"logo_plate", in.LogoPlate, &p.LogoPlate},
		{"background_preset", in.Preset, &p.BackgroundPreset},
	} {
		if f.in.set && f.in.value == nil {
			badParam(w, f.name) // "" is the one spelling of "inherit"
			return
		}
		*f.dst = f.in.value
	}
	if _, err := h.dir.UpdateTheme(r.Context(), a.actor(), id, p); err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.writeTheme(w, r, id)
}

// imageConfigured answers 409 for a configured image, the background also under a configured
// preset (theme-looks design.md Decision 2); true when it has.
func (h *handler) imageConfigured(w http.ResponseWriter, id uuid.UUID, which string) bool {
	conf := h.dir.Configured(id)
	if conf[which] == "" && (which != "background" || conf["background_preset"] == "") {
		return false
	}
	apiError(w, http.StatusConflict, "configured", "set by configuration", which)
	return true
}

// imageLocked answers 409 for an image the client may not override; true when it has.
func (h *handler) imageLocked(w http.ResponseWriter, r *http.Request, id uuid.UUID, which string) bool {
	locked, err := h.dir.ThemeFieldLocked(r.Context(), id, which)
	if err != nil {
		h.adminFail(w, r, err)
		return true
	}
	if locked {
		h.adminFail(w, r, &directory.LockedError{Field: which})
	}
	return locked
}

// putThemeImage takes the image as the body, strictly in this order: permission, configured,
// locked, declared type, size, decoding, store; nothing is read or decoded for a caller who may
// not write, nor for a configured or locked image.
func (h *handler) putThemeImage(which string) func(http.ResponseWriter, *http.Request, adm) {
	return func(w http.ResponseWriter, r *http.Request, a adm) {
		id, ok := h.settingsTarget(w, r, a, access.Write)
		if !ok || h.imageConfigured(w, id, which) || h.imageLocked(w, r, id, which) || !hasType(w, r, "image/png", "image/jpeg", "image/webp") {
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, directory.MaxThemeImageBytes+1))
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		if len(data) > directory.MaxThemeImageBytes {
			apiError(w, http.StatusRequestEntityTooLarge, "too_large", "the image must be at most 2 MiB", which)
			return
		}
		img, err := normalizers[which](r.Context(), data)
		if err != nil {
			h.adminFail(w, r, err)
			return
		}
		if _, err := h.dir.SetThemeImage(r.Context(), a.actor(), id, which, &img); err != nil {
			h.adminFail(w, r, err)
			return
		}
		h.writeTheme(w, r, id)
	}
}

func (h *handler) deleteThemeImage(which string) func(http.ResponseWriter, *http.Request, adm) {
	return func(w http.ResponseWriter, r *http.Request, a adm) {
		id, ok := h.settingsTarget(w, r, a, access.Write)
		if !ok || h.imageConfigured(w, id, which) {
			return
		}
		if _, err := h.dir.SetThemeImage(r.Context(), a.actor(), id, which, nil); err != nil {
			h.adminFail(w, r, err)
			return
		}
		h.writeTheme(w, r, id)
	}
}
