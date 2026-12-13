package web

import (
	"net/http"

	"github.com/google/uuid"
)

// avatar serves GET /avatars/{id}: public, stable, revalidated against the digest. No avatar, an
// inactive user and an unknown or malformed id are the same 404.
func (h *handler) avatar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	h.serveImage(w, r, "cross-origin", false,
		func() (imageHead, error) {
			a, err := h.dir.AvatarHead(r.Context(), id)
			return imageHead{a.ContentType, a.Digest, a.UpdatedAt}, err
		},
		func() ([]byte, string, error) {
			a, err := h.dir.Avatar(r.Context(), id)
			return a.Data, a.Digest, err
		})
}
