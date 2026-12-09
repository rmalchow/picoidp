package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
)

// csrfToken is the form token bound to the browser token: HMAC-SHA256 keyed with the raw cookie
// value, so the same for every application's form in that browser and stale after any sign-in.
func csrfToken(cookie string) string {
	m := hmac.New(sha256.New, []byte(cookie))
	m.Write([]byte("csrf"))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// csrfOK reports whether the posted form carries the token of the request's browser token.
func csrfOK(r *http.Request, cookie string) bool {
	return cookie != "" && hmac.Equal([]byte(r.PostFormValue("csrf")), []byte(csrfToken(cookie)))
}
