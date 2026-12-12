package web

import (
	"errors"
	"net/http"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// renderCode renders /login/code, "Check your email", for the browser's flow; without a valid one
// it sends the browser to /login.
func (h *handler) renderCode(w http.ResponseWriter, r *http.Request, st *state, status int, v *view) {
	p, err := h.auth.CodePage(r.Context(), flowOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, "")
	case err != nil:
		h.fail(w, r, err)
	default:
		v.st, v.Flow = st, &p
		h.render(w, r, status, "code", v)
	}
}

func (h *handler) codeForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderCode(w, r, st, http.StatusOK, &view{})
}

// code is POST /login/code: the mail code, or a request for a new one.
func (h *handler) code(w http.ResponseWriter, r *http.Request, st *state) {
	flow := flowOf(r)
	if r.PostFormValue("resend") != "" {
		err := h.auth.ResendCode(r.Context(), flow, h.requester(r))
		switch {
		case errors.Is(err, auth.ErrPendingInvalid):
			h.flowEnded(w, r, "")
		case err != nil:
			h.fail(w, r, err)
		default:
			h.renderCode(w, r, st, http.StatusOK, &view{Notice: i18n.MsgCodeResent})
		}
		return
	}
	page, err := h.auth.CodePage(r.Context(), flow)
	if errors.Is(err, auth.ErrPendingInvalid) {
		h.flowEnded(w, r, "")
		return
	} else if err != nil {
		h.fail(w, r, err)
		return
	}
	// The page's two boxes are both named code; joined, a whole code in the first box works too.
	_ = r.ParseForm()
	code := strings.Join(r.PostForm["code"], "")
	out, ret, err := h.auth.EnterCode(r.Context(), flow, code, h.requester(r), sessionOf(r))
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, page.Return)
	case errors.Is(err, auth.ErrWrongCode):
		msg := i18n.MsgCodeWrong
		if c := strings.TrimLeft(code, " \t-"); c == "" {
			msg = i18n.MsgCodeEmpty
		} else if c[0] >= '0' && c[0] <= '9' {
			msg = i18n.MsgCodeDigit
		}
		h.renderCode(w, r, st, http.StatusUnauthorized, &view{Error: msg, Field: "code"})
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}

// renderNewPassword renders /login/password-new for the browser's flow; without a valid one it
// sends the browser to /login.
func (h *handler) renderNewPassword(w http.ResponseWriter, r *http.Request, st *state, status int, v *view) {
	p, err := h.auth.NewPasswordPage(r.Context(), flowOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, "")
	case err != nil:
		h.fail(w, r, err)
	default:
		v.st, v.Flow, v.Login = st, &p, p.Name
		// "Remember me" here too: carl's first sign-in after a code, nina's after her sign-up link
		// (remember-me design.md Decision 4); never in an enrolment link's flow.
		f := h.auth.Flags(flowOf(r))
		v.Box = !f.Link
		if r.Method == http.MethodPost {
			v.Remember = r.PostForm.Get("remember") != ""
		} else {
			v.Remember = f.Remember
		}
		h.render(w, r, status, "password-new", v)
	}
}

func (h *handler) newPasswordForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderNewPassword(w, r, st, http.StatusOK, &view{})
}

// newPassword is POST /login/password-new: the flow's new password; the flow continues (a factor
// to enrol) or the sign-in completes.
func (h *handler) newPassword(w http.ResponseWriter, r *http.Request, st *state) {
	pw := r.PostFormValue("new")
	if pw != r.PostFormValue("repeat") {
		h.renderNewPassword(w, r, st, http.StatusBadRequest, &view{Error: i18n.MsgMismatch, Field: "repeat"})
		return
	}
	out, ret, err := h.auth.SetNewPassword(r.Context(), flowOf(r), pw, h.requester(r), sessionOf(r))
	var pe *auth.PasswordError
	switch {
	case errors.As(err, &pe):
		h.renderNewPassword(w, r, st, http.StatusBadRequest, &view{Error: passwordMessage(pe), Field: "new"})
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}

func sessionOf(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

// passwordMessage is a refused new password as the page says it, by the rule it broke; any other
// refusal in the generic words of a field.
func passwordMessage(pe *auth.PasswordError) i18n.Message {
	switch pe.Rule {
	case auth.RuleMin:
		return i18n.MN(i18n.MsgPasswordMin, auth.MinPasswordLen)
	case auth.RuleMax:
		return i18n.MN(i18n.MsgPasswordMax, auth.MaxPasswordLen)
	case auth.RuleName:
		return i18n.MsgPasswordName
	}
	return i18n.FieldInvalid
}
