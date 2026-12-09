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

// root is GET /: My profile when the browser holds a session for it, else the sign-in page.
func (h *handler) root(w http.ResponseWriter, _ *http.Request, st *state) {
	if st.cur != nil {
		redirect(w, "/profile/")
		return
	}
	redirect(w, "/login")
}

// loginForm is GET /login. With enrol=password|totp|passkey|second-factor it is an enrolment
// link's first page (enrolment-in-sign-in design.md): the same page, posting the wish; with a
// session the name is the session's and cannot be changed. With prompt=login it is a forced
// sign-in: no remembered account; with another=1 as well, for a target that asks for the account,
// it is the account choice's "Another account", beginning with the chip "Back" to the choice. A
// target that asks shows the account choice otherwise (account-choice design.md Decision 3).
// Otherwise, with a return target and without noresume=1, it starts the resume of the browser's
// remembered sign-in when nothing speaks against it (remember-me design.md Decision 7), and shows
// its card when something does. other=1 is "Use a different account": no card and no resume. The GET changes nothing but the remembered cookie of no valid
// remembered sign-in, which it clears.
func (h *handler) loginForm(w http.ResponseWriter, r *http.Request, st *state) {
	q := r.URL.Query()
	v := &view{st: st, Return: safeReturn(q.Get("return")), Forced: q.Get("prompt") == "login"}
	v.Another = v.Forced && q.Get("another") == "1"
	v.Other = q.Get("other") == "1"
	if wish := q.Get("enrol"); auth.EnrolWish(wish) {
		v.EnrolWish = wish
		if st.cur != nil {
			v.Locked, v.Login = true, st.cur.User.Username
		}
	}
	if q.Get("return") != "" && !v.Forced && q.Get("enrol") == "" {
		// A lookup that fails shows the sign-in page, as the client band does without its client.
		asks, err := h.asks(r, v.Return)
		if err != nil {
			h.log.ErrorContext(r.Context(), "account choice not looked up", "error", err)
		}
		v.Choice = asks
	}
	if q.Get("return") != "" && q.Get("noresume") != "1" && !v.Forced && !v.Other && q.Get("enrol") == "" && st.remembered != nil && !v.Choice {
		d, err := h.auth.DecideResume(r.Context(), h.requester(r), st.cookie, v.Return, false)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if d.Next == auth.ResumeChallenge {
			redirect(w, "/login/resume?return="+url.QueryEscape(v.Return))
			return
		}
	}
	if f := h.auth.Flags(flowOf(r)); !f.Link {
		v.Remember = f.Remember
	}
	h.renderLogin(w, r, http.StatusOK, v)
}

// asks reports whether the return target ret asks for the account (account-choice design.md
// Decision 1); never without the provider.
func (h *handler) asks(r *http.Request, ret string) (bool, error) {
	if h.oidc == nil {
		return false, nil
	}
	return h.oidc.Asks(r.Context(), ret)
}

// chosen is ret with a choice mark for the user of the browser's session cookie for ret's
// application, when ret asks for the account: the answer a completed sign-in or enrolment gives
// (account-choice design.md Decision 4). Otherwise, or when that cannot be found out, ret as it
// is: the request then asks again, which is harmless.
func (h *handler) chosen(r *http.Request, cookie, ret string) string {
	asks, err := h.asks(r, ret)
	if err != nil || !asks {
		if err != nil {
			h.log.WarnContext(r.Context(), "account choice not looked up", "error", err)
		}
		return ret
	}
	app, err := h.appOf(r.Context(), ret)
	var cur *auth.Current
	if err == nil {
		cur, err = h.auth.Session(r.Context(), cookie, app)
	}
	if err != nil || cur == nil {
		if err != nil {
			h.log.WarnContext(r.Context(), "session not looked up for the account choice", "error", err)
		}
		return ret
	}
	return h.oidc.WithChoice(ret, cur.User.ID)
}

