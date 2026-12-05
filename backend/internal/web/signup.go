package web

import (
	"errors"
	"net/http"
	"net/url"
	"unicode"
	"unicode/utf8"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Self sign-up (openspec/specs/signup; self-signup design.md Decisions 5, 8, 12).
const (
	msgSignupClosed    = "Creating an account is not offered here."
	msgSignupNoLonger  = "Creating an account is no longer offered here. Nothing was created."
	msgSignupExists    = "Your account has been created already."
	msgSignupMismatch  = "The two passwords differ."
	msgUsernameTaken   = "This username is taken."
	msgEmailTaken      = "This address already has an account."
	msgWrongPassword   = "Wrong password."
	msgAwaiting        = "Your account awaits approval. You will get an email once it has been approved."
	msgCreatedAwaiting = "Your account has been created and awaits approval. You will get an email once it has been approved."
)

// signupView is the sign-up part of a view: on /login the link to the form; on the form the
// values kept and the refusals by field; on the confirmation the token and the account.
type signupView struct {
	Link                         string
	Username, Email, DisplayName string
	Errors                       map[string]string
	EmailTaken                   bool
	Token                        string
}

// signupScope is the client_id of a (safe) return target's sign-up scope: the theming rule.
func signupScope(ret string) string { return authorizeClient(safeReturn(ret)) }

// withReturn is path with the return target as its query, "" leaving it out.
func withReturn(path, ret string) string {
	if ret == "" {
		return path
	}
	return path + "?return=" + url.QueryEscape(ret)
}

// signupLink is the /login page's link to the form when sign-up is open for ret's scope, ""
// otherwise (also when the settings cannot be read: logged, the page still works).
func (h *handler) signupLink(r *http.Request, ret string) *signupView {
	su, err := h.dir.SignUpFor(r.Context(), signupScope(ret))
	if err != nil {
		h.log.ErrorContext(r.Context(), "sign-up settings not read", "error", err)
		return nil
	}
	if !su.Open {
		return nil
	}
	return &signupView{Link: withReturn("/signup", ret)}
}

func (h *handler) signupForm(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.URL.Query().Get("return"))
	su, err := h.dir.SignUpFor(r.Context(), signupScope(ret))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !su.Open {
		redirect(w, withReturn("/login", ret))
		return
	}
	h.render(w, r, http.StatusOK, "signup", &view{st: st, Return: ret, Signup: &signupView{}})
}

// fieldMessage is a directory refusal as a sentence.
func fieldMessage(reason string) string {
	r, n := utf8.DecodeRuneInString(reason)
	return string(unicode.ToUpper(r)) + reason[n:] + "."
}

func (h *handler) signup(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	f := auth.SignUpForm{
		Username: r.PostFormValue("username"), Email: r.PostFormValue("email"), DisplayName: r.PostFormValue("display_name"),
		Password: r.PostFormValue("new"), Repeat: r.PostFormValue("repeat"), Return: ret,
	}
	err := h.auth.RequestSignUp(r.Context(), f, h.requester(r))
	// A value over its maximum is not kept, whichever field was refused (request-limits Decision 7).
	form := &signupView{Username: within(f.Username, directory.MaxUsername), Email: within(f.Email, directory.MaxEmail),
		DisplayName: within(f.DisplayName, directory.MaxName), Errors: map[string]string{}}
	var (
		th *auth.ThrottledError
		ie *directory.InvalidError
		pe *auth.PasswordError
		ce *directory.ConflictError
	)
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
		return
	case errors.Is(err, auth.ErrSignupClosed):
		h.notice(w, r, st, http.StatusForbidden, msgSignupClosed)
		return
	case errors.As(err, &ie):
		form.Errors[ie.Field] = fieldMessage(ie.Reason)
	case errors.As(err, &pe):
		form.Errors["password"] = pe.Reason
	case errors.Is(err, auth.ErrPasswordMismatch):
		form.Errors["repeat"] = msgSignupMismatch
	case errors.As(err, &ce) && ce.Field == "username":
		form.Errors["username"] = msgUsernameTaken
	case err != nil:
		h.fail(w, r, err)
		return
	default:
		h.notice(w, r, st, http.StatusOK, "Check your email. We sent a link to "+f.Email+"; it works for 24 hours.")
		return
	}
	h.render(w, r, http.StatusBadRequest, "signup", &view{st: st, Return: ret, Signup: form})
}

func (h *handler) signupVerifyForm(w http.ResponseWriter, r *http.Request, st *state) {
	token := r.URL.Query().Get("token")
	res, err := h.auth.OpenSignUp(r.Context(), token)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signupOutcome(w, r, st, res, token, http.StatusOK)
}

func (h *handler) signupVerify(w http.ResponseWriter, r *http.Request, st *state) {
	token := r.PostFormValue("token")
	prev := ""
	if c, err := r.Cookie(cookieName); err == nil {
		prev = c.Value
	}
	res, err := h.auth.CompleteSignUp(r.Context(), token, r.PostFormValue("password"), h.requester(r), prev)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.signupOutcome(w, r, st, res, token, http.StatusBadRequest)
	}
}

// signupOutcome answers a sign-up link's state (design.md Decision 8's table), in the theme of
// the return target it carries. refused is the status of a form shown again.
func (h *handler) signupOutcome(w http.ResponseWriter, r *http.Request, st *state, res auth.SignUpResult, token string, refused int) {
	ret := ""
	if res.Return != "" {
		ret = safeReturn(res.Return)
	}
	client := authorizeClient(ret)
	v := &view{st: st, Return: ret, client: &client}
	switch res.Status {
	case auth.SignUpInvalid:
		v.Notice, v.Link, v.LinkText = msgInvalidLink, "/signup", "Sign up again"
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpExists:
		v.Notice, v.Link, v.LinkText = msgSignupExists, withReturn("/login", ret), "Sign in"
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpClosed:
		v.Notice = msgSignupNoLonger
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpTaken:
		form := &signupView{Username: res.Username, Email: res.Email, DisplayName: res.DisplayName, Errors: map[string]string{}}
		if res.Field == "email" {
			form.Errors["email"], form.EmailTaken = msgEmailTaken, true
		} else {
			form.Errors["username"] = msgUsernameTaken
		}
		v.Return, v.Signup = safeReturn(ret), form
		h.render(w, r, refused, "signup", v)
	case auth.SignUpReady, auth.SignUpWrongPassword:
		v.Signup = &signupView{Username: res.Username, Email: res.Email, Token: token}
		status := http.StatusOK
		if res.Status == auth.SignUpWrongPassword {
			v.Error, status = msgWrongPassword, http.StatusBadRequest
		}
		h.render(w, r, status, "signup-confirm", v)
	case auth.SignUpAwaiting:
		v.Notice = msgCreatedAwaiting
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpCreated:
		setCookie(w, res.Cookie)
		redirect(w, safeReturn(ret))
	default:
		h.fail(w, r, errors.New("unknown sign-up outcome"))
	}
}
