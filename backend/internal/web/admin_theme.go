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

type themeImageJSON struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
}

// themeJSON is a theme's own values: "" and null where it inherits.
type themeJSON struct {
	Wordmark   string            `json:"wordmark"`
	Heading    string            `json:"heading"`
	Message    string            `json:"message"`
	Accent     string            `json:"accent"`
	Logo       *themeImageJSON   `json:"logo"`
	Background *themeImageJSON   `json:"background"`
	UpdatedAt  *time.Time        `json:"updated_at"`
	Configured map[string]string `json:"configured"` // field → source: IDP_SETTINGS_FILE or the variable
}

// themeAnswer is the theme of st's scope with its configured fields; st must come from a read
// (configured values laid over), not from a write's stored row (settings-provisioning
// design.md Decision 10).
func (h *handler) themeAnswer(st directory.Settings) themeJSON {
	t := st.Theme
	out := themeJSON{Wordmark: t.Wordmark, Heading: t.Heading, Message: t.Message, Accent: t.Accent,
		Configured: h.configured(st.ID, themeFields)}
	image := func(which string) *themeImageJSON {
		ct, digest := t.Image(which)
		if digest == "" {
			return nil
		}
		return &themeImageJSON{URL: "/theme/" + themeKey(st.ID) + "/" + which + "?v=" + version(digest), ContentType: ct}
	}
	out.Logo, out.Background = image("logo"), image("background")
	if !t.IsZero() && !st.UpdatedAt.IsZero() {
		u := st.UpdatedAt
		out.UpdatedAt = &u
	}
	return out
}

var (
	themeFields  = []string{"wordmark", "heading", "message", "accent", "logo", "background"}
	policyFields = append(slices.Clone(directory.PolicyFields), "overridable")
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
	st, err := h.dir.Settings(r.Context(), id)
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.themeAnswer(st))
}

func (h *handler) patchTheme(w http.ResponseWriter, r *http.Request, a adm) {
	id, ok := h.settingsTarget(w, r, a, access.Write)
	if !ok {
		return
	}
	var in struct {
		Wordmark optional[string] `json:"wordmark"`
		Heading  optional[string] `json:"heading"`
		Message  optional[string] `json:"message"`
		Accent   optional[string] `json:"accent"`
	}
	if !decode(w, r, &in) {
		return
	}
	var p directory.ThemePatch
	for _, f := range []struct {
		name string
		in   optional[string]
		dst  **string
	}{
		{"wordmark", in.Wordmark, &p.Wordmark}, {"heading", in.Heading, &p.Heading},
		{"message", in.Message, &p.Message}, {"accent", in.Accent, &p.Accent},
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

// imageConfigured answers 409 for a configured image; true when it has.
func (h *handler) imageConfigured(w http.ResponseWriter, id uuid.UUID, which string) bool {
	if h.dir.Configured(id)[which] == "" {
		return false
	}
	apiError(w, http.StatusConflict, "configured", "set by configuration", which)
	return true
}

// putThemeImage takes the image as the body, strictly in this order: permission, configured,
// declared type, size, decoding, store; nothing is read or decoded for a caller who may not
// write, nor for a configured image.
func (h *handler) putThemeImage(which string) func(http.ResponseWriter, *http.Request, adm) {
	return func(w http.ResponseWriter, r *http.Request, a adm) {
		id, ok := h.settingsTarget(w, r, a, access.Write)
		if !ok || h.imageConfigured(w, id, which) || !hasType(w, r, "image/png", "image/jpeg", "image/webp") {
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
