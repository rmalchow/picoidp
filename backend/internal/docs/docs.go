// Package docs embeds the documentation site (docs/site, written by astro build into dist/site) and
// serves it under /docs/. A checkout without a build still compiles: dist/.gitkeep keeps the embed
// pattern valid, and a missing build is answered with 503.
package docs

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Site returns the embedded build, ok only when its overview page exists.
func Site() (fs.FS, bool) {
	sub, err := fs.Sub(dist, "dist/site")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, false
	}
	return sub, true
}

// CSP is the Content-Security-Policy of every documentation response: scripts, workers and connections only from the
// site itself (the search, docs-search design), WebAssembly only under 'wasm-unsafe-eval', no inline style, no form,
// no framing (docs-site design.md Decision 6).
const CSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; connect-src 'self'; " +
	"style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Mount adds GET /docs and GET /docs/{path...}, serving site (nil: not built, 503).
func Mount(mux *http.ServeMux, site fs.FS) {
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, _ *http.Request) {
		headers(w)
		redirect(w, "/docs/")
	})
	mux.HandleFunc("GET /docs/{path...}", func(w http.ResponseWriter, r *http.Request) {
		headers(w)
		if site == nil {
			http.Error(w, "the documentation is not built into this binary (run astro build in docs/site)", http.StatusServiceUnavailable)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/")
		if p == "" {
			p = "."
		}
		fi, err := fs.Stat(site, p)
		if err == nil && fi.IsDir() {
			if _, err := fs.Stat(site, path.Join(p, "index.html")); err != nil {
				notFound(w, r, site)
				return
			}
			// path.Clean dropped the trailing slash: read it from the request.
			if !strings.HasSuffix(r.URL.Path, "/") {
				to := "/docs/" + p + "/"
				if r.URL.RawQuery != "" {
					to += "?" + r.URL.RawQuery
				}
				redirect(w, to)
				return
			}
			p = path.Join(p, "index.html")
		} else if err != nil || strings.HasSuffix(r.URL.Path, "/") {
			notFound(w, r, site)
			return
		}
		serve(w, r, site, p, http.StatusOK)
	})
}

func headers(w http.ResponseWriter) {
	hd := w.Header()
	hd.Set("Content-Security-Policy", CSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
}

func redirect(w http.ResponseWriter, to string) {
	w.Header().Set("Location", to)
	w.WriteHeader(http.StatusPermanentRedirect)
}

// notFound answers 404 with the site's own page, or plain text when the build has none.
func notFound(w http.ResponseWriter, r *http.Request, site fs.FS) {
	if _, err := fs.Stat(site, "404.html"); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	serve(w, r, site, "404.html", http.StatusNotFound)
}

// serve writes the file p. Files under _astro/ carry a content hash in their name and never change; every
// other page is cached for 15 minutes. The contents are read from the embedded filesystem per request; only the
// structure of the site is ever held in memory.
func serve(w http.ResponseWriter, r *http.Request, site fs.FS, p string, status int) {
	f, err := site.Open(p)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	fi, err := f.Stat()
	if !ok || err != nil || !fi.Mode().IsRegular() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if strings.HasPrefix(p, "_astro/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=900")
	}
	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, rs)
		}
		return
	}
	http.ServeContent(w, r, p, fi.ModTime(), rs)
}
