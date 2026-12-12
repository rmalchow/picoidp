package spa

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func serve(h http.Handler, target string, hdr ...string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.Handle("GET /profile/{path...}", h)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", target, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	mux.ServeHTTP(w, r)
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
	gate := func(w http.ResponseWriter, r *http.Request) (string, string, bool) {
		if !signedIn {
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusSeeOther)
		}
		return "", "", signedIn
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
	// The gate's language on the root element.
	built := fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><html lang="en"><body></body></html>`)}}
	de := Handler("profile", built, func(http.ResponseWriter, *http.Request) (string, string, bool) { return "de", "ltr", true })
	if w := serve(de, "/profile/"); w.Body.String() != `<!doctype html><html lang="de" dir="ltr"><body></body></html>` {
		t.Errorf("language: %s", w.Body.String())
	}
}

// TestGzip: scripts and stylesheets go compressed when accepted, with the same cache headers;
// other files and refusing browsers get them as they are.
func TestGzip(t *testing.T) {
	js := bytes.Repeat([]byte("console.log(1);"), 100)
	app := fstest.MapFS{
		"index.html":       {Data: []byte("<app-root></app-root>")},
		"main-7Q2ZK4LD.js": {Data: js},
		"styles.css":       {Data: []byte("body{color:red}")},
		"favicon.svg":      {Data: []byte("<svg/>")},
	}
	h := Handler("profile", app, func(http.ResponseWriter, *http.Request) (string, string, bool) { return "", "", true })
	for i := 0; i < 2; i++ { // the second time from the cache
		w := serve(h, "/profile/main-7Q2ZK4LD.js", "Accept-Encoding", "gzip, br")
		if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Vary") != "Accept-Encoding" ||
			w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
			t.Fatalf("gzip: %d %v", w.Code, w.Header())
		}
		zr, err := gzip.NewReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(zr); !bytes.Equal(b, js) {
			t.Error("gzip: another script")
		}
	}
	if w := serve(h, "/profile/styles.css", "Accept-Encoding", "gzip"); w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("styles.css: %v", w.Header())
	}
	if w := serve(h, "/profile/main-7Q2ZK4LD.js", "Accept-Encoding", "gzip;q=0"); w.Header().Get("Content-Encoding") != "" || !bytes.Equal(w.Body.Bytes(), js) {
		t.Errorf("gzip;q=0: %v", w.Header())
	}
	if w := serve(h, "/profile/favicon.svg", "Accept-Encoding", "gzip"); w.Header().Get("Content-Encoding") != "" || w.Body.String() != "<svg/>" {
		t.Errorf("favicon.svg: %v", w.Header())
	}
}

func TestAcceptsGzip(t *testing.T) {
	for h, want := range map[string]bool{"": false, "gzip": true, "br, GZIP;q=0.5": true, "gzip;q=0": false, "deflate": false, "x-gzip": false} {
		if AcceptsGzip(h) != want {
			t.Errorf("%q: %v", h, !want)
		}
	}
}
