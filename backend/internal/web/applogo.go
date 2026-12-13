package web

import (
	"io"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// clientLogoURL is the host-relative URL of a client's uploaded logo, versioned by its digest; nil
// without one (client-logos design.md Decision 6). A built-in name an earlier release stored counts
// as no logo (logo-catalogue-frontend design Decision 4).
func clientLogoURL(id uuid.UUID, logo string) *string {
	d := (directory.Client{Logo: logo}).LogoDigest()
	if d == "" {
		return nil
	}
	u := "/client-logos/" + id.String() + "?v=" + version(d)
	return &u
}

// clientLogo serves GET /client-logos/{id}: a client's uploaded logo, revalidated against its
// digest as an avatar is. No upload, an unknown and a malformed id are the same 404.
func (h *handler) clientLogo(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	h.serveImage(w, r, "same-origin", false,
		func() (imageHead, error) {
			l, err := h.dir.ClientLogoHead(r.Context(), id)
			return imageHead{l.ContentType, l.Digest, l.UpdatedAt}, err
		},
		func() ([]byte, string, error) {
			l, err := h.dir.ClientLogo(r.Context(), id)
			return l.Data, l.Digest, err
		})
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
