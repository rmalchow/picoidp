package web

import (
	"net/http"

	"gitlab.rand0m.me/share/idp/backend/internal/notices"
)

// attributionsView is the data of /attributions (third-party-notices design.md Decisions 7, 8, 10):
// the same for every visitor, built from the Go notices and the apps this host serves.
type attributionsView struct {
	SimpleIcons string       // the Simple Icons release of the footer's GitHub mark
	Fonts       []fontCredit // the fonts of static/fonts, each with its OFL text
	Icons       string       // the ISC text of Lucide, whose plug the sign-in pages draw
	Apps        []appList
	Modules     []notices.Module
}

// appList is a web app's package licence list, linked when the app is built and served here, and
// for the admin app the credits of its application logo catalogue (logo-catalogue-frontend design
// Decision 5).
type appList struct{ Name, URL, LogoCredits string }

// simpleIcons is the Simple Icons release the web apps' footer takes its GitHub mark from.
const simpleIcons = "16.39.0"

// attributionsPage serves GET /attributions on one host: apps are the app lists this host links.
func (h *handler) attributionsPage(apps []appList) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := &attributionsView{SimpleIcons: simpleIcons, Fonts: fontCredits, Icons: iconLicence, Apps: apps, Modules: notices.Modules()}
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

// mountAttributions adds /attributions and the Go licence texts (Decision 8), through plain: the page
// is the same for everyone and never reads the session cookie.
func (h *handler) mountAttributions(mux *http.ServeMux, apps []appList) {
	mux.Handle("GET /attributions", h.plain(h.attributionsPage(apps)))
	mux.HandleFunc("GET /attributions/go-modules.txt", func(w http.ResponseWriter, _ *http.Request) {
		plainText(w, notices.Text())
	})
}
