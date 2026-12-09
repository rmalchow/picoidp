package oidc

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// Consent (client-consent design.md): a client that asks shows the consent page before the code
// unless the user's stored consent covers the request's effective scopes; the page's form carries
// the request sealed, and its answer is judged by Answer.

// ConsentFormTTL is how long the consent page's sealed form is valid.
const ConsentFormTTL = time.Hour

// ErrConsentForm is a consent form that is not the browser's current one: a seal that does not
// authenticate, a session for the client other than the sealed one, or a form token that does not
// match once the sealed session is gone. Nothing of the keyring's errors reaches a page.
var ErrConsentForm = errors.New("consent form not accepted")

// consentOrder is the order of the consent page's rows and of every list of scopes shown.
var consentOrder = []string{"openid", "profile", "email", "groups", "offline_access"}

// EffectiveScopes are the scopes of scope (granted scopes, space-separated) the client c would
// actually be given as it stands now: without groups while it does not send groups (design.md
// Decision 2), in the page's order.
func EffectiveScopes(c directory.Client, scope string) []string {
	have := strings.Fields(scope)
	out := []string{}
	for _, sc := range consentOrder {
		if slices.Contains(have, sc) && (sc != "groups" || c.SendGroups) {
			out = append(out, sc)
		}
	}
	return out
}

// asksConsent reports whether the client asks its users for consent: every client but an implicit
// one and the built-in admin client (design.md Decisions 4, 5).
func asksConsent(c directory.Client) bool {
	return !c.ImplicitConsent && c.ID != directory.AdminClientID
}

// covers reports whether every scope of want is in stored.
func covers(stored, want []string) bool {
	for _, sc := range want {
		if !slices.Contains(stored, sc) {
			return false
		}
	}
	return true
}

// consented reports whether the user's stored consent to client c covers the effective scopes of
// scope now; true without a look-up for a client that does not ask (design.md Decision 9).
func (s *Service) consented(tx *gorm.DB, c directory.Client, userID uuid.UUID, scope string) (bool, error) {
	if !asksConsent(c) {
		return true, nil
	}
	stored, err := directory.ConsentOf(tx, userID, c.ID)
	if err != nil || stored == nil {
		return false, err
	}
	return covers(stored.Scope, EffectiveScopes(c, scope)), nil
}

// consentForm is what the consent page's form carries sealed (design.md Decision 8): the request
// as the step-up's return target has it (max_age kept) with its choice mark, the session the page
// was shown to and its user, and the effective scopes shown.
type consentForm struct {
	Request string    `json:"r"`
	Session uuid.UUID `json:"s"`
	User    uuid.UUID `json:"u"`
	Scopes  []string  `json:"sc"`
}

// answered is a consent question taken as answered with Allow: the scopes the page showed, and the
// session and user the page was sealed for, which the browser's session must still be.
type answered struct {
	shown   []string
	session uuid.UUID
	user    uuid.UUID
}

// Answer judges a post of the consent form (design.md Decision 8): sealed is its request field,
// csrfOK whether its form token matches the browser token, sessionFor the browser's session lookup
// as for Authorize, answer the button pressed. The checks run in order: the seal authenticates
// (else ErrConsentForm), the browser holds no valid session for the client other than the sealed one
// (else ErrConsentForm), the seal has not expired and the form token matches (else Retry to the
// sealed request without its mark, or ErrConsentForm for a mismatched token once the sealed session
// is gone). Then anything but "allow" answers access_denied without judging the request again, and
// "allow" is answered as Authorize answers the sealed request now with the consent question answered.
// Result.Request is the sealed request with its mark whenever the seal authenticated, an error
// included, so that the page shows its client.
func (s *Service) Answer(ctx context.Context, sealed string, csrfOK bool, sessionFor func(app string) (*auth.Session, error), answer string) (Result, error) {
	var form consentForm
	expired := false
	if err := s.keys.Open(kek.ConsentForm, sealed, &form); err != nil {
		if s.keys.OpenStale(kek.ConsentForm, sealed, &form) != nil {
			return Result{}, ErrConsentForm
		}
		expired = true
	}
	u, err := url.Parse(form.Request)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return Result{}, ErrConsentForm
	}
	q := u.Query()
	res := Result{Request: form.Request}
	c, known, err := s.Identify(ctx, q)
	if err != nil {
		return res, err
	} else if !known {
		res.Outcome = Invalid
		return res, nil
	}
	res.ClientName = c.Name
	sess, err := sessionFor(c.ID.String())
	if err != nil {
		return res, err
	}
	if sess != nil && sess.ID != form.Session {
		return res, ErrConsentForm
	}
	sealedSession := sess != nil
	if expired || !csrfOK {
		if !expired && !sealedSession {
			return res, ErrConsentForm
		}
		// Stale, not forged: back to the request, which asks the current question again; the redirect
		// is no answer to an account choice, so it carries no mark.
		q.Del(ChoiceParam)
		res.Outcome, res.URL = Retry, "/oauth2/authorize?"+q.Encode()
		return res, nil
	}
	if answer != "allow" {
		r := &authRequest{client: c, redirectURI: q.Get("redirect_uri"), state: q.Get("state")}
		out := r.fail(s.issuer, "access_denied", "")
		out.Request = form.Request
		return out, nil
	}
	out, err := s.authorize(ctx, q, sessionFor, &answered{shown: form.Scopes, session: form.Session, user: form.User})
	out.Request = form.Request
	return out, err
}

// sealConsent seals the consent form of a request answered with the consent page.
func (s *Service) sealConsent(request string, sess *auth.Session, scopes []string) (string, error) {
	return s.keys.Seal(kek.ConsentForm, consentForm{Request: request, Session: sess.ID, User: sess.UserID, Scopes: scopes}, ConsentFormTTL)
}

// RevokeConsent is a user's Revoke in My profile (design.md Decision 10): the stored consent to the
// client goes, and with it every grant of the user at that client, in one transaction under the
// user's row lock; the sessions stay. directory.ErrNotFound when there is no consent, or the client
// does not ask, for then nothing listed it.
func (s *Service) RevokeConsent(ctx context.Context, actor directory.Actor, userID, clientID uuid.UUID) error {
	c, err := s.dir.Client(ctx, clientID)
	if err != nil {
		return err
	}
	if !asksConsent(c) {
		return directory.ErrNotFound
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.dir.WithdrawConsent(tx, actor, userID, clientID); err != nil {
			return err
		}
		return tx.Where("user_id = ? AND client_id = ?", userID, clientID).Delete(&grant{}).Error
	})
}
