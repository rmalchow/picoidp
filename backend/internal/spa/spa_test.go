package spa

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func serve(h http.Handler, target string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle("GET /profile/{path...}", h)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
	return w
}

func TestHandler(t *testing.T) {
	app := fstest.MapFS{
		"index.html":                {Data: []byte("<app-root></app-root>")},
		"main-7Q2ZK4LD.js":          {Data: []byte("console.log(1)")},
		"chunk-BWe1W-nE.js":         {Data: []byte("console.log(2)")},
		"favicon.svg":               {Data: []byte("<svg/>")},
		"media/font-ABCDEFGH.woff2": {Data: []byte("font")},
	}
	signedIn := false
	gate := func(w http.ResponseWriter, r *http.Request) bool {
		if !signedIn {
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusSeeOther)
		}
		return signedIn
	}
	h := Handler("profile", app, gate)
	for _, c := range []struct {
		target, cache string
		status        int
	}{
		{"/profile/main-7Q2ZK4LD.js", "public, max-age=31536000, immutable", 200},
		{"/profile/chunk-BWe1W-nE.js", "public, max-age=31536000, immutable", 200},
		{"/profile/favicon.svg", "no-cache", 200},
		{"/profile/chunk-AAAAAAAA.js", "", 404},
		{"/profile/security", "", 303},
		{"/profile/index.html", "", 303},
		{"/profile/media/", "", 303},
	} {
		w := serve(h, c.target)
		if w.Code != c.status || w.Header().Get("Cache-Control") != c.cache || w.Header().Get("Content-Security-Policy") != CSP {
			t.Errorf("%s: %d %q", c.target, w.Code, w.Header().Get("Cache-Control"))
		}
	}
	signedIn = true
	for _, target := range []string{"/profile/", "/profile/security", "/profile/index.html"} {
		w := serve(h, target)
		if w.Code != 200 || w.Body.String() != "<app-root></app-root>" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q", target, w.Code, w.Body.String())
		}
	}
	if w := serve(h, "/profile"); w.Code/100 != 3 || w.Header().Get("Location") != "/profile/" {
		t.Errorf("/profile: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := serve(Handler("profile", nil, gate), "/profile/"); w.Code != 503 {
		t.Errorf("missing build: %d", w.Code)
	}
}
