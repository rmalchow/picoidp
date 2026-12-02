// Package spa embeds the production builds of the web apps (frontend/, written by ng build into
// dist/<app>) and serves them. A checkout without a build still compiles: dist/.gitkeep keeps the
// embed pattern valid, and a missing app is answered with 503.
package spa

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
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
// is the entry page, served only when gate allows it (gate answers the request otherwise).
func Handler(name string, app fs.FS, gate func(http.ResponseWriter, *http.Request) bool) http.Handler {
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
			serveFile(w, r, app, p)
			return
		case err != nil && strings.Contains(path.Base(p), "."):
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if !gate(w, r) {
			return
		}
		page, err := fs.ReadFile(app, "index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		hd.Set("Cache-Control", "no-store")
		hd.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
}

func serveFile(w http.ResponseWriter, r *http.Request, app fs.FS, p string) {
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
	http.ServeContent(w, r, p, fi.ModTime(), rs)
}
