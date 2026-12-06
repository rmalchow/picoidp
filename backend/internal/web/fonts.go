package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"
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

// fontsCSS is fonts.css, its digest and its gzip form, made once at start (Decision 5: 195 KB, of it
// almost all the Chinese slices' unicode-range lists, about 66 KB compressed).
var fontsCSS, fontsCSSGzip, fontsCSSDigest = func() ([]byte, []byte, string) {
	css := mustRead("static/fonts/fonts.css")
	var b bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	_, _ = zw.Write(css)
	_ = zw.Close()
	return css, b.Bytes(), digestOf(string(css))
}()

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
		hd.Set("Content-Type", "text/css; charset=utf-8")
		hd.Set("Cache-Control", "no-cache")
		hd.Set("Vary", "Accept-Encoding")
		body := fontsCSS
		etag := fontsCSSDigest
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			hd.Set("Content-Encoding", "gzip")
			body, etag = fontsCSSGzip, fontsCSSDigest+"-gz"
		}
		hd.Set("ETag", `"`+etag+`"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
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

// acceptsGzip reports whether an Accept-Encoding header names gzip with a weight above zero.
func acceptsGzip(header string) bool {
	for p := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(p), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}
