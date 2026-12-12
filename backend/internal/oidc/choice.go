package oidc

import (
	"context"
	"crypto/hmac"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// The account choice (account-choice design.md Decisions 1, 4): an authorization request asks for
// the account when its client has ask_every_time on or its prompt holds select_account, and is
// answered from the browser's session only with a choice mark for that session's user, the
// parameter ChoiceParam, which the idp adds to the return target when the user answers. The
// authorization endpoint never makes one.

// ChoiceParam is the query parameter of the choice mark.
const ChoiceParam = "idp_chosen"

// ChoiceTTL is how long a choice mark is valid.
const ChoiceTTL = time.Hour

// markRoom is what a mark adds to a return target: "&idp_chosen=", the expiry in Unix seconds
// (ten digits until the year 2286), the dot and the 43 characters of the HMAC.
const markRoom = len("&"+ChoiceParam+"=") + 10 + 1 + 43

// canonicalOf is the request rebuilt from a fixed list of its parameters, prompt without login and
// ui_locales reduced to its matched language:
// what a mark is bound to. idp_chosen, max_age and prompt=login are not part of it, so the mark
// verifies on the forced and the unforced way back alike.
func canonicalOf(q url.Values) (string, url.Values) {
	canon := url.Values{}
	for _, k := range []string{"client_id", "redirect_uri", "response_type", "scope", "state", "nonce", "code_challenge", "code_challenge_method", "acr_values"} {
		if q.Has(k) {
			canon.Set(k, q.Get(k))
		}
	}
	// ui_locales is kept reduced to the offered language it matched, dropped when none did
	// (i18n-sign-in design.md Decision 8): short and idempotent, so a mark still verifies.
	if l, ok := i18n.MatchEach(q.Get("ui_locales")); ok {
		canon.Set("ui_locales", l)
	}
	prompts := strings.Fields(q.Get("prompt"))
	if p := slices.DeleteFunc(prompts, func(v string) bool { return v == "login" }); len(p) > 0 {
		canon.Set("prompt", strings.Join(p, " "))
	}
	return "/oauth2/authorize?" + canon.Encode(), canon
}

func (s *Service) markMAC(userID uuid.UUID, canonical string, expiry int64) []byte {
	data := strconv.FormatInt(expiry, 10) + "\n" + userID.String() + "\n" + canonical
	return s.keys.HMAC(kek.AccountChosen, []byte(data))
}

// choiceMark makes a mark for userID and the canonical request, valid until expiry.
func (s *Service) choiceMark(userID uuid.UUID, canonical string, expiry time.Time) string {
	e := expiry.Unix()
	return strconv.FormatInt(e, 10) + "." + b64.EncodeToString(s.markMAC(userID, canonical, e))
}

// validMark reports whether v is a mark the idp made for userID and the canonical request that has
// not expired. Anything else is absent.
func (s *Service) validMark(v string, userID uuid.UUID, canonical string) bool {
	es, mac, ok := strings.Cut(v, ".")
	if !ok || len(es) == 0 || len(es) > 19 {
		return false
	}
	e, err := strconv.ParseInt(es, 10, 64)
	if err != nil || strconv.FormatInt(e, 10) != es || !s.now().Before(time.Unix(e, 0)) {
		return false
	}
	got, err := b64.DecodeString(mac)
	if err != nil {
		return false
	}
	return hmac.Equal(got, s.markMAC(userID, canonical, e))
}

// WithChoice returns the return target ret, an authorization request, with a fresh mark for
// userID in place of any it carries; the web layer calls it only on the user's answer
// (account-choice design.md Decision 4). A target that is not an authorization request is
// returned unchanged.
func (s *Service) WithChoice(ret string, userID uuid.UUID) string {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return ret
	}
	q := u.Query()
	canonical, _ := canonicalOf(q)
	q.Set(ChoiceParam, s.choiceMark(userID, canonical, s.now().Add(ChoiceTTL)))
	u.RawQuery = q.Encode()
	return u.String()
}

// Chosen reports whether the return target ret, an authorization request, carries a valid mark
// for userID: the user's answer to its account choice.
func (s *Service) Chosen(ret string, userID uuid.UUID) bool {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return false
	}
	q := u.Query()
	v := q.Get(ChoiceParam)
	canonical, _ := canonicalOf(q)
	return v != "" && s.validMark(v, userID, canonical)
}

// asks reports whether a request of client c with the prompt values prompts asks for the account.
func asks(c directory.Client, prompts []string) bool {
	return c.AskEveryTime || slices.Contains(prompts, "select_account")
}

// Asks reports whether the return target ret is an authorization request of a known client that
// asks for the account, mark or not (account-choice design.md Decision 8).
func (s *Service) Asks(ctx context.Context, ret string) (bool, error) {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" || u.Host != "" || u.Scheme != "" {
		return false, nil
	}
	q := u.Query()
	if len(q["client_id"]) != 1 {
		return false, nil
	}
	c, err := s.Client(ctx, q.Get("client_id"))
	if errors.Is(err, directory.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return asks(c, strings.Fields(q.Get("prompt"))), nil
}
