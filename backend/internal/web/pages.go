package web

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

const (
	msgBadCredentials = "Wrong username or password."
	msgForgotSent     = "If the account exists, an email is on its way."
	msgInvalidLink    = "This link is invalid or has expired."
	msgPasswordSet    = "Your password has been set. Sign in with it."
	msgFormExpired    = "This form has expired. Reload the page and try again."
	msgMismatch       = "The two new passwords differ."
)

func (h *handler) root(w http.ResponseWriter, _ *http.Request, st *state) {
	if st.cur != nil {
		redirect(w, "/account")
		return
	}
	redirect(w, "/login")
}

func (h *handler) loginForm(w http.ResponseWriter, r *http.Request, st *state) {
	v := &view{st: st, Return: safeReturn(r.URL.Query().Get("return"))}
	if r.URL.Query().Has("reset") {
		v.Notice = msgPasswordSet
	}
	h.render(w, r, http.StatusOK, "login", v)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request, st *state) {
	login, password, ret := r.PostFormValue("login"), r.PostFormValue("password"), safeReturn(r.PostFormValue("return"))
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	cookie, err := h.auth.Login(r.Context(), login, password, h.client(r), prev)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrBadCredentials):
		h.render(w, r, http.StatusUnauthorized, "login", &view{st: st, Error: msgBadCredentials, Login: login, Return: ret})
	case err != nil:
		h.fail(w, r, err)
	default:
		setCookie(w, cookie)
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
	err := h.auth.RequestReset(r.PostFormValue("login"), h.client(r))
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

func (h *handler) account(w http.ResponseWriter, r *http.Request, st *state) {
	if st.cur == nil {
		redirect(w, "/login?return=/account")
		return
	}
	h.renderAccount(w, r, st, http.StatusOK, &view{})
}

func (h *handler) renderAccount(w http.ResponseWriter, r *http.Request, st *state, status int, v *view) {
	sessions, err := h.auth.Sessions(r.Context(), st.cur.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	v.st = st
	for _, s := range sessions {
		v.Sessions = append(v.Sessions, sessionRow{
			ID: s.ID.String(), AuthTime: s.AuthTime.Format("2006-01-02 15:04 MST"), LastSeen: s.LastSeenAt.Format("2006-01-02 15:04 MST"),
			IP: s.IP, UserAgent: s.UserAgent, Current: s.ID == st.cur.Session.ID,
		})
	}
	h.render(w, r, status, "account", v)
}

func (h *handler) changePassword(w http.ResponseWriter, r *http.Request, st *state) {
	if !h.signedIn(w, r, st) {
		return
	}
	pw := r.PostFormValue("new")
	if pw != r.PostFormValue("repeat") {
		h.renderAccount(w, r, st, http.StatusBadRequest, &view{Error: msgMismatch})
		return
	}
	err := h.auth.ChangePassword(r.Context(), st.cur, r.PostFormValue("current"), pw, h.client(r))
	var th *auth.ThrottledError
	var pe *auth.PasswordError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.As(err, &pe):
		h.renderAccount(w, r, st, http.StatusBadRequest, &view{Error: pe.Reason})
	case errors.Is(err, auth.ErrBadCredentials):
		h.renderAccount(w, r, st, http.StatusBadRequest, &view{Error: "The current password is wrong."})
	case err != nil:
		h.fail(w, r, err)
	default:
		h.renderAccount(w, r, st, http.StatusOK, &view{Notice: "Your password has been changed. Your other sessions have ended."})
	}
}

func (h *handler) endSession(w http.ResponseWriter, r *http.Request, st *state) {
	if !h.signedIn(w, r, st) {
		return
	}
	id, err := uuid.Parse(r.PostFormValue("session"))
	if err != nil {
		redirect(w, "/account")
		return
	}
	if err := h.auth.EndSession(r.Context(), st.cur.User.ID, id); err != nil {
		h.fail(w, r, err)
		return
	}
	if id == st.cur.Session.ID {
		clearCookie(w)
		redirect(w, "/login")
		return
	}
	redirect(w, "/account")
}