// renderLogin renders the first sign-in page (the name) with fresh passkey options: also after a
// failure, so that the passkey button keeps working. While passkeys may not sign in on their own,
// the page has no button. Outside an enrolment link and a forced sign-in it shows the remembered
// account and offers "Remember me"; with the remembered account the page is its card and "Use a
// different account" alone, which leads to the name page without the card (other=1). The account choice (v.Choice) shows the cards alone: the
// remembered account, the user of the browser's session for the target's application when that is
// another, and "Another account"; with neither account it is the sign-in page.
func (h *handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, v *view) {
	if v.EnrolWish == "" && !v.Forced && !v.Other {
		if err := h.withCard(w, r, v); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if v.Choice {
		if err := h.withSessionCard(r, v); err != nil {
			h.fail(w, r, err)
			return
		}
		if v.Card != nil || v.Session != nil {
			h.render(w, r, status, "login", v)
			return
		}
		v.Choice = false
	}
	if v.Card != nil {
		// The remembered card alone, with "Use a different account" (v.OtherLink).
		h.render(w, r, status, "login", v)
		return
	}
	if v.Another {
		asks, err := h.asks(r, v.Return)
		if err != nil {
			h.log.ErrorContext(r.Context(), "account choice not looked up", "error", err)
		}
		v.Another = asks && v.Forced
	}
	h.withPasskey(r, v)
	v.Signup = h.signupLink(r, v.Return)
	v.Box = v.EnrolWish == ""
	h.render(w, r, status, "login", v)
}

// withSessionCard adds to the account choice the card of the browser's valid session for the
// target's application, when its user is not the remembered one (account-choice design.md
// Decision 5).
func (h *handler) withSessionCard(r *http.Request, v *view) error {
	st := v.st
	if st == nil || st.cookie == "" {
		return nil
	}
	app, err := h.appOf(r.Context(), v.Return)
	if err != nil {
		return err
	}
	cur := st.cur
	if st.app != app {
		if cur, err = h.auth.Session(r.Context(), st.cookie, app); err != nil {
			return err
		}
	}
	if cur == nil || (v.Card != nil && v.Card.userID == cur.User.ID) {
		return nil
	}
	avatar, err := h.avatarURL(r.Context(), cur.User.ID)
	if err != nil {
		h.log.WarnContext(r.Context(), "avatar not looked up", "error", err)
	}
	name := cur.User.DisplayName
	if name == "" {
		name = cur.User.Username
	}
	v.Session = &cardView{userID: cur.User.ID, Username: cur.User.Username, DisplayName: name, Avatar: avatar}
	return nil
}

// renderPassword renders the password page for the name of the first page, the same page for
// every name, with the first page's passkey sign-in.
func (h *handler) renderPassword(w http.ResponseWriter, r *http.Request, status int, v *view) {
	h.withPasskey(r, v)
	f := h.auth.Flags(flowOf(r))
	v.Box = !f.Link && !v.Locked
	if r.Method != http.MethodPost {
		v.Remember = f.Remember
	}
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
		h.continueFlow(w, r, out, ret)
	}
}

