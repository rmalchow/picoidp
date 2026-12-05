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
	msgBadAuthorize = "This sign-in link is invalid."
	msgBadLogout    = "This sign-out link is invalid."
)

// authorize is GET /oauth2/authorize: every protocol decision is oidc's (design.md Decision 6).
func (h *handler) authorize(w http.ResponseWriter, r *http.Request, st *state) {
	var sess *auth.Session
	if st.cur != nil {
		sess = &st.cur.Session
	}
	res, err := h.oidc.Authorize(r.Context(), r.URL.Query(), sess)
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
		v := &view{st: st,
			Notice: res.ClientName + " requires two-step sign-in. Set up an authenticator app or a passkey in your profile.",
			Link:   "/profile/security", LinkText: "Set up two-step sign-in"}
		if res.Passkey {
			v.Notice, v.LinkText = res.ClientName+" requires a passkey. Add a passkey in your profile.", "Add a passkey"
		}
		h.render(w, r, http.StatusForbidden, "notice", v)
	case oidc.Denied:
		h.render(w, r, http.StatusForbidden, "notice", &view{st: st,
			Notice: "You have no access to " + res.ClientName + ". If you are signed in with the wrong account, sign out and try again.",
			Link:   "/logout", LinkText: "Sign out"})
	default:
		w.Header().Set("Location", res.URL)
		w.WriteHeader(http.StatusSeeOther)
	}
}

// rpLogout is GET and POST /oauth2/logout, RP-initiated logout (design.md Decision 14).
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
	// 1. Which client?
	hintSID := ""
	if hint != "" {
		aud, sid, err := h.oidc.LogoutHint(r.Context(), hint)
		if errors.Is(err, oidc.ErrInvalidToken) || (err == nil && clientID != "" && clientID != aud) {
			// Nothing verified names the client: the default theme.
			h.render(w, r, http.StatusBadRequest, "notice", &view{st: st, Notice: msgBadLogout, client: new(string)})
			return
		} else if err != nil {
			h.fail(w, r, err)
			return
		}
		clientID, hintSID = aud, sid
	}
	themed := &clientID // the verified audience, else the given client_id
	// 2. Where to go after?
	target := "/login"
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
	}
	// 3. Confirm or not?
	if st.cur == nil {
		redirect(w, target)
		return
	}
	if r.Method == http.MethodPost {
		if !h.signedIn(w, r, st) {
			return
		}
	} else if hintSID == "" || hintSID != st.cur.Session.ID.String() {
		hidden := map[string]string{}
		for k, v := range map[string]string{"id_token_hint": hint, "client_id": clientID, "post_logout_redirect_uri": after, "state": state} {
			if v != "" {
				hidden[k] = v
			}
		}
		h.render(w, r, http.StatusOK, "logout", &view{st: st, Action: "/oauth2/logout", Hidden: hidden, client: themed})
		return
	}
	// 4. End: the session and every sign-in made in it.
	if err := h.oidc.EndSessionGrants(r.Context(), st.cur.Session.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.auth.Logout(r.Context(), st.cur.Session.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	clearCookie(w)
	// 5. Redirect.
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

// writeApplications writes the user's applications, each with its client theme's own logo as a
// host-relative versioned URL when it has one (app-navigation design Decision 3); fail answers
// an error with the calling API's table.
func (h *handler) writeApplications(w http.ResponseWriter, r *http.Request, userID uuid.UUID,
	fail func(http.ResponseWriter, *http.Request, error)) {
	apps, err := h.oidc.Applications(r.Context(), userID)
	if err != nil {
		fail(w, r, err)
		return
	}
	for i := range apps {
		_, digest, err := h.dir.ThemeImageDigest(r.Context(), apps[i].ID, "logo")
		if errors.Is(err, directory.ErrNotFound) {
			continue
		} else if err != nil {
			fail(w, r, err)
			return
		}
		apps[i].LogoURL = "/theme/" + themeKey(apps[i].ID) + "/logo?v=" + version(digest)
	}
	writeJSON(w, http.StatusOK, apps)
}
