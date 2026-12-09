package web

import (
	"errors"
	"net/http"
	"net/url"
	"unicode/utf8"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

const (
	msgBadCredentials = "Wrong username or password."
	msgInvalidLink    = "This link is invalid or has expired."
	msgFormExpired    = "This form has expired. Reload the page and try again."
	msgMismatch       = "The passwords don't match."
	msgWrongFactor    = "That code or passkey was not accepted."
	msgPasskeyFailed  = "This passkey could not be used to sign in."
	// The passkey sign-in's hint (passkey-signin-mfa design.md Decision 2): the one text of a
	// refused answer and of a browser that produced none (passkey.js), e.g. a security key
	// without a PIN; it names no vendor's tool.
	msgPasskeyHint = "A passkey signs in on its own only with its PIN or biometric. If your security key has no PIN, set one in your browser's or system's security key settings, or sign in with your password."
)

// within is v when it has at most max characters, otherwise empty: a page shows input back only
// when it is within the field's maximum (request-limits design Decision 7).
func within(v string, max int) string {
	if utf8.RuneCountInString(v) > max {
		return ""
	}
	return v
}

func (h *handler) root(w http.ResponseWriter, _ *http.Request, st *state) {
	if st.cur != nil {
		redirect(w, "/profile/")
		return
	}
	redirect(w, "/login")
}

// loginForm is GET /login. With enrol=password|totp|passkey|second-factor it is an enrolment
// link's first page (enrolment-in-sign-in design.md): the same page, posting the wish; with a
// session the name is the session's and cannot be changed. The GET changes nothing.
func (h *handler) loginForm(w http.ResponseWriter, r *http.Request, st *state) {
	v := &view{st: st, Return: safeReturn(r.URL.Query().Get("return"))}
	if wish := r.URL.Query().Get("enrol"); auth.EnrolWish(wish) {
		v.EnrolWish = wish
		if st.cur != nil {
			v.Locked, v.Login = true, st.cur.User.Username
		}
	}
	h.renderLogin(w, r, http.StatusOK, v)
}

// renderLogin renders the first sign-in page (the name) with fresh passkey options: also after a
// failure, so that the passkey button keeps working. While passkeys may not sign in on their own,
// the page has no button.
func (h *handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, v *view) {
	h.withPasskey(r, v)
	v.Signup = h.signupLink(r, v.Return)
	h.render(w, r, status, "login", v)
}

// renderPassword renders the password page for the name of the first page, the same page for
// every name, with the first page's passkey sign-in.
func (h *handler) renderPassword(w http.ResponseWriter, r *http.Request, status int, v *view) {
	h.withPasskey(r, v)
	h.render(w, r, status, "login-password", v)
}

// withPasskey adds the passkey sign-in and its hint to a sign-in page's view, while passkeys may
// sign in on their own; a refused passkey answer's error says the hint too.
func (h *handler) withPasskey(r *http.Request, v *view) {
	po, err := h.auth.LoginPasskeyOptions(r.Context(), v.Return)
	if err == nil {
		v.Passkey, v.PasskeyHint = &po, msgPasskeyHint
		if v.Error == msgPasskeyFailed {
			v.Error += " " + msgPasskeyHint
		}
	}
	if err != nil && !errors.Is(err, auth.ErrPasskeyOff) { // ErrPasskeyOff: not offered here
		h.log.ErrorContext(r.Context(), "passkey options", "error", err)
	}
}

// unavailable is GET /login/unavailable: a sign-in whose flow does not meet its return target's
// requirement and has nothing to offer ends here, with no session (sign-in-requirement design.md
// Decision 7). The page names the application of the return target and leads back to sign-in.
func (h *handler) unavailable(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.URL.Query().Get("return"))
	v := &view{st: st, Return: ret, Requires: "this application"}
	if q, ok := authorizeQuery(ret); ok && h.oidc != nil {
		c, ok, err := h.oidc.Identify(r.Context(), q)
		switch {
		case err != nil:
			h.log.ErrorContext(r.Context(), "client not read", "error", err)
		case ok && c.ID == directory.AdminClientID:
			v.Requires = "the administration"
		case ok:
			v.Requires = c.Name
		}
	}
	h.render(w, r, http.StatusForbidden, "unavailable", v)
}

// login is POST /login. The first page posts the name alone: it starts the sign-in flow, whose
// cookie holds the name, and the password page follows, the same for every name; an active
// account without a first factor whose address may receive sign-in codes gets "Check your email"
// instead. A name posted together with a password (a password manager filling one form, a client
// of the old form) is checked at once, as on the password page.
func (h *handler) login(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	if r.PostForm.Has("password") {
		h.checkPassword(w, r, st, r.PostFormValue("login"), "login")
		return
	}
	var out auth.Outcome
	var err error
	if wish := r.PostFormValue("enrol"); auth.EnrolWish(wish) {
		var cur *auth.Current
		if st.cur != nil {
			cur = st.cur
		}
		out, err = h.auth.StartEnrolment(r.Context(), cur, r.PostFormValue("login"), wish, ret, h.requester(r))
	} else {
		out, err = h.auth.StartSignIn(r.Context(), r.PostFormValue("login"), ret, h.requester(r))
	}
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, out, ret)
	}
}

