package web

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// avatar serves GET /avatars/{id}: public, stable, revalidated against the digest. No avatar, an
// inactive user and an unknown id are the same 404.
func (h *handler) avatar(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	a, err := h.dir.Avatar(r.Context(), id)
	if errors.Is(err, directory.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		h.log.ErrorContext(r.Context(), "avatar not read", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	hd.Set("Content-Type", a.ContentType)
	hd.Set("ETag", `"`+a.Digest+`"`)
	hd.Set("Cache-Control", "no-cache")
	hd.Set("Cross-Origin-Resource-Policy", "cross-origin")
	http.ServeContent(w, r, "", a.UpdatedAt, bytes.NewReader(a.Data))
}
