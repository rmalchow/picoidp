package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

const (
	msgEmailWrongCode = "That code was not accepted."
	msgEmailNoCode    = "Enter the code from the message, or follow its link."
	msgEmailResent    = "If a minute has passed since the last message, a new one is on its way."
	msgEmailVerified  = "Your address is verified. Sign in to continue."
)

// The pending verification between a completed sign-in and its email verification
// (email-verification design.md Decision 3).
const verifyCookie = "__Host-idp_verify"

func setVerify(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{Name: verifyCookie, Value: value, Path: "/", MaxAge: int(auth.VerifyTTL.Seconds()), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func clearVerify(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: verifyCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func verifyOf(r *http.Request) string {
	if c, err := r.Cookie(verifyCookie); err == nil {
		return c.Value
	}
	return ""
}

func sessionOf(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

// startVerify is the end of a sign-in whose user's email is not verified: the pending
// verification cookie, no pending sign-in, and the verification page.
func startVerify(w http.ResponseWriter, pending string) {
	clearPending(w)
	setVerify(w, pending)
	redirect(w, "/login/email")
}

// renderEmail renders /login/email for the browser's pending verification; without a valid one
// it sends the browser to /login.
func (h *handler) renderEmail(w http.ResponseWriter, r *http.Request, st *state, status int, v *view) {
	p, err := h.auth.PendingVerification(r.Context(), verifyOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		clearVerify(w)
		redirect(w, "/login")
	case err != nil:
		h.fail(w, r, err)
	default:
		v.st, v.Verify = st, &p
		h.render(w, r, status, "email", v)
	}
}

func (h *handler) emailForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderEmail(w, r, st, http.StatusOK, &view{})
}

// email is POST /login/email: the code (or none, after the link was followed elsewhere), or a
// request for a new message.
func (h *handler) email(w http.ResponseWriter, r *http.Request, st *state) {
	if r.PostFormValue("resend") != "" {
		err := h.auth.ResendVerification(r.Context(), verifyOf(r))
		switch {
		case errors.Is(err, auth.ErrPendingInvalid):
			clearVerify(w)
			redirect(w, "/login")
		case err != nil:
			h.fail(w, r, err)
		default:
			h.renderEmail(w, r, st, http.StatusOK, &view{Notice: msgEmailResent})
		}
		return
	}
	code := r.PostFormValue("code")
	cookie, ret, err := h.auth.VerifyCode(r.Context(), verifyOf(r), code, h.requester(r), sessionOf(r))
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrPendingInvalid):
		clearVerify(w)
		redirect(w, "/login")
	case errors.Is(err, auth.ErrWrongCode):
		msg := msgEmailWrongCode
		if strings.TrimSpace(code) == "" {
			msg = msgEmailNoCode
		}
		h.renderEmail(w, r, st, http.StatusUnauthorized, &view{Error: msg})
	case err != nil:
		h.fail(w, r, err)
	default:
		clearVerify(w)
		setCookie(w, cookie)
		redirect(w, safeReturn(ret))
	}
}

func (h *handler) invalidVerifyLink(w http.ResponseWriter, r *http.Request, st *state) {
	h.render(w, r, http.StatusOK, "notice", &view{st: st, Notice: msgInvalidLink, Link: "/login", LinkText: "Sign in"})
}

// emailVerifyForm is GET /login/email/verify: a confirmation form, changing nothing, so that a
// mail scanner opening the link does not use it up (Decision 7).
func (h *handler) emailVerifyForm(w http.ResponseWriter, r *http.Request, st *state) {
	token := r.URL.Query().Get("token")
	if !h.auth.ValidVerifyToken(r.Context(), token) {
		h.invalidVerifyLink(w, r, st)
		return
	}
	h.render(w, r, http.StatusOK, "email-verify", &view{st: st, Token: token})
}

// emailVerify is POST /login/email/verify: the address is verified; the browser's pending
// verification of the same user, if valid, is completed.
func (h *handler) emailVerify(w http.ResponseWriter, r *http.Request, st *state) {
	res, err := h.auth.VerifyLink(r.Context(), r.PostFormValue("token"), verifyOf(r), h.requester(r), sessionOf(r))
	switch {
	case errors.Is(err, auth.ErrInvalidToken):
		h.invalidVerifyLink(w, r, st)
	case err != nil:
		h.fail(w, r, err)
	case res.Cookie != "":
		clearVerify(w)
		setCookie(w, res.Cookie)
		redirect(w, safeReturn(res.Return))
	default:
		link := "/login"
		if res.Return != "" {
			clearVerify(w)
			link += "?return=" + url.QueryEscape(safeReturn(res.Return))
		}
		h.render(w, r, http.StatusOK, "notice", &view{st: st, Notice: msgEmailVerified, Link: link, LinkText: "Sign in"})
	}
}
