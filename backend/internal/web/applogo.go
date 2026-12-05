package web

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/applogos"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// clientLogoURL is the host-relative URL of a client's logo, nil without one (client-logos
// design.md Decision 6): a built-in logo's file, or the upload's file versioned by its digest.
func clientLogoURL(id uuid.UUID, logo string) *string {
	if logo == "" {
		return nil
	}
	u := "/static/app-logos/" + logo + ".svg"
	if d := (directory.Client{Logo: logo}).LogoDigest(); d != "" {
		u = "/client-logos/" + id.String() + "?v=" + version(d)
	}
	return &u
}

// logoHeaders are the headers both logo files carry: no sniffing, nothing run when opened
// directly, not embeddable by other sites.
func logoHeaders(w http.ResponseWriter) {
	hd := w.Header()
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// appLogo serves GET /static/app-logos/{file}: a built-in logo, {name}.svg, cached for a week.
func (h *handler) appLogo(w http.ResponseWriter, r *http.Request) {
	logoHeaders(w)
	// Still sandboxed, but inline images load: an unaltered hand-added mark may hold one checked
	// raster image as data (third-party-notices design.md Decision 3). Uploaded logos keep
	// logoHeaders' policy.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; sandbox")
	name, ok := strings.CutSuffix(r.PathValue("file"), ".svg")
	var b []byte
	if ok {
		b, ok = applogos.File(name)
	}
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = w.Write(b)
}

// clientLogo serves GET /client-logos/{id}: a client's uploaded logo, revalidated against its
// digest as an avatar is. No upload, an unknown and a malformed id are the same 404.
func (h *handler) clientLogo(w http.ResponseWriter, r *http.Request) {
	logoHeaders(w)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	l, err := h.dir.ClientLogo(r.Context(), id)
	if errors.Is(err, directory.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		h.log.ErrorContext(r.Context(), "client logo not read", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", l.ContentType)
	hd.Set("ETag", `"`+l.Digest+`"`)
	hd.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", l.UpdatedAt, bytes.NewReader(l.Data))
}

// putClientLogo is PUT /api/clients/{id}/logo: the body is the image, declared by its content
// type, read only once the caller's write on the client is established.
func (h *handler) putClientLogo(w http.ResponseWriter, r *http.Request, a adm) {
	obj, set, ok := h.target(w, r, a, "id", directory.KindClient)
	if !ok || !need(w, set, access.Write) || !hasType(w, r, "image/png", "image/jpeg", "image/webp") {
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, directory.MaxThemeImageBytes+1))
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	if len(data) > directory.MaxThemeImageBytes {
		apiError(w, http.StatusRequestEntityTooLarge, "too_large", "the image must be at most 2 MiB", "logo")
		return
	}
	img, err := directory.NormalizeClientLogo(r.Context(), data)
	if err == nil {
		_, err = h.dir.SetClientLogoImage(r.Context(), a.actor(), obj.ID, img)
	}
	if err != nil {
		h.adminFail(w, r, err)
		return
	}
	h.writeObject(w, r, a, obj.ID, http.StatusOK, nil)
}