// continueFlow answers a step of the sign-in flow: the session and the return target, or the flow
// cookie and its next page (the password page carrying the return target; the other pages read it
// from the flow).
func (h *handler) continueFlow(w http.ResponseWriter, out auth.Outcome, ret string) {
	if out.Cookie != "" {
		clearSignIn(w)
		setCookie(w, out.Cookie)
		redirect(w, safeReturn(ret))
		return
	}
	if out.Next == auth.NextUnavailable {
		clearSignIn(w)
		redirect(w, auth.NextUnavailable+"?return="+url.QueryEscape(safeReturn(ret)))
		return
	}
	setSignIn(w, out.Flow)
	if out.Next == auth.NextPassword {
		redirect(w, out.Next+"?return="+url.QueryEscape(ret))
		return
	}
	redirect(w, out.Next)
}

// flowEnded answers a step whose flow is missing, expired or void: the flow cookie goes and the
// browser starts again at the first page.
func (h *handler) flowEnded(w http.ResponseWriter, ret string) {
	clearSignIn(w)
	redirect(w, "/login?return="+url.QueryEscape(safeReturn(ret)))
}

// signInName is the name the first page sealed; without one (none, expired) the request is
// sent back to the first page and false returned.
func (h *handler) signInName(w http.ResponseWriter, r *http.Request) (string, bool) {
	name, ok := h.auth.SignInName(flowOf(r))
	if !ok {
		redirect(w, "/login?return="+url.QueryEscape(safeReturn(r.FormValue("return"))))
	}
	return name, ok
}

// passwordForm is GET /login/password: the password page for the first page's name.
func (h *handler) passwordForm(w http.ResponseWriter, r *http.Request, st *state) {
	name, ok := h.signInName(w, r)
	if !ok {
		return
	}
	h.renderPassword(w, r, http.StatusOK, &view{st: st, Login: within(name, directory.MaxLogin), Return: safeReturn(r.URL.Query().Get("return")),
		Locked: h.auth.SignInLocked(flowOf(r))})
}

// password is POST /login/password: the password for the first page's name.
func (h *handler) password(w http.ResponseWriter, r *http.Request, st *state) {
	name, ok := h.signInName(w, r)
	if !ok {
		return
	}
	h.checkPassword(w, r, st, name, "login-password")
}

// checkPassword checks the posted password for login; a wrong one renders page (the first
// page or the password page) again. Every other answer is the same from both.
func (h *handler) checkPassword(w http.ResponseWriter, r *http.Request, st *state, login, page string) {
	password, ret := r.PostFormValue("password"), safeReturn(r.PostFormValue("return"))
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	out, err := h.auth.Login(r.Context(), flowOf(r), login, password, ret, h.requester(r), prev)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrAwaitingApproval):
		h.notice(w, r, st, http.StatusForbidden, msgAwaiting)
	case errors.Is(err, auth.ErrBadCredentials):
		v := &view{st: st, Error: msgBadCredentials, Field: "password", Login: within(login, directory.MaxLogin), Return: ret}
		if page == "login" {
			v.Field = "login"
			h.renderLogin(w, r, http.StatusUnauthorized, v)
		} else {
			v.Locked = h.auth.SignInLocked(flowOf(r))
			h.renderPassword(w, r, http.StatusUnauthorized, v)
		}
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, out, ret)
	}
}

func (h *handler) logoutForm(w http.ResponseWriter, r *http.Request, st *state) {
	if st.cur == nil {
		redirect(w, "/login")
		return
	}
	h.render(w, r, http.StatusOK, "logout", &view{st: st})
}

// signedIn checks a post that acts on the session: without a session it redirects to the
// sign-in page, without the session's form token it refuses with 403.
func (h *handler) signedIn(w http.ResponseWriter, r *http.Request, st *state) bool {
	if st.cur == nil {
		redirect(w, "/login")
		return false
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, msgFormExpired)
		return false
	}
	return true
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request, st *state) {
	if !h.signedIn(w, r, st) {
		return
	}
	if err := h.auth.Logout(r.Context(), st.cur.Session.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	clearCookie(w)
	clearAdminCookie(w) // its admin session ended with the idp session (one host)
	redirect(w, "/login")
}

// forgot is POST /login/forgot, "Forgot your password?" on the password page: the code page for
// every name; a code is mailed only to a verified address.
func (h *handler) forgot(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	out, err := h.auth.Forgot(r.Context(), flowOf(r), ret, h.requester(r))
	var th *auth.ThrottledError
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, ret)
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, out, ret)
	}
}

// account is the old account page's address, kept for bookmarks.
func (h *handler) account(w http.ResponseWriter, _ *http.Request, _ *state) {
	redirect(w, "/profile/")
}
