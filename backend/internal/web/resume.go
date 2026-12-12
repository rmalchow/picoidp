package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

// The remembered sign-in on the pages (remember-me design.md Decisions 5, 7, 8): the card on the
// sign-in page with its Continue and ×, and the resume page, whose script signs a challenge with
// the browser key.

// cardView is the remembered account as the sign-in page and the resume page show it, with the
// card forms' tokens.
type cardView struct {
	Username, DisplayName, Avatar string
	Continue, Forget              string
	// userID is the account's, which tells the remembered card and the session card apart.
	userID uuid.UUID
}

// resumeView is the resume page's form: the remembered sign-in's id, which the script signs with
// the challenge, and whether it waits for "Continue" (after a stale challenge).
type resumeView struct {
	ID, Challenge string
	Manual        bool
}

func (h *handler) card(r *http.Request, v *auth.RememberedView) *cardView {
	avatar, err := h.avatarURL(r.Context(), v.User.ID)
	if err != nil {
		h.log.WarnContext(r.Context(), "avatar not looked up", "error", err)
	}
	name := v.User.DisplayName
	if name == "" {
		name = v.User.Username
	}
	return &cardView{userID: v.User.ID, Username: v.User.Username, DisplayName: name, Avatar: avatar,
		Continue: h.auth.CardToken(v.Row.ID, auth.CardContinue), Forget: h.auth.CardToken(v.Row.ID, auth.CardForget)}
}

// withCard adds the card of the browser's valid remembered sign-in to a sign-in page's view; a
// remembered cookie that names none is cleared.
func (h *handler) withCard(w http.ResponseWriter, r *http.Request, v *view) error {
	st := v.st
	if st == nil {
		st, _ = r.Context().Value(stateKey{}).(*state)
	}
	if st == nil || st.rememberRaw == "" {
		return nil
	}
	rv, err := h.auth.Remembered(r.Context(), st.remembered)
	if err != nil {
		return err
	}
	if rv == nil {
		clearRemember(w)
		return nil
	}
	v.Card = h.card(r, rv)
	return nil
}

// noResume is the sign-in page for ret with noresume=1: the card, never a resume.
func noResume(ret string) string { return backToLogin(ret, false) }

// renderResume renders the resume page for a challenge just issued.
func (h *handler) renderResume(w http.ResponseWriter, r *http.Request, st *state, d auth.ResumeStart, ret string, manual bool) {
	h.render(w, r, http.StatusOK, "resume", &view{st: st, Return: ret, Card: h.card(r, d.View),
		Resume: &resumeView{ID: d.View.Row.ID.String(), Challenge: d.Challenge, Manual: manual}})
}

// resumeForm is GET /login/resume: the automatic resume, on the conditions of /login (Decision
// 7); one that fails sends the browser to the sign-in page with noresume=1, a valid session of the
// remembered user for the target to the step-up. retry=1 (after a stale challenge) serves a page
// that waits for "Continue".
func (h *handler) resumeForm(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.URL.Query().Get("return"))
	req := h.requester(r)
	req.Retry = r.URL.Query().Get("retry") == "1"
	d, err := h.auth.StartResume(r.Context(), req, st.cookie, ret, false)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	switch d.Next {
	case auth.ResumeChallenge:
		h.renderResume(w, r, st, d, ret, r.URL.Query().Get("retry") == "1")
	case auth.ResumeStepUp:
		redirect(w, "/login/mfa?return="+url.QueryEscape(ret))
	default:
		if d.View == nil && st.rememberRaw != "" {
			clearRemember(w)
		}
		redirect(w, noResume(ret))
	}
}

// continueAs is POST /login/continue, the card's Continue: a resume by the user's choice, with
// the card's token; it may switch the browser's user (Decision 6).
func (h *handler) continueAs(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	rv, err := h.auth.Remembered(r.Context(), st.remembered)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if rv == nil {
		if st.rememberRaw != "" {
			clearRemember(w)
		}
		redirect(w, noResume(ret))
		return
	}
	if !h.auth.CardTokenOK(rv.Row.ID, auth.CardContinue, r.PostFormValue("csrf")) {
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
		return
	}
	// Pressing the card answers the account choice: the mark for the remembered user goes into the
	// target before anything is decided, so that every way on carries it (account-choice design.md
	// Decision 4).
	asks, err := h.asks(r, ret)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if asks {
		ret = safeReturn(h.oidc.WithChoice(ret, rv.User.ID))
	}
	d, err := h.auth.StartResume(r.Context(), h.requester(r), st.cookie, ret, true)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
	case err != nil:
		h.fail(w, r, err)
	case d.Next == auth.ResumeChallenge:
		h.renderResume(w, r, st, d, ret, false)
	case d.Next == auth.ResumeStepUp:
		redirect(w, "/login/mfa?return="+url.QueryEscape(ret))
	case d.Next == auth.ResumePassword:
		h.continueFlow(w, r, d.Flow, ret)
	case d.Next == auth.ResumeForced:
		redirect(w, "/login?prompt=login&return="+url.QueryEscape(ret))
	default:
		redirect(w, noResume(ret))
	}
}

