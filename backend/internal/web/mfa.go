package web

import (
	"errors"
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

func pendingOf(r *http.Request) string {
	if c, err := r.Cookie(pendingCookie); err == nil {
		return c.Value
	}
	return ""
}

// renderMFA renders /login/mfa (passkey-matrix design.md Decision 8): the second-factor page of
// a valid pending sign-in, with its factors and fresh passkey options; without one, the step-up
// of the session for the return target ret ("" when none was given); else it sends the browser
// to /login.
func (h *handler) renderMFA(w http.ResponseWriter, r *http.Request, st *state, status int, msg, ret string) {
	p, err := h.auth.PendingSignIn(r.Context(), pendingOf(r), h.passkeyPolicy)
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		if pendingOf(r) != "" {
			clearPending(w)
		}
		h.renderStepUp(w, r, st, status, msg, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		v := &view{st: st, MFA: &p, Passkey: p.Passkey, Error: msg}
		if p.PasskeyOnly {
			v.Requires = requirer(p.Return)
		}
		h.render(w, r, status, "mfa", v)
	}
}

// requirer names who requires a factor of a return target, on the second-factor page and the
// sign-in page: the administration for the admin app on this host and for the built-in admin
// client's authorization request (the separate admin host, passkey-signin-mfa design.md
// Decision 5), the application otherwise.
func requirer(ret string) string {
	if adminPath(ret) || authorizeClient(ret) == oidc.AdminClientSlug {
		return "The administration"
	}
	return "This application"
}

// stepUpTarget decides the step-up for the return target ret: ok when the page is to be served,
// with what ret demands; otherwise it has answered (a redirect to ret, which the session meets
// or which no policy governs; to /login, for a session without the password; or the failure).
func (h *handler) stepUpTarget(w http.ResponseWriter, r *http.Request, st *state, ret string) (d auth.Demand, target string, ok bool) {
	if st.cur == nil || ret == "" {
		redirect(w, "/login")
		return d, "", false
	}
	target = safeReturn(ret)
	d, governed, err := h.demand(r.Context(), target)
	switch {
	case err != nil:
		h.fail(w, r, err)
	case !governed || d.Met(st.cur.Session):
		redirect(w, target)
	case !auth.HasPassword(st.cur.Session.AMR):
		redirect(w, "/login?return="+url.QueryEscape(target))
	default:
		return d, target, true
	}
	return d, target, false
}

// renderStepUp renders the step-up page for ret: the factors of the user that would meet what it
// demands. Where the user has none, the target itself says what is missing.
func (h *handler) renderStepUp(w http.ResponseWriter, r *http.Request, st *state, status int, msg, ret string) {
	d, target, ok := h.stepUpTarget(w, r, st, ret)
	if !ok {
		return
	}
	p, err := h.auth.StepUpFactors(r.Context(), st.cur, d)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if p.None() {
		redirect(w, target)
		return
	}
	p.Return = target
	h.render(w, r, status, "mfa", &view{st: st, MFA: &p, Passkey: p.Passkey, Error: msg, Return: target, StepUp: true, Requires: requirer(target)})
}

func (h *handler) mfaForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderMFA(w, r, st, http.StatusOK, "", r.URL.Query().Get("return"))
}

// mfa is POST /login/mfa: the factor of a valid pending sign-in; without one, of the step-up for
// the form's return target.
func (h *handler) mfa(w http.ResponseWriter, r *http.Request, st *state) {
	f := auth.Factor{
		Method: r.PostFormValue("method"), Code: r.PostFormValue("code"),
		State: r.PostFormValue("state"), Credential: []byte(r.PostFormValue("credential")),
	}
	if pending := pendingOf(r); pending != "" {
		prev := ""
		if c, err := r.Cookie(cookieName); err == nil {
			prev = c.Value
		}
		out, ret, err := h.auth.SecondFactor(r.Context(), pending, f, h.requester(r), prev, h.passkeyPolicy)
		var th *auth.ThrottledError
		switch {
		case errors.Is(err, auth.ErrPendingInvalid):
			clearPending(w) // and on to the step-up
		case errors.As(err, &th):
			h.throttled(w, r, st, th.RetryAfter)
			return
		case errors.Is(err, auth.ErrWrongCode):
			h.renderMFA(w, r, st, http.StatusUnauthorized, msgWrongFactor, "")
			return
		case err != nil:
			h.fail(w, r, err)
			return
		case out.Verify != "":
			startVerify(w, out.Verify)
			return
		default:
			clearPending(w)
			setCookie(w, out.Cookie)
			redirect(w, safeReturn(ret))
			return
		}
	}
	h.stepUp(w, r, st, f)
}

// stepUp completes the step-up for the form's return target with f (passkey-matrix design.md
// Decision 8): what the target demands is decided again, from the session and the target.
func (h *handler) stepUp(w http.ResponseWriter, r *http.Request, st *state, f auth.Factor) {
	ret := r.PostFormValue("return")
	d, target, ok := h.stepUpTarget(w, r, st, ret)
	if !ok {
		return
	}
	cookie, err := h.auth.StepUp(r.Context(), st.cur, st.cookie, d, f, h.requester(r))
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrWrongCode):
		h.renderStepUp(w, r, st, http.StatusUnauthorized, msgWrongFactor, ret)
	case errors.Is(err, auth.ErrPendingInvalid):
		redirect(w, "/login?return="+url.QueryEscape(target))
	case err != nil:
		h.fail(w, r, err)
	default:
		setCookie(w, cookie)
		redirect(w, target)
	}
}

// passkeyLogin is "Sign in with a passkey" on /login: no username, no password.
func (h *handler) passkeyLogin(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	out, err := h.auth.PasskeyLogin(r.Context(), r.PostFormValue("state"), []byte(r.PostFormValue("credential")), ret, h.requester(r), prev, h.passkeyDemand)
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
