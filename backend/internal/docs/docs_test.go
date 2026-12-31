package docs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var site = fstest.MapFS{
	"index.html":                {Data: []byte("<h1>Documentation</h1>")},
	"404.html":                  {Data: []byte("<h1>Page not found</h1>")},
	"users/index.html":          {Data: []byte("<h1>For users</h1>")},
	"users/passkeys/index.html": {Data: []byte("<h1>Passkeys</h1>")},
	"_astro/Page.D2kq9x1a.css":  {Data: []byte("body{}")},
	"_astro/tree.B1c2d3e4.svg":  {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
	"admin/.keep":               {Data: []byte("")},
}

func get(site fstest.MapFS, method, target string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	if site == nil {
		Mount(mux, nil)
	} else {
		Mount(mux, site)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestMount(t *testing.T) {
	for _, c := range []struct {
		target, location, cache, body string
		status                        int
	}{
		{"/docs", "/docs/", "", "", 308},
		{"/docs/", "", "public, max-age=900", "<h1>Documentation</h1>", 200},
		{"/docs/users", "/docs/users/", "", "", 308},
		{"/docs/users/", "", "public, max-age=900", "<h1>For users</h1>", 200},
		{"/docs/users/passkeys/", "", "public, max-age=900", "<h1>Passkeys</h1>", 200},
		{"/docs/users/passkeys", "/docs/users/passkeys/", "", "", 308},
		{"/docs/_astro/Page.D2kq9x1a.css", "", "public, max-age=31536000, immutable", "body{}", 200},
		{"/docs/users/nope/", "", "public, max-age=900", "<h1>Page not found</h1>", 404},
		{"/docs/_astro/Page.AAAAAAAA.css", "", "public, max-age=900", "<h1>Page not found</h1>", 404},
		{"/docs/admin/", "", "public, max-age=900", "<h1>Page not found</h1>", 404},
		{"/docs/users?x=1", "/docs/users/?x=1", "", "", 308},
		{"/docs/_astro/", "", "public, max-age=900", "<h1>Page not found</h1>", 404},
		{"/docs/_astro/Page.D2kq9x1a.css/", "", "public, max-age=900", "<h1>Page not found</h1>", 404},
	} {
		w := get(site, "GET", c.target)
		if w.Code != c.status || w.Header().Get("Location") != c.location || w.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s: %d Location %q Cache-Control %q", c.target, w.Code, w.Header().Get("Location"), w.Header().Get("Cache-Control"))
		}
		if c.body != "" && w.Body.String() != c.body {
			t.Errorf("%s: body %q", c.target, w.Body.String())
		}
		if w.Header().Get("Content-Security-Policy") != CSP {
			t.Errorf("%s: CSP %q", c.target, w.Header().Get("Content-Security-Policy"))
		}
	}
	if strings.Contains(CSP, "unsafe-inline") || strings.Contains(CSP, "'unsafe-eval'") {
		t.Errorf("CSP allows inline script or style, or eval: %s", CSP)
	}
	if w := get(site, "GET", "/docs/"); w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("/docs/: Content-Type %q", w.Header().Get("Content-Type"))
	}
	// Diagrams are SVG files beside the pages, emitted under _astro/ by the build.
	if w := get(site, "GET", "/docs/_astro/tree.B1c2d3e4.svg"); w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("svg: %d Content-Type %q Cache-Control %q", w.Code, w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
	}
	if w := get(site, "HEAD", "/docs/users/nope/"); w.Code != 404 || w.Body.Len() != 0 {
		t.Errorf("HEAD 404: %d, %d bytes", w.Code, w.Body.Len())
	}
}

func TestNotBuilt(t *testing.T) {
	w := get(nil, "GET", "/docs/")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "not built") || w.Header().Get("Content-Security-Policy") != CSP {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

// The search (docs-search): the documentation's policy allows the site's own scripts and workers, WebAssembly under
// 'wasm-unsafe-eval', and nothing inline; and the index files are served like any other file.
func TestSearchPolicyAndIndex(t *testing.T) {
	withIndex := fstest.MapFS{
		"index.html":                {Data: []byte("<h1>Documentation</h1>")},
		"pagefind/pagefind.js":      {Data: []byte("export {}")},
		"_astro/search.D3f4a5b6.js": {Data: []byte("1")},
	}
	w := get(withIndex, "GET", "/docs/pagefind/pagefind.js")
	if w.Code != 200 || w.Body.String() != "export {}" || w.Header().Get("Cache-Control") != "public, max-age=900" {
		t.Errorf("pagefind.js: %d %q %q", w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
	}
	csp := get(withIndex, "GET", "/docs/").Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self' 'wasm-unsafe-eval'", "worker-src 'self'", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("policy %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "'unsafe-eval'") {
		t.Errorf("policy allows inline or eval: %q", csp)
	}
}