// choose is POST /login/choose, the session card of the account choice (account-choice design.md
// Decision 5): with the form token bound to the browser token, it answers the choice for the user
// of the browser's valid session for the target's application, redirecting to the target with a
// mark for that user. Without such a session it adds nothing and goes back to the sign-in page.
func (h *handler) choose(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	if st.cur == nil {
		redirect(w, noResume(ret))
		return
	}
	if !csrfOK(r, st.cookie) {
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
		return
	}
	asks, err := h.asks(r, ret)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if asks {
		ret = safeReturn(h.oidc.WithChoice(ret, st.cur.User.ID))
	}
	redirect(w, ret)
}

// resume is POST /login/resume, the signed challenge (Decision 5). The return target is taken
// under the rules first: every redirect carries the accepted value.
func (h *handler) resume(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	res, err := h.auth.Resume(r.Context(), h.requester(r), st.cookie, r.PostFormValue("challenge"), r.PostFormValue("signature"), ret)
	var th *auth.ThrottledError
	switch {
	case errors.As(err, &th):
		h.throttled(w, r, st, th.RetryAfter)
		return
	case err != nil:
		h.fail(w, r, err)
		return
	}
	if res.Clear {
		clearRemember(w)
	}
	switch res.Next {
	case auth.ResumeDone:
		setCookie(w, res.Cookie)
		setRemember(w, st.rememberRaw) // the same value, 30 days more
		redirect(w, ret)
	case auth.ResumeStepUp:
		redirect(w, "/login/mfa?return="+url.QueryEscape(ret))
	case auth.ResumePassword:
		h.continueFlow(w, r, res.Flow, ret)
	case auth.ResumeStale:
		redirect(w, "/login/resume?return="+url.QueryEscape(ret)+"&retry=1")
	default:
		redirect(w, noResume(ret))
	}
}

// forget is POST /login/forget, the card's ×: the remembered sign-in and every session of its user
// in this browser end, the grants made in them revoked (Decision 8).
func (h *handler) forget(w http.ResponseWriter, r *http.Request, st *state) {
	ret := safeReturn(r.PostFormValue("return"))
	rv, err := h.auth.Remembered(r.Context(), st.remembered)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if rv == nil {
		if st.rememberRaw != "" {
			clearRemember(w)
		}
		redirect(w, noResume(ret))
		return
	}
	if !h.auth.CardTokenOK(rv.Row.ID, auth.CardForget, r.PostFormValue("csrf")) {
		h.notice(w, r, st, http.StatusForbidden, i18n.MsgFormExpired)
		return
	}
	if err := h.forgetBrowser(w, r, h.requester(r), st.cookie, "page"); err != nil {
		h.fail(w, r, err)
		return
	}
	redirect(w, noResume(ret))
}

// forgetBrowser ends the browser's remembered sign-in, recorded with via, and its user's sessions
// in this browser with their grants, and clears the remembered cookie and, when the browser then
// holds no valid session, the session cookie.
func (h *handler) forgetBrowser(w http.ResponseWriter, r *http.Request, req auth.Requester, cookie, via string) error {
	fg, err := h.auth.Forget(r.Context(), req, cookie, via)
	if err != nil {
		return err
	}
	for _, id := range fg.Sessions {
		if h.oidc != nil {
			err = h.oidc.EndSession(r.Context(), fg.UserID, id)
		} else {
			err = h.auth.EndSession(r.Context(), fg.UserID, id)
		}
		if err != nil {
			return err
		}
	}
	clearRemember(w)
	holds, err := h.auth.BrowserHasSession(r.Context(), cookie)
	if err != nil {
		return err
	}
	if !holds {
		clearCookie(w)
	}
	return nil
}
