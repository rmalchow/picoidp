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
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

const (
	msgBadAuthorize  = "This sign-in link is invalid."
	msgReturnTooLong = "This sign-in link is too long. Go back to the application and start again."
	msgBadLogout     = "This sign-out link is invalid."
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
	switch res.Outcome {
	case oidc.Invalid:
		h.notice(w, r, st, http.StatusBadRequest, msgBadAuthorize)
	case oidc.SignIn:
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
		v := &view{st: st, Return: res.URL,
			Notice: res.ClientName + " requires two-step sign-in. " + secondFactorWays(req),
			Link:   enrolLink(auth.EnrolSecondFactor, res.URL), LinkText: "Set up two-step sign-in"}
		if res.Passkey {
			v.Notice, v.Link, v.LinkText = res.ClientName+" requires a passkey. Add one.", enrolLink(auth.EnrolPasskey, res.URL), "Add a passkey"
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
		h.render(w, r, http.StatusForbidden, "notice", &view{st: st, Return: res.URL,
			Notice: "You have no access to " + res.ClientName + ". If you are signed in with the wrong account, sign out and try again.",
			Link:   "/logout?return=" + url.QueryEscape(res.URL), LinkText: "Sign out"})
	default:
		w.Header().Set("Location", res.URL)
		w.WriteHeader(http.StatusSeeOther)
	}
}

// secondFactorWays says what the requirement's methods offer a user holding none of them, as a
// sentence: what to add, and the mail code where its fallback applies.
func secondFactorWays(req directory.Requirement) string {
	var add []string
	if req.Has(directory.MethodTOTP) {
		add = append(add, "an authenticator app")
	}
	if req.Has(directory.MethodPasskey) {
		add = append(add, "a passkey")
	}
	out := ""
	if len(add) > 0 {
		out = "Add " + strings.Join(add, " or ")
	}
	if req.MailFallback {
		if out == "" {
			return "Use a code by mail."
		}
		out += ", or use a code by mail"
	}
	if out == "" {
		return ""
	}
	return out + "."
}

// enrolLink is the enrolment link adding wish and returning to ret.
func enrolLink(wish, ret string) string {
	return "/login?enrol=" + wish + "&return=" + url.QueryEscape(ret)
}

// rpLogout is GET and POST /oauth2/logout, RP-initiated logout (design.md Decision 14,
// per-app-sign-ins design.md Decision 9): it names one session of the browser, by the hint's
// audience and sid or else by client_id, and asks before it ends that session and its grants.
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
		h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: msgBadLogout, client: new(string)})
		return
	}
	// 1. Which client, and which session?
	sid := ""
	if hint != "" {
		aud, hsid, err := h.oidc.LogoutHint(r.Context(), hint)
		if errors.Is(err, oidc.ErrInvalidToken) || (err == nil && clientID != "" && clientID != aud) {
			// Nothing verified names the client: the default theme.
			h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: msgBadLogout, client: new(string)})
			return
		} else if err != nil {
			h.fail(w, r, err)
			return
		}
		clientID, sid = aud, hsid
	}
	themed := &clientID // the verified audience, else the given client_id
	// 2. Where to go after?
	target, back := "/login", "/profile/"
	if after != "" {
		c, err := h.dir.ClientBySlug(r.Context(), clientID)
		if errors.Is(err, directory.ErrNotFound) || (err == nil && !slices.Contains(c.PostLogoutURIs, after)) {
			h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: msgBadLogout, client: themed})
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
		h.render(w, r, http.StatusOK, "logout", &view{st: st, Action: "/oauth2/logout", Hidden: hidden, client: themed, Leaving: c.Name})
		return
	}
	if r.PostFormValue("cancel") != "" {
		// Nothing ends: back to the application, or to My profile.
		redirect(w, back)
		return
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, msgFormExpired)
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
