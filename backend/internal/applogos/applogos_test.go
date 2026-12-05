package applogos

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// The checks of third-party-notices design.md Decisions 2 and 3, run on the embedded files: a hand
// edit of a generated file, or a manifest entry the generator would refuse, fails here.

// servedSVGs are the logo files the binary serves, by name.
func servedSVGs(t *testing.T) map[string][]byte {
	t.Helper()
	names, err := fs.Glob(files, "*.svg")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, n := range names {
		b, err := files.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(n, ".svg")] = b
	}
	return out
}

func TestManifestAndFilesMatch(t *testing.T) {
	svgs := servedSVGs(t)
	if len(Logos()) == 0 || len(svgs) == 0 {
		t.Fatal("no logos")
	}
	inManifest := map[string]bool{}
	for _, l := range Logos() {
		if inManifest[l.Name] {
			t.Errorf("%s: twice in logos.json", l.Name)
		}
		inManifest[l.Name] = true
		if _, ok := svgs[l.Name]; !ok {
			t.Errorf("%s: in logos.json, no %s.svg", l.Name, l.Name)
		}
		if !Has(l.Name) {
			t.Errorf("Has(%q) = false", l.Name)
		}
	}
	for name := range svgs {
		if !inManifest[name] {
			t.Errorf("%s.svg: no entry in logos.json", name)
		}
	}
}

var licenceVersion = `(2\.0|2\.5|3\.0|4\.0)`

// known is the generator's table of known licence ids (Decision 2) and what each requires.
var known = []struct {
	id                    *regexp.Regexp
	author, notice, terms bool
	unaltered             bool
}{
	{id: regexp.MustCompile(`^(CC0-1\.0|Unlicense)$`)},
	{id: regexp.MustCompile(`^CC-BY(-SA)?-` + licenceVersion + `$`), author: true},
	{id: regexp.MustCompile(`^CC-BY-ND-` + licenceVersion + `$`), author: true, unaltered: true},
	{id: regexp.MustCompile(`^(MIT|ISC|BSD-2-Clause|BSD-3-Clause)$`), author: true, notice: true},
	{id: regexp.MustCompile(`^(Apache-2\.0|MPL-2\.0)$`), author: true},
	{id: regexp.MustCompile(`^(GPL-2\.0|GPL-3\.0|LGPL-2\.1|LGPL-3\.0|AGPL-3\.0)-(only|or-later)$`), author: true},
	{id: regexp.MustCompile(`^LicenseRef-custom$`), author: true, terms: true},
}

func TestManifestLicences(t *testing.T) {
	for _, l := range Logos() {
		if strings.Contains(l.License, "-NC") {
			t.Errorf("%s: non-commercial licence %s", l.Name, l.License)
			continue
		}
		found := false
		for _, k := range known {
			if !k.id.MatchString(l.License) {
				continue
			}
			found = true
			// An upstream's own attribution wording stands in for the composed credit.
			if k.author && l.Author == "" && l.Attribution == "" {
				t.Errorf("%s (%s): no author", l.Name, l.License)
			}
			if k.notice && l.Notice == "" {
				t.Errorf("%s (%s): no notice", l.Name, l.License)
			}
			if k.terms && l.Terms == "" {
				t.Errorf("%s (%s): no terms", l.Name, l.License)
			}
			if k.unaltered && !l.Unaltered {
				t.Errorf("%s (%s): not unaltered", l.Name, l.License)
			}
		}
		if !found {
			t.Errorf("%s: unknown licence %q", l.Name, l.License)
		}
	}
}

func TestManifestRequiredFields(t *testing.T) {
	if SimpleIcons() == "" {
		t.Error("simple_icons is empty")
	}
	for _, l := range Logos() {
		if l.Name == "" || l.Title == "" || l.Source == "" || l.Added == "" {
			t.Errorf("%q: name, title, source and added are required: %+v", l.Name, l)
		}
		if l.Origin != "simple-icons" && l.Origin != "manual" {
			t.Errorf("%s: origin %q", l.Name, l.Origin)
		}
		if l.Unaltered && l.Scale != 0 {
			t.Errorf("%s: scale %v on an unaltered entry", l.Name, l.Scale)
		}
		if l.Scale < 0 || l.Scale > 1 {
			t.Errorf("%s: scale %v", l.Name, l.Scale)
		}
	}
}

// neededText is the licence text a licence id asks to accompany the logo (Decision 2): Apache-2.0
// and the GPL family; LGPL-3.0 needs the GPL-3.0 text as well.
func neededText(id string) []string {
	if id == "Apache-2.0" {
		return []string{"Apache-2.0.txt"}
	}
	for _, p := range []string{"GPL-", "LGPL-", "AGPL-"} {
		if strings.HasPrefix(id, p) {
			base := strings.TrimSuffix(strings.TrimSuffix(id, "-only"), "-or-later")
			if strings.HasPrefix(base, "LGPL-3.0") {
				return []string{base + ".txt", "GPL-3.0.txt"}
			}
			return []string{base + ".txt"}
		}
	}
	return nil
}

func TestLicenceTexts(t *testing.T) {
	needed := map[string]bool{}
	for _, l := range Logos() {
		for _, f := range neededText(l.License) {
			needed[f] = true
			if b, ok := LicenseText(f); !ok || len(b) == 0 {
				t.Errorf("%s (%s): licenses/%s missing", l.Name, l.License, f)
			}
		}
	}
	texts, err := fs.Glob(files, "licenses/*.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range texts {
		if f := strings.TrimPrefix(p, "licenses/"); !needed[f] {
			t.Errorf("licenses/%s: no logo needs it", f)
		}
	}
	for _, bad := range []string{"", "GPL-3.0", "../logos.json", "x/GPL-3.0.txt", ".hidden.txt", "MIT.txt"} {
		if _, ok := LicenseText(bad); ok {
			t.Errorf("LicenseText(%q) ok", bad)
		}
	}
}

