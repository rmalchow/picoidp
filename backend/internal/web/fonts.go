package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/spa"
)

// The idp's one copy of its fonts (theme-fonts design.md Decision 4): static/fonts is written by
// frontend/scripts/fonts.mjs from the @fontsource-variable packages and committed. The sign-in pages,
// the apps and the documentation all link /static/fonts/fonts.css, which names the files by content
// hash and defines the font stack (--font-sans).
//
//go:embed static/fonts
var fontFiles embed.FS

// fontCredit is one font of static/fonts/fonts.json, credited on /attributions with its licence.
type fontCredit struct {
	Family    string `json:"family"`
	Package   string `json:"package"`
	Version   string `json:"version"`
	Licence   string `json:"licence"` // the licence file's name in static/fonts
	Copyright string `json:"copyright"`
	Text      string `json:"-"` // the licence text
}

// fontsCSS serves fonts.css (about 4 KB, under 1 KB compressed, since drop-cjk-fonts).
var fontsCSS = revalidated("text/css; charset=utf-8", mustRead("static/fonts/fonts.css"))

// fontCredits are the fonts with their licence texts, in stack order.
var fontCredits = func() []fontCredit {
	var out []fontCredit
	if err := json.Unmarshal(mustRead("static/fonts/fonts.json"), &out); err != nil {
		panic("static/fonts/fonts.json: " + err.Error())
	}
	for i := range out {
		out[i].Text = string(mustRead("static/fonts/" + out[i].Licence))
	}
	return out
}()

// fontPreload is the URL of a Latin head's latin slice, preloaded by the sign-in pages: keyed by
// the --font value the theme stylesheet sets ("" for the built-in Roboto Condensed).
var fontPreload = map[string]string{
	"":          latinSlice("roboto-condensed-latin."),
	"noto-sans": latinSlice("noto-sans-latin."),
}

func latinSlice(prefix string) string {
	names, _ := fs.Glob(fontFiles, "static/fonts/"+prefix+"*.woff2")
	if len(names) != 1 {
		panic("static/fonts: no single " + prefix + "….woff2")
	}
	return "/static/fonts/" + strings.TrimPrefix(names[0], "static/fonts/")
}

func mustRead(name string) []byte {
	b, err := fontFiles.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}

// fontFile serves GET /static/fonts/{file}: fonts.css revalidated and gzip-compressed when accepted,
// a font file cached for a year (its name changes with its content), anything else 404.
func fontFile(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("X-Content-Type-Options", "nosniff")
	name := r.PathValue("file")
	if name == "fonts.css" {
		fontsCSS(w, r)
		return
	}
	b, err := fontFiles.ReadFile("static/fonts/" + name)
	if err != nil || !strings.HasSuffix(name, ".woff2") || strings.Contains(name, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	hd.Set("Content-Type", "font/woff2")
	hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(b)
}

// revalidated serves body as contentType, revalidated on every use (no-cache, an ETag of its
// digest) and gzip-compressed when accepted; the digest and the gzip form are made once.
func revalidated(contentType string, body []byte) http.HandlerFunc {
	gz, digest := spa.Gzip(body), kek.Hash(string(body))
	return func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Type", contentType)
		hd.Set("Cache-Control", "no-cache")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Vary", "Accept-Encoding")
		b, etag := body, digest
		if spa.AcceptsGzip(r.Header.Get("Accept-Encoding")) {
			hd.Set("Content-Encoding", "gzip")
			b, etag = gz, digest+"-gz"
		}
		hd.Set("ETag", `"`+etag+`"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	}
}