// continueFlow answers a step of the sign-in flow: the session and the return target, or the flow
// cookie and its next page (the password page carrying the return target; the other pages read it
// from the flow).
func (h *handler) continueFlow(w http.ResponseWriter, r *http.Request, out auth.Outcome, ret string) {
	if out.Cookie != "" {
		clearSignIn(w)
		setCookie(w, out.Cookie)
		if out.Remember != "" {
			setRemember(w, out.Remember) // the sign-in made the browser's remembered sign-in
		}
		// A completed sign-in answers the account choice for its user (account-choice design.md
		// Decision 4).
		redirect(w, safeReturn(h.chosen(r, out.Cookie, safeReturn(ret))))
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
// browser starts again at the first page, which never resumes the remembered sign-in by itself
// there and stays forced for a forced flow (remember-me design.md Decision 7).
func (h *handler) flowEnded(w http.ResponseWriter, r *http.Request, ret string) {
	clearSignIn(w)
	f := h.auth.Flags(flowOf(r))
	redirect(w, backToLogin(safeReturn(ret), f.Forced, f.Another))
}

// signInName is the name the first page sealed; without one (none, expired) the request is
// sent back to the first page and false returned.
func (h *handler) signInName(w http.ResponseWriter, r *http.Request) (string, bool) {
	name, ok := h.auth.SignInName(flowOf(r))
	if !ok {
		f := h.auth.Flags(flowOf(r))
		redirect(w, backToLogin(safeReturn(r.FormValue("return")), f.Forced, f.Another))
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
		v := &view{st: st, Error: msgBadCredentials, Field: "password", Login: within(login, directory.MaxLogin), Return: ret,
			Remember: r.PostForm.Get("remember") != "", Forced: r.PostForm.Get("prompt") == "login"}
		v.Another = v.Forced && r.PostForm.Get("another") == "1"
		if page == "login" {
			v.Field, v.Other = "login", true
			h.renderLogin(w, r, http.StatusUnauthorized, v)
		} else {
			v.Locked = h.auth.SignInLocked(flowOf(r))
			h.renderPassword(w, r, http.StatusUnauthorized, v)
		}
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}

// logoutTarget is /logout's return target, "" for none: the application signed out of is that
// target's, My profile's without one (per-app-sign-ins design.md Decision 9).
func logoutTarget(r *http.Request) string {
	if v := r.FormValue("return"); v != "" {
		return safeReturn(v)
	}
	return ""
}

// signInAgain is the sign-in page after a sign-out for the return target ret ("" for none): it
// offers the remembered account but never resumes it (remember-me design.md Decision 7).
func signInAgain(ret string) string { return backToLogin(ret, false) }

// logoutForm is GET /logout: "Sign out of {application}?" for the browser's session for the
// return target's application; without one, the sign-in page for that target.
func (h *handler) logoutForm(w http.ResponseWriter, r *http.Request, st *state) {
	ret := logoutTarget(r)
	if st.cur == nil {
		redirect(w, signInAgain(ret))
		return
	}
	name, err := h.appName(r.Context(), st.app)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	cancel := ret
	if cancel == "" {
		cancel = "/"
	}
	v := &view{st: st, Leaving: name, Return: ret, Cancel: cancel}
	if ret != "" {
		v.Hidden = map[string]string{"return": ret}
	}
	h.render(w, r, http.StatusOK, "logout", v)
}

// logout is POST /logout: it ends the browser's session for the return target's application and
// every grant made in it, an admin session included, and lands on the sign-in page for that
// target. The browser's sessions for other applications stay; the cookie is cleared only when
// none remains.
func (h *handler) logout(w http.ResponseWriter, r *http.Request, st *state) {
	ret := logoutTarget(r)
	if st.cur == nil {
		redirect(w, signInAgain(ret))
		return
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, msgFormExpired)
		return
	}
	holds, err := h.signOut(r, st.cur.User.ID, st.cur.Session.ID, st.cookie)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !holds {
		clearCookie(w)
	}
	if st.app == directory.AdminClientID.String() {
		clearAdminCookie(w) // its admin session ended with the admin app's session (one host)
	}
	redirect(w, signInAgain(ret))
}

// forgot is POST /login/forgot, "Forgot your password?" on the password page: the code page for
// every name; a code is mailed only to a verified address.
func (h *handler) forgot(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	out, err := h.auth.Forgot(r.Context(), flowOf(r), ret, h.requester(r))
	var th *auth.ThrottledError
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, ret)
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}

// account is the old account page's address, kept for bookmarks.
func (h *handler) account(w http.ResponseWriter, _ *http.Request, _ *state) {
	redirect(w, "/profile/")
}
