package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// authorize is GET /oauth2/authorize: every protocol decision is oidc's (design.md Decision 6). It
// judges only the browser's session for the request's client (per-app-sign-ins design.md
// Decision 5), which the pages it renders show in their top bar.
func (h *handler) authorize(w http.ResponseWriter, r *http.Request, st *state) {
	sessionFor := func(app string) (*auth.Session, error) {
		cur, err := h.auth.Session(r.Context(), st.cookie, app)
		if err != nil {
			return nil, err
		}
		st.app, st.cur, st.ret = app, cur, r.URL.RequestURI()
		if cur == nil {
			return nil, nil
		}
		return &cur.Session, nil
	}
	res, err := h.oidc.Authorize(r.Context(), r.URL.Query(), sessionFor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.answerAuthorization(w, r, st, res)
}

// authorizePost is POST /oauth2/authorize (OIDC Core 3.1.2.1): a 303 to the GET carrying the
// body's parameters, which decides as any GET (oidc-conformance design.md Decision 3). The POST
// comes from the application's site: it is mounted outside CrossOriginProtection, and its
// SameSite=Lax session cookie is not sent with it, but is with the GET the browser then makes.
func (h *handler) authorizePost(w http.ResponseWriter, r *http.Request, _ *state) {
	redirect(w, "/oauth2/authorize?"+r.PostForm.Encode())
}

// consent is POST /oauth2/consent, the consent page's form (client-consent design.md Decision 8):
// oidc judges it, given whether its form token matches the browser token, and its answer is rendered
// as the authorization endpoint renders one. Pages answering it belong to the sealed request's client:
// st.ret is that request, its mark included, for the band, the theme and the top bar.
func (h *handler) consent(w http.ResponseWriter, r *http.Request, st *state) {
	sessionFor := func(app string) (*auth.Session, error) {
		cur, err := h.auth.Session(r.Context(), st.cookie, app)
		if err != nil {
			return nil, err
		}
		st.app, st.cur = app, cur
		if cur == nil {
			return nil, nil
		}
		return &cur.Session, nil
	}
	res, err := h.oidc.Answer(r.Context(), r.PostForm.Get("request"), csrfOK(r, st.cookie), sessionFor, r.PostForm.Get("answer"))
	st.ret = res.Request
	switch {
	case errors.Is(err, oidc.ErrConsentForm):
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.answerAuthorization(w, r, st, res)
	}
}

// consentView is what the consent page shows: the client's name, one row per effective scope but
// openid, and the sealed form value.
type consentView struct {
	Client string
	Rows   []consentRow
	Form   string
}

// consentRow is one row of the consent page: its scope (for the icon), its words, and what assistive
// technology reads.
type consentRow struct {
	Scope       string
	Word, Label i18n.Key
}

// consentRows are the rows of the consent page, in the order of the scopes (oidc's), openid without one.
var consentRows = map[string]consentRow{
	"profile":        {"profile", i18n.ScopeProfile, i18n.ScopeProfileLabel},
	"email":          {"email", i18n.ScopeEmail, i18n.ScopeEmail},
	"groups":         {"groups", i18n.ScopeGroups, i18n.ScopeGroups},
	"offline_access": {"offline_access", i18n.ScopeOffline, i18n.ScopeOfflineLabel},
}

// answerAuthorization renders the answer to an authorization request: of GET /oauth2/authorize, or
// of the consent form's post on the request it carries.
func (h *handler) answerAuthorization(w http.ResponseWriter, r *http.Request, st *state, res oidc.Result) {
	switch res.Outcome {
	case oidc.Invalid:
		h.notice(w, r, st, http.StatusBadRequest, i18n.MsgBadAuthorize)
	case oidc.SignIn:
		if res.Forced {
			// No card and no resume: the user proves a factor now (remember-me design.md Decision 12).
			redirect(w, "/login?prompt=login&return="+url.QueryEscape(res.URL))
			return
		}
		redirect(w, "/login?return="+url.QueryEscape(res.URL))
	case oidc.StepUp:
		redirect(w, "/login/mfa?return="+url.QueryEscape(res.URL))
	case oidc.SecondFactorNeeded:
		// The way on is an enrolment link back to the request (enrolment-in-sign-in design.md).
		req, err := h.requirementOf(r.Context(), res.URL)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		// What to add is the next page's choice, not a sentence here (sign-in-pages-situation).
		v := &view{st: st, Return: res.URL,
			Notice: i18n.M(i18n.MsgRequiresTwoStep, "app", res.ClientName),
			Link:   enrolLink(auth.EnrolSecondFactor, res.URL), LinkText: i18n.LinkSetUpTwoStep}
		if res.Passkey {
			v.Notice, v.Link, v.LinkText = i18n.M(i18n.MsgRequiresPasskey, "app", res.ClientName), enrolLink(auth.EnrolPasskey, res.URL), i18n.LinkAddPasskey
			if req.MailFallback {
				// The chooser: a passkey, and "Email me a code instead" for a user holding nothing
				// that counts, as a fresh sign-in would offer.
				v.Link = enrolLink(auth.EnrolSecondFactor, res.URL)
			}
		}
		h.render(w, r, http.StatusForbidden, "notice", v)
	case oidc.Proof:
		// The admin entry needs a fresh proof: "Confirm it's you", back to the request.
		redirect(w, enrolLink(auth.EnrolProof, res.URL))
	case oidc.Denied:
		// Signing out of this client only, back to its sign-in page, where another account can be used.
		// The page shows the account refused instead of telling (sign-in-pages-situation design.md Decision 6).
		h.render(w, r, http.StatusForbidden, "notice", &view{st: st, Return: res.URL, Denied: true,
			Notice: i18n.M(i18n.MsgNoAccess, "app", res.ClientName),
			Link:   "/logout?return=" + url.QueryEscape(res.URL), LinkText: i18n.LinkSignOut})
	case oidc.Consent:
		cv := &consentView{Client: res.ClientName, Form: res.Form}
		for _, sc := range res.Scopes {
			if row, ok := consentRows[sc]; ok {
				cv.Rows = append(cv.Rows, row)
			}
		}
		h.render(w, r, http.StatusOK, "consent", &view{st: st, Consent: cv})
	default: // Redirect, and Retry: back to the request a stale consent form carries
		w.Header().Set("Location", res.URL)
		w.WriteHeader(http.StatusSeeOther)
	}
}

// enrolLink is the enrolment link adding wish and returning to ret.
func enrolLink(wish, ret string) string {
	return "/login?enrol=" + wish + "&return=" + url.QueryEscape(ret)
}

// signedOut is the signed-out page: the sign-in page saying so, never resuming the remembered
// sign-in (oidc-conformance design.md Decision 5).
const signedOut = "/login?noresume=1&signedout=1"

// rpLogout is GET and POST /oauth2/logout, RP-initiated logout (design.md Decision 14,
// per-app-sign-ins design.md Decision 9): it names one session of the browser, by the hint's
// audience and sid or else by client_id, and asks before it ends that session and its grants.
// Naming neither, it names every session of the browser (oidc-conformance design.md Decision 5).
func (h *handler) rpLogout(w http.ResponseWriter, r *http.Request, st *state) {
	get := func(k string) string {
		if r.Method == http.MethodPost {
			return r.PostFormValue(k)
		}
		return r.URL.Query().Get(k)
	}
	hint, clientID, after, state := get("id_token_hint"), get("client_id"), get("post_logout_redirect_uri"), get("state")
	if len(clientID) > directory.MaxSlug || len(after) > directory.MaxURILen || len(state) > oidc.MaxState {
		// Longer than any registered value can be: refused before anything is checked or looked
		// up, and never written back into the confirmation form (request-limits Decision 7).
		h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: i18n.MsgBadLogout, client: new(string)})
		return
	}
	// 1. Which client, and which session?
	sid := ""
	if hint != "" {
		aud, hsid, err := h.oidc.LogoutHint(r.Context(), hint)
		if errors.Is(err, oidc.ErrInvalidToken) || (err == nil && clientID != "" && clientID != aud) {
			// Nothing verified names the client: the default theme.
			h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: i18n.MsgBadLogout, client: new(string)})
			return
		} else if err != nil {
			h.fail(w, r, err)
			return
		}
		clientID, sid = aud, hsid
	}
	themed := &clientID // the verified audience, else the given client_id
	// 2. Where to go after?
	// The sign-in page after a sign-out offers the remembered account but never resumes it.
	target, back := signedOut, "/profile/"
	if after != "" {
		c, err := h.dir.ClientBySlug(r.Context(), clientID)
		if errors.Is(err, directory.ErrNotFound) || (err == nil && !slices.Contains(c.PostLogoutURIs, after)) {
			h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: i18n.MsgBadLogout, client: themed})
			return
		} else if err != nil {
			h.fail(w, r, err)
			return
		}
		target = after
		if state != "" {
			sep := "?"
			if strings.Contains(after, "?") {
				sep = "&"
			}
			target += sep + url.Values{"state": {state}}.Encode()
		}
		back = target
	}
	if clientID == "" {
		h.rpLogoutAll(w, r, st, target, back, state, get("ui_locales"))
		return
	}
	// 3. The session named: the browser's session for the client, and with a hint only the one
	// whose id is the hint's sid. Naming none the browser holds, nothing ends and nothing is asked.
	var c directory.Client
	if clientID != "" {
		var err error
		c, err = h.oidc.Client(r.Context(), clientID)
		if err != nil && !errors.Is(err, directory.ErrNotFound) {
			h.fail(w, r, err)
			return
		}
		if err == nil {
			cur, err := h.auth.Session(r.Context(), st.cookie, c.ID.String())
			if err != nil {
				h.fail(w, r, err)
				return
			}
			if cur != nil && (hint == "" || cur.Session.ID.String() == sid) {
				st.app, st.cur = c.ID.String(), cur
				st.ret = "/oauth2/authorize?" + url.Values{"client_id": {c.Slug}}.Encode()
			}
		}
	}
	if st.cur == nil {
		redirect(w, target)
		return
	}
	// 4. Ask, always (rp-logout-asks): sign out of this application, or cancel.
	if r.Method != http.MethodPost {
		hidden := map[string]string{}
		for k, v := range map[string]string{"id_token_hint": hint, "client_id": clientID, "post_logout_redirect_uri": after, "state": state} {
			if v != "" {
				hidden[k] = v
			}
		}
		// The confirmation keeps the language hint, reduced to the language it matched
		// (i18n-sign-in design.md Decision 8).
		if l, ok := i18n.MatchEach(get("ui_locales")); ok {
			hidden["ui_locales"] = l
		}
		h.render(w, r, http.StatusOK, "logout", &view{st: st, Action: "/oauth2/logout", Hidden: hidden, client: themed, Leaving: i18n.Plain(c.Name)})
		return
	}
	if r.PostFormValue("cancel") != "" {
		// Nothing ends: back to the application, or to My profile.
		redirect(w, back)
		return
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
		return
	}
	// 5. End: the session and every sign-in made in it; the browser's other sessions stay.
	holds, err := h.signOut(r, st.cur.User.ID, st.cur.Session.ID, st.cookie)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !holds {
		clearCookie(w)
	}
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusSeeOther)
}

