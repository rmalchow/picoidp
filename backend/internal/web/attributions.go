package web

import (
	"net/http"
	"net/url"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/applogos"
	"gitlab.rand0m.me/share/idp/backend/internal/notices"
)

// attributionsView is the data of /attributions (third-party-notices design.md Decisions 7, 8, 10):
// the same for every visitor, built from the logo manifest, the Go notices and the apps this host
// serves.
type attributionsView struct {
	Logos       []logoCredit
	SimpleIcons string
	Fonts       []fontCredit // the fonts of static/fonts, each with its OFL text
	Icons       string       // the ISC text of Lucide, whose plug the sign-in pages draw
	Apps        []appList
	Modules     []notices.Module
}

// appList is a web app's package licence list, linked when the app is built and served here.
type appList struct{ Name, URL string }

// logoCredit is one row of the logo table.
type logoCredit struct {
	applogos.Logo
	LicenseLabel string // the id, or "Own terms"
	LicenseURL   string
	Custom       bool
	Credit       string // "<title> logo by <author>, from"; empty for public-domain marks
	From         string // the upstream (or source) the credit names, linked
	FromHost     string
	Via          string // "Simple Icons <version>" for simple-icons entries
	Change       string // the fixed change note of the entry's kind
	SameLicence  bool   // "This rendering is licensed <licence>" (ShareAlike, GPL family)
	OwnSource    bool   // GPL family, MPL-2.0: the logo file is its own source
	TextURL      string // the licence text the binary carries (Apache-2.0, GPL family)
}

func isGPLFamily(id string) bool {
	for _, p := range []string{"GPL-", "LGPL-", "AGPL-"} {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

// licenceURL is where a licence id is read: Creative Commons' deeds, else SPDX's page.
func licenceURL(id string) string {
	if id == "CC0-1.0" {
		return "https://creativecommons.org/publicdomain/zero/1.0/"
	}
	if rest, ok := strings.CutPrefix(id, "CC-"); ok {
		i := strings.LastIndex(rest, "-")
		return "https://creativecommons.org/licenses/" + strings.ToLower(rest[:i]) + "/" + rest[i+1:] + "/"
	}
	return "https://spdx.org/licenses/" + id + ".html"
}

// licenceText is the file under /attributions/licenses/ a licence asks to accompany the logo, "" for none.
func licenceText(id string) string {
	switch {
	case id == "Apache-2.0":
		return "Apache-2.0.txt"
	case isGPLFamily(id):
		return strings.TrimSuffix(strings.TrimSuffix(id, "-only"), "-or-later") + ".txt"
	}
	return ""
}

func credit(l applogos.Logo, simpleIcons string) logoCredit {
	c := logoCredit{Logo: l, LicenseLabel: l.License, LicenseURL: licenceURL(l.License)}
	if l.License == "LicenseRef-custom" {
		c.Custom, c.LicenseLabel, c.LicenseURL = true, "Own terms", l.Terms
	}
	if l.License == "CC0-1.0" || l.License == "Unlicense" {
		return c
	}
	gpl := isGPLFamily(l.License)
	c.SameLicence = gpl || strings.HasPrefix(l.License, "CC-BY-SA-")
	c.OwnSource = gpl || l.License == "MPL-2.0"
	if t := licenceText(l.License); t != "" {
		c.TextURL = "/attributions/licenses/" + t
	}
	if l.Attribution != "" {
		return c // the upstream's own wording replaces the composed credit
	}
	c.Credit = l.Title + " logo by " + l.Author
	c.From = l.Source
	if l.Origin == "simple-icons" {
		c.Via = "Simple Icons " + simpleIcons
		if l.Upstream != "" {
			c.From = l.Upstream
		}
	}
	if u, err := url.Parse(c.From); err == nil && u.Host != "" {
		c.FromHost = u.Host
	}
	switch {
	case l.Unaltered:
		c.Change = "Shown unaltered on a white disc, as its terms require."
	case l.Origin == "manual":
		c.Change = "Changed: redrawn as plain shapes on a white disc"
	default:
		c.Change = "Changed: drawn in a single colour on a white disc"
	}
	if !l.Unaltered {
		if l.Scale != 0 && l.Scale != 1 {
			c.Change += ", drawn smaller"
		}
		c.Change += "."
		if gpl {
			c.Change = strings.Replace(c.Change, "Changed:", "Changed "+l.Added+":", 1)
		}
	}
	return c
}

// attributionsPage serves GET /attributions on one host: apps are the app lists this host links.
func (h *handler) attributionsPage(apps []appList) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := &attributionsView{SimpleIcons: applogos.SimpleIcons(), Fonts: fontCredits, Icons: iconLicence, Apps: apps, Modules: notices.Modules()}
		for _, l := range applogos.Logos() {
			v.Logos = append(v.Logos, credit(l, v.SimpleIcons))
		}
		// The same page for every visitor: no session looked up, so no account menu.
		h.render(w, r, http.StatusOK, "attributions", &view{Attributions: v})
	}
}

// plainText serves a licence text: text/plain, revalidated.
func plainText(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}

// mountAttributions adds /attributions and its licence files (Decision 8), through plain: the page
// is the same for everyone and never reads the session cookie.
func (h *handler) mountAttributions(mux *http.ServeMux, apps []appList) {
	mux.Handle("GET /attributions", h.plain(h.attributionsPage(apps)))
	mux.HandleFunc("GET /attributions/go-modules.txt", func(w http.ResponseWriter, _ *http.Request) {
		plainText(w, notices.Text())
	})
	mux.HandleFunc("GET /attributions/licenses/{file}", func(w http.ResponseWriter, r *http.Request) {
		b, ok := applogos.LicenseText(r.PathValue("file"))
		if !ok {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		plainText(w, b)
	})
}
