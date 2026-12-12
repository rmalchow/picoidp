// Package spa embeds the production builds of the web apps (frontend/, written by ng build into
// dist/<app>) and serves them. A checkout without a build still compiles: dist/.gitkeep keeps the
// embed pattern valid, and a missing app is answered with 503.
package spa

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
)

//go:embed all:dist
var dist embed.FS

// App returns the build of the app name, ok only when its entry page exists.
func App(name string) (fs.FS, bool) {
	sub, err := fs.Sub(dist, "dist/"+name)
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, false
	}
	return sub, true
}

// CSP is the Content-Security-Policy of every app response.
const CSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// hashed matches the names Angular gives files with a content hash (outputHashing: all):
// main-FMNEB2EM.js, and lazy chunks in base64url such as chunk-BWe1W-nE.js.
var hashed = regexp.MustCompile(`-[A-Za-z0-9_-]{8}\.(js|css)$`)

// Handler serves app (nil: not built, 503) for a pattern ending in {path...}. Regular files other
// than index.html are served as they are; a missing name with an extension is 404; everything else
// is the entry page, served only when gate allows it (gate answers the request otherwise). gate also
// names the language the app starts in: the entry page's root element carries it and its writing
// direction (i18n-profile design.md Decision 2); "" leaves the page as built.
func Handler(name string, app fs.FS, gate func(http.ResponseWriter, *http.Request) (lang, dir string, ok bool)) http.Handler {
	gz := &gzipped{m: map[string][]byte{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy", CSP)
		if app == nil {
			http.Error(w, "the "+name+" app is not built into this binary (run ng build "+name+")", http.StatusServiceUnavailable)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/")
		if p == "" {
			p = "."
		}
		fi, err := fs.Stat(app, p)
		switch {
		case err == nil && fi.Mode().IsRegular() && p != "index.html":
			serveFile(w, r, app, p, gz)
			return
		case err != nil && strings.Contains(path.Base(p), "."):
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		lang, dir, ok := gate(w, r)
		if !ok {
			return
		}
		page, err := fs.ReadFile(app, "index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if lang != "" {
			page = bytes.Replace(page, []byte(`<html lang="en">`), []byte(`<html lang="`+lang+`" dir="`+dir+`">`), 1)
		}
		hd.Set("Cache-Control", "no-store")
		hd.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
}

// gzipped holds the gzip form of an app's scripts and stylesheets, made at their first request.
type gzipped struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (g *gzipped) of(app fs.FS, p string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if b, ok := g.m[p]; ok {
		return b, nil
	}
	b, err := fs.ReadFile(app, p)
	if err != nil {
		return nil, err
	}
	g.m[p] = Gzip(b)
	return g.m[p], nil
}

func serveFile(w http.ResponseWriter, r *http.Request, app fs.FS, p string, gz *gzipped) {
	f, err := app.Open(p)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	fi, err := f.Stat()
	if !ok || err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if hashed.MatchString(p) || strings.HasPrefix(p, "media/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	// Scripts and stylesheets are sent compressed when the browser accepts it.
	if ext := path.Ext(p); ext == ".js" || ext == ".css" {
		w.Header().Set("Vary", "Accept-Encoding")
		if AcceptsGzip(r.Header.Get("Accept-Encoding")) {
			if b, err := gz.of(app, p); err == nil {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, p, fi.ModTime(), bytes.NewReader(b))
				return
			}
		}
	}
	http.ServeContent(w, r, p, fi.ModTime(), rs)
}

// Gzip returns b compressed at the best level.
func Gzip(b []byte) []byte {
	var out bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return out.Bytes()
}

// AcceptsGzip reports whether an Accept-Encoding header names gzip with a weight above zero.
func AcceptsGzip(header string) bool {
	for p := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(p), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}
