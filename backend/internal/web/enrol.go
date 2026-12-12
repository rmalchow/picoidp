package web

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The enrolment step of the sign-in flow (enrolment-in-sign-in design.md): /login/enrol chooses,
// /login/enrol/totp and /login/enrol/passkey add, and the recovery codes follow a first second
// factor. Every page reads the flow; without a valid one the browser starts again at /login.

const (
	msgEnrolCode     = "That code was not accepted. The QR code is the same: enter the code your app shows now."
	msgEnrolExpired  = "The set-up has expired. Start again."
	msgEnrolNewQR    = "This set-up has expired, so here is a new QR code. Delete the entry you added in your app, then scan this one."
	msgPasskeyNotAdd = "This passkey could not be added."
)

// cspQR is the policy of the authenticator page: its QR code is a data: image, and its code field takes the
// idp's own script of six boxes (totp-boxes design.md).
const cspQR = "default-src 'none'; style-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; script-src 'self'"

// enrolView is what the enrolment pages show beyond the flow.
type enrolView struct {
	*auth.EnrolPage
	Setup   *totpView
	Create  *auth.PasskeyCreation
	Codes   []string
	PINHint bool
}

type totpView struct {
	QR     template.URL // generated here: a data: URL of a PNG
	Secret string
	State  string
}

// enrolForm is GET /login/enrol, the chooser.
func (h *handler) enrolForm(w http.ResponseWriter, r *http.Request, st *state) {
	p, err := h.auth.Enrolment(r.Context(), flowOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, "")
	case err != nil:
		h.fail(w, r, err)
	default:
		h.render(w, r, http.StatusOK, "enrol", &view{st: st, Flow: &p.FlowPage, Enrol: &enrolView{EnrolPage: &p}})
	}
}

// enrolSkip is POST /login/enrol: a choice on the chooser (choice totp, passkey or mail), or,
// without one, "Skip, sign me in" at an optional enrolment.
func (h *handler) enrolSkip(w http.ResponseWriter, r *http.Request, _ *state) {
	if choice := r.PostFormValue("choice"); choice != "" {
		out, ret, err := h.auth.ChooseEnrolment(r.Context(), flowOf(r), choice, h.requester(r))
		switch {
		case errors.Is(err, auth.ErrPendingInvalid):
			h.flowEnded(w, r, ret)
		case err != nil:
			h.fail(w, r, err)
		default:
			h.continueFlow(w, r, out, ret)
		}
		return
	}
	out, ret, err := h.auth.SkipEnrolment(r.Context(), flowOf(r), h.requester(r), sessionOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.continueFlow(w, r, out, ret)
	}
}

// renderTOTP renders /login/enrol/totp with a new seed.
func (h *handler) renderTOTP(w http.ResponseWriter, r *http.Request, st *state, status int, msg string) {
	setup, p, err := h.auth.BeginEnrolTOTP(r.Context(), flowOf(r))
	h.showTOTP(w, r, st, status, msg, setup, p, err)
}

// retryTOTP renders /login/enrol/totp after a wrong code with the posted set-up again, the same
// QR code (enrol-in-sign-in-only design.md); a set-up expired meanwhile gets a new seed, saying so.
func (h *handler) retryTOTP(w http.ResponseWriter, r *http.Request, st *state, state string) {
	setup, p, err := h.auth.RetryEnrolTOTP(r.Context(), flowOf(r), state)
	if errors.Is(err, auth.ErrInvalidState) {
		h.renderTOTP(w, r, st, http.StatusBadRequest, msgEnrolNewQR)
		return
	}
	h.showTOTP(w, r, st, http.StatusUnauthorized, msgEnrolCode, setup, p, err)
}

func (h *handler) showTOTP(w http.ResponseWriter, r *http.Request, st *state, status int, msg string, setup auth.TOTPSetup, p auth.FlowPage, err error) {
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, "")
	case err != nil:
		h.fail(w, r, err)
	default:
		w.Header().Set("Content-Security-Policy", cspQR)
		v := &view{st: st, Flow: &p, Error: msg,
			Enrol: &enrolView{Setup: &totpView{QR: template.URL(setup.QR), Secret: inFours(setup.Secret), State: setup.State}}}
		if msg == msgEnrolCode {
			v.Field = "code" // the other messages are about the set-up, not the code typed
		}
		h.render(w, r, status, "enrol-totp", v)
	}
}