const (
	maxSVG      = 32 << 10
	maxSVGImage = 48 << 10
)

var dataImage = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,([A-Za-z0-9+/]+={0,2})$`)

// checkSVG applies the shape rules of Decision 3 to a served file; imageAllowed is true only for an
// unaltered manual mark.
func checkSVG(b []byte, imageAllowed bool) error {
	if bytes.Contains(b, []byte("url(")) {
		return errors.New(`holds "url("`)
	}
	images := 0
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			el := tok.Name.Local
			switch el {
			case "svg", "title", "circle", "g", "path":
			case "image":
				if !imageAllowed {
					return errors.New("<image> outside an unaltered manual mark")
				}
				images++
				if err := checkImage(tok.Attr); err != nil {
					return err
				}
			default:
				return errors.New("element <" + el + ">")
			}
			for _, a := range tok.Attr {
				n := strings.ToLower(a.Name.Local)
				switch {
				case strings.HasPrefix(n, "on"):
					return errors.New("event attribute " + n)
				case n == "style":
					return errors.New("style attribute")
				case n == "href" && el != "image":
					return errors.New("href on <" + el + ">")
				}
			}
		case xml.ProcInst, xml.Directive:
			return errors.New("processing instruction or directive")
		}
	}
	if images > 1 {
		return errors.New("more than one <image>")
	}
	limit := maxSVG
	if images == 1 {
		limit = maxSVGImage
	}
	if len(b) > limit {
		return errors.New("over the size limit")
	}
	return nil
}

func checkImage(attrs []xml.Attr) error {
	href := 0
	for _, a := range attrs {
		switch a.Name.Local {
		case "width", "height", "x", "y":
		case "href":
			href++
			m := dataImage.FindStringSubmatch(a.Value)
			if m == nil {
				return errors.New("<image> href is not a base64 PNG, JPEG or WebP data URI")
			}
			raw, err := base64.StdEncoding.DecodeString(m[2])
			if err != nil {
				return err
			}
			if !rasterSignature(m[1], raw) {
				return errors.New("<image> bytes do not start with the " + m[1] + " signature")
			}
		default:
			return errors.New("<image> attribute " + a.Name.Local)
		}
	}
	if href != 1 {
		return errors.New("<image> needs exactly one href")
	}
	return nil
}

func rasterSignature(kind string, b []byte) bool {
	switch kind {
	case "png":
		return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n"))
	case "jpeg":
		return bytes.HasPrefix(b, []byte("\xff\xd8\xff"))
	case "webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	}
	return false
}

func TestServedSVGsShapeRules(t *testing.T) {
	svgs := servedSVGs(t)
	for _, l := range Logos() {
		b, ok := svgs[l.Name]
		if !ok {
			continue // TestManifestAndFilesMatch reports it
		}
		if err := checkSVG(b, l.Origin == "manual" && l.Unaltered); err != nil {
			t.Errorf("%s.svg: %v", l.Name, err)
		}
	}
}

// The check itself, on small fixtures: the embedded-image exception and what it refuses.
func TestShapeRulesFixtures(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))
	svgPayload := base64.StdEncoding.EncodeToString([]byte(`<svg onload="alert(1)"/>`))
	wrap := func(inner string) []byte {
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>X</title><circle cx="12" cy="12" r="19" fill="#fff"/><svg width="24" height="24" viewBox="0 0 24 24">` + inner + `</svg></svg>`)
	}
	image := `<image width="24" height="24" href="data:image/png;base64,` + png + `"/>`
	cases := []struct {
		name     string
		svg      []byte
		imageOK  bool
		accepted bool
	}{
		{"plain path", wrap(`<g fill="#000"><path d="M0 0h24v24z" fill-rule="evenodd"/></g>`), false, true},
		{"png in an unaltered manual mark", wrap(image), true, true},
		{"png elsewhere", wrap(image), false, false},
		{"two images", wrap(image + image), true, false},
		{"svg data uri", wrap(`<image width="24" height="24" href="data:image/svg+xml;base64,` + svgPayload + `"/>`), true, false},
		{"png claimed, other bytes", wrap(`<image href="data:image/png;base64,` + svgPayload + `"/>`), true, false},
		{"external href", wrap(`<image href="https://example.org/x.png"/>`), true, false},
		{"image with style", wrap(`<image style="x" href="data:image/png;base64,` + png + `"/>`), true, false},
		{"script", wrap(`<script>alert(1)</script>`), false, false},
		{"event attribute", wrap(`<path d="M0 0" onclick="x"/>`), false, false},
		{"style attribute", wrap(`<path d="M0 0" style="fill:red"/>`), false, false},
		{"url reference", wrap(`<path d="M0 0" fill="url(#a)"/>`), false, false},
		{"use element", wrap(`<use href="#a"/>`), false, false},
		{"too large", wrap(`<path d="M0 0` + strings.Repeat(" 1 1", maxSVG/4) + `"/>`), false, false},
	}
	for _, c := range cases {
		err := checkSVG(c.svg, c.imageOK)
		if (err == nil) != c.accepted {
			t.Errorf("%s: err = %v, want accepted %v", c.name, err, c.accepted)
		}
	}
}
