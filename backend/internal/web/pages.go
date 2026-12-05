package web

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

const (
	msgBadCredentials = "Wrong username or password."
	msgForgotSent     = "If the account exists, an email is on its way."
	msgInvalidLink    = "This link is invalid or has expired."
	msgPasswordSet    = "Your password has been set. Sign in with it."
	msgFormExpired    = "This form has expired. Reload the page and try again."
	msgMismatch       = "The two new passwords differ."
	msgWrongFactor    = "That code or passkey was not accepted."
	msgPasskeyFailed  = "This passkey could not be used to sign in."
	// After requirer(ret) (passkey-signin-mfa design.md Decisions 2 and 4): the passkey sign-in's
	// hint where ret demands a second factor, and the notices for a session that falls short. The
	// hint is the one text of a refused answer and of a browser that produced none (passkey.js),
	// e.g. a security key without a PIN asked for user verification; msgSetPIN says what to do
	// about such a key, naming no vendor's tool.
	msgSetPIN         = " If your security key has no PIN, set one in your browser's or system's security key settings, or sign in with your password."
	msgPasskeyTwoStep = " requires two-step sign-in: use a passkey with its PIN or biometric." + msgSetPIN
	msgShortUV        = " requires two-step sign-in, and you signed in with a passkey without its PIN or biometric. Sign in again with your passkey and its PIN or biometric." + msgSetPIN
	msgShortAlone     = " does not accept a sign-in with this passkey alone. Sign in again."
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

func (h *handler) loginForm(w http.ResponseWriter, r *http.Request, st *state) {
	v := &view{st: st, Return: safeReturn(r.URL.Query().Get("return"))}
	if r.URL.Query().Has("reset") {
		v.Notice = msgPasswordSet
	} else {
		n, err := h.shortfall(r.Context(), st.cur, v.Return)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		v.Notice = n
	}
	h.renderLogin(w, r, http.StatusOK, v)
}

// renderLogin renders the sign-in page with fresh passkey options: also after a failure, so that
// the passkey button keeps working. Where the passkey uses that govern the return target let no
// kind of passkey sign in, the page has no button. Where the return target demands a second
// factor, the passkey form carries the hint, and a refused passkey answer's error says it too:
// one text per return target, never depending on the answer (passkey-signin-mfa design.md
// Decision 2).
func (h *handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, v *view) {
	d, err := h.passkeyDemand(r.Context(), v.Return)
	if err == nil {
		var po auth.PasskeyOptions
		if po, err = h.auth.LoginPasskeyOptions(d); err == nil {
			v.Passkey = &po
		}
		if d.TwoFactors() {
			v.PasskeyHint = requirer(v.Return) + msgPasskeyTwoStep
			if v.Error == msgPasskeyFailed {
				v.Error += " " + v.PasskeyHint
			}
		}
	}
	if err != nil && !errors.Is(err, auth.ErrPasskeyOff) { // ErrPasskeyOff: not offered here
		h.log.ErrorContext(r.Context(), "passkey options", "error", err)
	}
	v.Signup = h.signupLink(r, v.Return)
	h.render(w, r, status, "login", v)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request, st *state) {
	login, password, ret := r.PostFormValue("login"), r.PostFormValue("password"), safeReturn(r.PostFormValue("return"))
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	passkeyOnly := func(ctx context.Context) (directory.SignInPolicy, bool, error) {
		pol, governed, err := h.returnPolicy(ctx, ret)
		return pol, governed && pol.RequirePasskey, err
	}
	out, err := h.auth.Login(r.Context(), login, password, ret, h.requester(r), prev, passkeyOnly)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrAwaitingApproval):
		h.notice(w, r, st, http.StatusForbidden, msgAwaiting)
	case errors.Is(err, auth.ErrBadCredentials):
		h.renderLogin(w, r, http.StatusUnauthorized, &view{st: st, Error: msgBadCredentials, Login: within(login, directory.MaxLogin), Return: ret})
	case err != nil:
		h.fail(w, r, err)
	case out.Pending != "":
		setPending(w, out.Pending)
		redirect(w, "/login/mfa")
	case out.Verify != "":
		startVerify(w, out.Verify)
	default:
		setCookie(w, out.Cookie)
		redirect(w, ret)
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
	redirect(w, "/login")
}

func (h *handler) forgotForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.render(w, r, http.StatusOK, "forgot", &view{st: st})
}

func (h *handler) forgot(w http.ResponseWriter, r *http.Request, st *state) {
	err := h.auth.RequestReset(r.Context(), r.PostFormValue("login"), h.requester(r))
	var th *auth.ThrottledError
	if errors.As(err, &th) {
		h.throttled(w, r, st, th.RetryAfter)
		return
	}
	h.notice(w, r, st, http.StatusOK, msgForgotSent)
}

func (h *handler) invalidLink(w http.ResponseWriter, r *http.Request, st *state) {
	h.render(w, r, http.StatusOK, "notice", &view{st: st, Notice: msgInvalidLink, Link: "/password/forgot", LinkText: "Request a new link"})
}

func (h *handler) resetForm(w http.ResponseWriter, r *http.Request, st *state) {
	token := r.URL.Query().Get("token")
	if !h.auth.ValidResetToken(r.Context(), token) {
		h.invalidLink(w, r, st)
		return
	}
	h.render(w, r, http.StatusOK, "reset", &view{st: st, Token: token})
}

func (h *handler) reset(w http.ResponseWriter, r *http.Request, st *state) {
	token, pw := r.PostFormValue("token"), r.PostFormValue("new")
	if len(token) > auth.MaxLinkToken { // invalid whatever the passwords, and never written back
		h.invalidLink(w, r, st)
		return
	}
	if pw != r.PostFormValue("repeat") {
		h.render(w, r, http.StatusBadRequest, "reset", &view{st: st, Token: token, Error: msgMismatch})
		return
	}
	err := h.auth.ResetPassword(r.Context(), token, pw)
	var pe *auth.PasswordError
	switch {
	case errors.As(err, &pe):
		h.render(w, r, http.StatusBadRequest, "reset", &view{st: st, Token: token, Error: pe.Reason})
	case errors.Is(err, auth.ErrInvalidToken):
		h.invalidLink(w, r, st)
	case err != nil:
		h.fail(w, r, err)
	default:
		redirect(w, "/login?reset=1")
	}
}

// account is the old account page's address, kept for bookmarks.
func (h *handler) account(w http.ResponseWriter, _ *http.Request, _ *state) {
	redirect(w, "/profile/")
}