// inFours is the key as typed from the page: groups of four letters ("JBSW Y3DP …"), which
// authenticator apps take with or without the spaces.
func inFours(key string) string {
	var b strings.Builder
	for i, r := range key {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (h *handler) enrolTOTPForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderTOTP(w, r, st, http.StatusOK, "")
}

// enrolTOTP is POST /login/enrol/totp: the first code of the new authenticator. A wrong code keeps
// the set-up; an expired one gets a new seed.
func (h *handler) enrolTOTP(w http.ResponseWriter, r *http.Request, st *state) {
	state := r.PostFormValue("state")
	out, ret, err := h.auth.EnrolTOTP(r.Context(), flowOf(r), state, r.PostFormValue("code"), h.requester(r), sessionOf(r))
	switch {
	case errors.Is(err, auth.ErrWrongCode):
		h.retryTOTP(w, r, st, state)
	case errors.Is(err, auth.ErrInvalidState):
		h.renderTOTP(w, r, st, http.StatusBadRequest, msgEnrolNewQR)
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.enrolled(w, r, out, ret)
	}
}

// renderPasskeyEnrol renders /login/enrol/passkey with fresh registration options.
func (h *handler) renderPasskeyEnrol(w http.ResponseWriter, r *http.Request, st *state, status int, msg string) {
	c, p, err := h.auth.BeginEnrolPasskey(r.Context(), flowOf(r))
	switch {
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, "")
	case errors.Is(err, auth.ErrTooManyPasskeys):
		h.notice(w, r, st, http.StatusConflict, "You have the most passkeys allowed. Remove one in your profile first.")
	case err != nil:
		h.fail(w, r, err)
	default:
		h.render(w, r, status, "enrol-passkey", &view{st: st, Flow: &p, Error: msg, Enrol: &enrolView{Create: &c}})
	}
}

func (h *handler) enrolPasskeyForm(w http.ResponseWriter, r *http.Request, st *state) {
	h.renderPasskeyEnrol(w, r, st, http.StatusOK, "")
}

// enrolPasskey is POST /login/enrol/passkey: the browser's registration answer and the name.
func (h *handler) enrolPasskey(w http.ResponseWriter, r *http.Request, st *state) {
	out, ret, err := h.auth.EnrolPasskey(r.Context(), flowOf(r), r.PostFormValue("name"), r.PostFormValue("state"),
		[]byte(r.PostFormValue("credential")), h.requester(r), sessionOf(r))
	var inv *directory.InvalidError
	switch {
	case errors.As(err, &inv):
		h.renderPasskeyEnrol(w, r, st, http.StatusBadRequest, "The name must be 1 to 64 characters.")
	case errors.Is(err, auth.ErrInvalidState):
		h.renderPasskeyEnrol(w, r, st, http.StatusBadRequest, msgEnrolExpired)
	case errors.Is(err, auth.ErrPasskeyFailed):
		h.renderPasskeyEnrol(w, r, st, http.StatusBadRequest, msgPasskeyNotAdd)
	case errors.Is(err, auth.ErrTooManyPasskeys):
		h.notice(w, r, st, http.StatusConflict, "You have the most passkeys allowed. Remove one in your profile first.")
	case errors.Is(err, auth.ErrPendingInvalid):
		h.flowEnded(w, r, ret)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.enrolled(w, r, out, ret)
	}
}

// enrolled answers a completed enrolment: the session, then the recovery codes of a first second
// factor and the PIN hint, when there is either, else the return target.
func (h *handler) enrolled(w http.ResponseWriter, r *http.Request, out auth.Enrolled, ret string) {
	if len(out.Codes) == 0 && !out.PINHint {
		h.continueFlow(w, r, auth.Outcome{Cookie: out.Cookie, Remember: out.Remember}, ret)
		return
	}
	// The page is drawn for the session this answer starts, not the request's: its account menu.
	// The menu is not worth the codes, shown only here: a failed lookup draws the page without it.
	app, err := h.appOf(r.Context(), safeReturn(ret))
	var cur *auth.Current
	if err == nil {
		cur, err = h.auth.Session(r.Context(), out.Cookie, app)
	}
	if err != nil {
		h.log.WarnContext(r.Context(), "new session not looked up for the account menu", "error", err)
	}
	clearSignIn(w)
	setCookie(w, out.Cookie)
	if out.Remember != "" {
		setRemember(w, out.Remember)
	}
	// The codes page's way on is the completed sign-in's: with the account choice's mark.
	ret = safeReturn(h.chosen(r, out.Cookie, safeReturn(ret)))
	h.render(w, r, http.StatusOK, "recovery", &view{st: &state{cookie: out.Cookie, app: app, cur: cur}, Return: ret,
		Flow: &auth.FlowPage{Return: ret}, Enrol: &enrolView{Codes: out.Codes, PINHint: out.PINHint}})
}
