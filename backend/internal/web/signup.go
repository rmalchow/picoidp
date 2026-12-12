package web

import (
	"errors"
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// Self sign-up (openspec/specs/signup; self-signup design.md Decisions 5, 8, 12).

// signupView is the sign-up part of a view: on /login the link to the form; on the form the
// values kept and the refusals by field; on the confirmation the token and the account.
type signupView struct {
	Link                         string
	Username, Email, DisplayName string
	Errors                       map[string]i18n.Key
	EmailTaken                   bool
	Token                        string
}

// withReturn is path with the return target as its query, "" leaving it out.
func withReturn(path, ret string) string {
	if ret == "" {
		return path
	}
	return path + "?return=" + url.QueryEscape(ret)
}

// signupLink is the /login page's link to the form when sign-up is open, ""
// otherwise (also when the settings cannot be read: logged, the page still works).
func (h *handler) signupLink(r *http.Request, ret string) *signupView {
	su, err := h.dir.SignUpSettings(r.Context())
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
	su, err := h.dir.SignUpSettings(r.Context())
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

// fieldReasons are directory's refusals of a sign-up field, by the catalog entry the page says them
// with (i18n-sign-in design.md Decision 3).
var fieldReasons = map[string]i18n.Key{
	"required": i18n.FieldRequired,
	"too long": i18n.FieldTooLong,
	"must be a bare address such as alice@example.org": i18n.FieldEmailBare,
	"contains white space":                             i18n.FieldWhiteSpace,
	"contains control or invisible characters":         i18n.FieldControl,
	"has leading or trailing white space":              i18n.FieldTrim,
	`contains "@"`:                                     i18n.FieldAt,
}

// fieldMessage is a directory refusal as the page says it: any reason without an entry in the
// generic words, so that a page never shows an English fragment.
func fieldMessage(reason string) i18n.Key {
	if k, ok := fieldReasons[reason]; ok {
		return k
	}
	return i18n.FieldInvalid
}

func (h *handler) signup(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	f := auth.SignUpForm{
		Username: r.PostFormValue("username"), Email: r.PostFormValue("email"), DisplayName: r.PostFormValue("display_name"),
		Return: ret,
	}
	err := h.auth.RequestSignUp(r.Context(), f, h.requester(r))
	// A value over its maximum is not kept, whichever field was refused (request-limits Decision 7).
	form := &signupView{Username: within(f.Username, directory.MaxUsername), Email: within(f.Email, directory.MaxEmail),
		DisplayName: within(f.DisplayName, directory.MaxName), Errors: map[string]i18n.Key{}}
	var (
		th *auth.ThrottledError
		ie *directory.InvalidError
		ce *directory.ConflictError
	)
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
		return
	case errors.Is(err, auth.ErrSignupClosed):
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgSignupClosed)
		return
	case errors.As(err, &ie):
		form.Errors[ie.Field] = fieldMessage(ie.Reason)
	case errors.As(err, &ce) && ce.Field == "username":
		form.Errors["username"] = i18n.MsgUsernameTaken
	case err != nil:
		h.fail(w, r, err)
		return
	default:
		h.notice(w, r, st, http.StatusOK, i18n.M(i18n.MsgCheckEmail, "address", f.Email))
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

// signupVerify is POST /signup/verify: the account is created, and without approval the sign-in
// flow continues at "Choose a password" (email-only-sign-up design.md).
func (h *handler) signupVerify(w http.ResponseWriter, r *http.Request, st *state) {
	token := r.PostFormValue("token")
	// The account takes the language the confirm page was shown in (i18n-sign-in, signup "Sign-up
	// language"), which the page carries; a post without it takes the page's language now.
	lang := r.PostFormValue("lang")
	if !i18n.IsOffered(lang) {
		lang = h.pageLang(r, st, "")
	}
	res, err := h.auth.CompleteSignUp(r.Context(), token, lang)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signupOutcome(w, r, st, res, token, http.StatusBadRequest)
}

// signupOutcome answers a sign-up link's state (design.md Decision 8's table), in the theme of
// the return target it carries. refused is the status of a form shown again.
func (h *handler) signupOutcome(w http.ResponseWriter, r *http.Request, st *state, res auth.SignUpResult, token string, refused int) {
	ret := ""
	if res.Return != "" {
		ret = safeReturn(res.Return)
	}
	client := h.returnSlug(r.Context(), ret)
	v := &view{st: st, Return: ret, client: &client}
	switch res.Status {
	case auth.SignUpInvalid:
		v.Notice, v.Link, v.LinkText = i18n.MsgInvalidLink, "/signup", i18n.LinkSignUpAgain
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpExists:
		v.Notice, v.Link, v.LinkText = i18n.MsgSignupExists, withReturn("/login", ret), i18n.LinkSignIn
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpClosed:
		v.Notice = i18n.MsgSignupNoLonger
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpTaken:
		form := &signupView{Username: res.Username, Email: res.Email, DisplayName: res.DisplayName, Errors: map[string]i18n.Key{}}
		if res.Field == "email" {
			form.Errors["email"], form.EmailTaken = i18n.MsgEmailTaken, true
		} else {
			form.Errors["username"] = i18n.MsgUsernameTaken
		}
		v.Return, v.Signup = safeReturn(ret), form
		h.render(w, r, refused, "signup", v)
	case auth.SignUpReady:
		v.Signup = &signupView{Username: res.Username, Email: res.Email, Token: token}
		h.render(w, r, http.StatusOK, "signup-confirm", v)
	case auth.SignUpAwaiting:
		v.Notice = i18n.MsgCreatedAwaiting
		h.render(w, r, http.StatusOK, "notice", v)
	case auth.SignUpCreated:
		h.continueFlow(w, r, auth.Outcome{Flow: res.Flow, Next: auth.NextNewPassword}, ret)
	default:
		h.fail(w, r, errors.New("unknown sign-up outcome"))
	}
}
