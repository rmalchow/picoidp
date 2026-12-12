package web

import (
	"errors"
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// renderMFA renders /login/mfa (passkey-matrix design.md Decision 8): the second-factor page of
// a valid pending sign-in, with its factors and fresh passkey options; without one, the step-up
// of the session for the return target ret ("" when none was given); else it sends the browser
// to /login.
func (h *handler) renderMFA(w http.ResponseWriter, r *http.Request, st *state, status int, msg i18n.Message, ret string) {
	p, err := h.auth.PendingSignIn(r.Context(), flowOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.renderStepUp(w, r, st, status, msg, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.render(w, r, status, "mfa", &view{st: st, MFA: &p, Passkey: p.Passkey, Error: msg, Field: codeField(r, msg), UseRecovery: useRecovery(r, p)})
	}
}

// requirer names who requires a factor of a return target, on the second-factor page and the
// sign-in page: the administration for the built-in admin client's authorization request (the
// admin entry, in both layouts), the application otherwise.
func requirer(ret string) i18n.Text {
	if authorizeClient(ret) == oidc.AdminClientSlug {
		return i18n.Of(i18n.AppAdministration)
	}
	return i18n.Of(i18n.AppThis)
}

// stepUpTarget decides the step-up for the return target ret: ok when the page is to be served;
// otherwise it has answered (a redirect to ret, which the session's stored factor kinds meet or
// which nothing governs; or the failure).
func (h *handler) stepUpTarget(w http.ResponseWriter, r *http.Request, st *state, ret string) (target string, ok bool) {
	if ret == "" {
		redirect(w, "/login")
		return "", false
	}
	target = safeReturn(ret)
	if st.cur == nil {
		// No session for the target's application: sign in for it (per-app-sign-ins design.md
		// Decision 10); another application's session is neither stepped up nor consulted.
		redirect(w, "/login?return="+url.QueryEscape(target))
		return "", false
	}
	req, err := h.requirementOf(r.Context(), target)
	switch {
	case err != nil:
		h.fail(w, r, err)
	case req.Meets(st.cur.Session.Factors):
		redirect(w, target)
	default:
		return target, true
	}
	return target, false
}

// renderStepUp renders the step-up page for ret: the factors of the user that would meet what it
// demands. Where the user has none, the target itself says what is missing.
func (h *handler) renderStepUp(w http.ResponseWriter, r *http.Request, st *state, status int, msg i18n.Message, ret string) {
	target, ok := h.stepUpTarget(w, r, st, ret)
	if !ok {
		return
	}
	p, err := h.auth.StepUpFactors(r.Context(), st.cur, target)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if p.None() {
		redirect(w, target)
		return
	}
	p.Return = target
	h.render(w, r, status, "mfa", &view{st: st, MFA: &p, Passkey: p.Passkey, Error: msg, Field: codeField(r, msg), Return: target, StepUp: true,
		Requires: requirer(target), UseRecovery: useRecovery(r, p)})
}

// codeField is the input an error of the second-factor page is about: the code field, after a
// refused code (an authenticator or recovery code); none after a refused passkey.
func codeField(r *http.Request, msg i18n.Message) string {
	if msg == nil || r.PostFormValue("method") == "passkey" {
		return ""
	}
	return "code"
}

// useRecovery decides whether the second-factor page shows the recovery-code form in place of the
// others: asked for (?use=recovery, or a recovery code just posted), or the only factor there is.
func useRecovery(r *http.Request, p auth.Pending) bool {
	if !p.Recovery {
		return false
	}
	return r.URL.Query().Get("use") == "recovery" || r.PostFormValue("method") == "recovery" || (!p.TOTP && p.Passkey == nil)
}

func (h *handler) mfaForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderMFA(w, r, st, http.StatusOK, nil, r.URL.Query().Get("return"))
}

// mfa is POST /login/mfa: the factor of a valid pending sign-in; without one, of the step-up for
// the form's return target.
func (h *handler) mfa(w http.ResponseWriter, r *http.Request, st *state) {
	f := auth.Factor{
		Method: r.PostFormValue("method"), Code: r.PostFormValue("code"),
		State: r.PostFormValue("state"), Credential: []byte(r.PostFormValue("credential")),
	}
	if flow := flowOf(r); flow != "" {
		out, ret, err := h.auth.SecondFactor(r.Context(), flow, f, h.requester(r), sessionOf(r))
		var th *auth.ThrottledError
		switch {
		case errors.Is(err, auth.ErrPendingInvalid):
			// on to the step-up; a flow at another step stays
		case errors.As(err, &th):
			h.throttled(w, r, st, th.RetryAfter)
			return
		case errors.Is(err, auth.ErrWrongCode):
			h.renderMFA(w, r, st, http.StatusUnauthorized, i18n.MsgWrongFactor, "")
			return
		case err != nil:
			h.fail(w, r, err)
			return
		default:
			h.continueFlow(w, r, out, ret)
			return
		}
	}
	h.stepUp(w, r, st, f)
}

// stepUp completes the step-up for the form's return target with f (passkey-matrix design.md
// Decision 8): what the target demands is decided again, from the session and the target.
func (h *handler) stepUp(w http.ResponseWriter, r *http.Request, st *state, f auth.Factor) {
	ret := r.PostFormValue("return")
	target, ok := h.stepUpTarget(w, r, st, ret)
	if !ok {
		return
	}
	cookie, err := h.auth.StepUp(r.Context(), st.cur, st.cookie, target, f, h.requester(r))
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrWrongCode):
		h.renderStepUp(w, r, st, http.StatusUnauthorized, i18n.MsgWrongFactor, ret)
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
	out, err := h.auth.PasskeyLogin(r.Context(), flowOf(r), r.PostFormValue("state"), []byte(r.PostFormValue("credential")), ret, h.requester(r), sessionOf(r))
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrWrongCode):
		// The page as it was: the name page (no card), a forced sign-in stays forced, "Another account" keeps Back.
		v := &view{st: st, Error: i18n.MsgPasskeyFailed, Return: ret, Forced: r.PostForm.Get("prompt") == "login", Other: true}
		v.Another = v.Forced && r.PostForm.Get("another") == "1"
		h.renderLogin(w, r, http.StatusUnauthorized, v)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}
