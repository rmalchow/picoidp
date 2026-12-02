package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
)

// csrfToken is the form token bound to a session: HMAC-SHA256 keyed with the raw cookie value.
func csrfToken(cookie string) string {
	m := hmac.New(sha256.New, []byte(cookie))
	m.Write([]byte("csrf"))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// csrfOK reports whether the posted form carries the token of the request's session.
func csrfOK(r *http.Request, cookie string) bool {
	return cookie != "" && hmac.Equal([]byte(r.PostFormValue("csrf")), []byte(csrfToken(cookie)))
}