// rpLogoutAll is RP-initiated logout naming no client: "Sign out of PicoIDP?" (the theme's
// wordmark), then every session of the browser ends with its grants, as each would by itself; a
// browser holding none goes to target at once (oidc-conformance design.md Decision 5).
func (h *handler) rpLogoutAll(w http.ResponseWriter, r *http.Request, st *state, target, back, state, locales string) {
	sessions, err := h.auth.BrowserSessions(r.Context(), st.cookie)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if len(sessions) == 0 {
		redirect(w, target)
		return
	}
	if r.Method != http.MethodPost {
		hidden := map[string]string{}
		if state != "" {
			hidden["state"] = state
		}
		if l, ok := i18n.MatchEach(locales); ok {
			hidden["ui_locales"] = l
		}
		// No Leaving: the heading names the theme's wordmark.
		h.render(w, r, http.StatusOK, "logout", &view{st: st, Action: "/oauth2/logout", Hidden: hidden,
			Notice: i18n.MsgSignOutAll, client: new(string)})
		return
	}
	if r.PostFormValue("cancel") != "" {
		redirect(w, back)
		return
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
		return
	}
	holds, admin := true, false
	for _, sess := range sessions {
		if holds, err = h.signOut(r, sess.UserID, sess.ID, st.cookie); err != nil {
			h.fail(w, r, err)
			return
		}
		admin = admin || sess.App == directory.AdminClientID.String()
	}
	if !holds {
		clearCookie(w)
	}
	if admin {
		clearAdminCookie(w) // its admin session ended with the admin app's session (one host)
	}
	redirect(w, target)
}

// applications is GET /api/me/applications: the clients with a launch URL the gate admits the
// caller to (design.md Decision 16).
func (h *handler) applications(w http.ResponseWriter, r *http.Request, m me) {
	h.writeApplications(w, r, m.cur.User.ID, h.apiFail)
}

// adminApplications is GET /api/applications: the caller's My apps list over the admin API
// (app-navigation design Decision 1).
func (h *handler) adminApplications(w http.ResponseWriter, r *http.Request, a adm) {
	h.writeApplications(w, r, a.user.ID, h.adminFail)
}

// writeApplications writes the user's applications, each with its client logo's host-relative URL
// when it has one (client-logos design.md Decision 6); fail answers an error with the calling
// API's table.
func (h *handler) writeApplications(w http.ResponseWriter, r *http.Request, userID uuid.UUID,
	fail func(http.ResponseWriter, *http.Request, error)) {
	apps, err := h.oidc.Applications(r.Context(), userID)
	if err != nil {
		fail(w, r, err)
		return
	}
	for i := range apps {
		if u := clientLogoURL(apps[i].ID, apps[i].Logo); u != nil {
			apps[i].LogoURL = *u
		}
	}
	writeJSON(w, http.StatusOK, apps)
}
