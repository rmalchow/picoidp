package web

import (
	"errors"
	"net/http"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
)

func pendingOf(r *http.Request) string {
	if c, err := r.Cookie(pendingCookie); err == nil {
		return c.Value
	}
	return ""
}

// renderMFA renders the second-factor page with the pending sign-in's factors and fresh passkey
// options; without a valid pending sign-in it sends the browser to /login.
func (h *handler) renderMFA(w http.ResponseWriter, r *http.Request, st *state, status int, msg string) {
	p, err := h.auth.PendingSignIn(r.Context(), pendingOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		clearPending(w)
		redirect(w, "/login")
	case err != nil:
		h.fail(w, r, err)
	default:
		v := &view{st: st, MFA: &p, Passkey: p.Passkey, Error: msg}
		if p.PasskeyOnly {
			v.Requires = "This application"
			if adminPath(p.Return) {
				v.Requires = "The administration"
			}
		}
		h.render(w, r, status, "mfa", v)
	}
}

func (h *handler) mfaForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderMFA(w, r, st, http.StatusOK, "")
}

func (h *handler) mfa(w http.ResponseWriter, r *http.Request, st *state) {
	f := auth.Factor{
		Method: r.PostFormValue("method"), Code: r.PostFormValue("code"),
		State: r.PostFormValue("state"), Credential: []byte(r.PostFormValue("credential")),
	}
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	out, ret, err := h.auth.SecondFactor(r.Context(), pendingOf(r), f, h.client(r), prev)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrPendingInvalid):
		clearPending(w)
		redirect(w, "/login")
	case errors.Is(err, auth.ErrWrongCode):
		h.renderMFA(w, r, st, http.StatusUnauthorized, msgWrongFactor)
	case err != nil:
		h.fail(w, r, err)
	case out.Verify != "":
		startVerify(w, out.Verify)
	default:
		clearPending(w)
		setCookie(w, out.Cookie)
		redirect(w, safeReturn(ret))
	}
}

// passkeyLogin is "Sign in with a passkey" on /login: no username, no password.
func (h *handler) passkeyLogin(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	out, err := h.auth.PasskeyLogin(r.Context(), r.PostFormValue("state"), []byte(r.PostFormValue("credential")), ret, h.client(r), prev)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrWrongCode):
		h.renderLogin(w, r, http.StatusUnauthorized, &view{st: st, Error: msgPasskeyFailed, Return: ret})
	case err != nil:
		h.fail(w, r, err)
	case out.Verify != "":
		startVerify(w, out.Verify)
	default:
		setCookie(w, out.Cookie)
		redirect(w, ret)
	}
}
