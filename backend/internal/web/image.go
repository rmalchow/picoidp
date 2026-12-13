package web

import (
	"bytes"
	"errors"
	"net/http"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// imageHead is what an image's revalidation is decided on, read without the image's bytes.
type imageHead struct {
	ContentType, Digest string
	ModTime             time.Time // zero: no Last-Modified
}

// serveImage serves a stored image (an avatar, a client's logo, a theme's logo or background):
// sandboxed, never sniffed, revalidated against its digest. head decides the 404, the caching
// headers and a 304 without reading the image; only a 200 calls load. corp is the
// Cross-Origin-Resource-Policy; versioned images (the theme's) are cached for good when the
// request names their version (cacheFor), the others are always revalidated.
func (h *handler) serveImage(w http.ResponseWriter, r *http.Request, corp string, versioned bool,
	head func() (imageHead, error), load func() (data []byte, digest string, err error)) {
	hd := w.Header()
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cross-Origin-Resource-Policy", corp)
	fail := func(err error) bool {
		switch {
		case err == nil:
			return false
		case errors.Is(err, directory.ErrNotFound):
			http.Error(w, "not found", http.StatusNotFound)
		default:
			h.log.ErrorContext(r.Context(), "image not read", "path", r.URL.Path, "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return true
	}
	m, err := head()
	if fail(err) {
		return
	}
	if versioned {
		cacheFor(w, r, m.Digest)
	} else {
		hd.Set("ETag", `"`+m.Digest+`"`)
		hd.Set("Cache-Control", "no-cache")
	}
	if etagMatches(r.Header.Get("If-None-Match"), m.Digest) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, digest, err := load()
	if fail(err) { // removed in between: 404
		return
	}
	hd.Set("Content-Type", m.ContentType)
	hd.Set("ETag", `"`+digest+`"`) // changed in between: the bytes sent
	http.ServeContent(w, r, "", m.ModTime, bytes.NewReader(data))
}
