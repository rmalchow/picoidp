package oidc

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The account choice at the authorization endpoint (oidc › Account choice for authorization,
// account-choice tasks 3.8).

// request is an authorization request of c with state s1, extra pairs set on top.
func request(c directory.Client, extra ...string) url.Values {
	q := url.Values{"client_id": {c.Slug}, "redirect_uri": {c.RedirectURIs[0]}, "response_type": {"code"},
		"scope": {"openid"}, "code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}, "state": {"s1"}, "nonce": {"n1"}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

func (f *fx) decide(q url.Values, sess *auth.Session) Result {
	f.t.Helper()
	res, err := f.s.Authorize(ctx, q, anyApp(sess))
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// marked is q with the mark the web layer adds for userID on the user's answer.
func (f *fx) marked(q url.Values, user directory.User) url.Values {
	f.t.Helper()
	u, err := url.Parse(f.s.WithChoice("/oauth2/authorize?"+q.Encode(), user.ID))
	if err != nil {
		f.t.Fatal(err)
	}
	return u.Query()
}

func queryOf(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func noMark(t *testing.T, name string, res Result) {
	t.Helper()
	if strings.Contains(res.URL, ChoiceParam) {
		t.Errorf("%s: %s carries a mark", name, res.URL)
	}
}

func toLogin(t *testing.T, name string, res Result, forced bool) {
	t.Helper()
	if res.Outcome != SignIn || res.Forced != forced {
		t.Errorf("%s: %+v, want the sign-in (forced %v)", name, res, forced)
	}
	noMark(t, name, res)
}

func redirectErr(t *testing.T, name string, res Result, code string) {
	t.Helper()
	q := queryOf(t, res.URL)
	if res.Outcome != Redirect || q.Get("error") != code || q.Get("state") != "s1" {
		t.Errorf("%s: %+v, want error %s", name, res, code)
	}
}

func TestAccountChoiceAuthorize(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		on := true
		harbor, _ := f.client(directory.ClientInput{Slug: "harbor", Name: "Harbor", GrantTypes: []string{"authorization_code"},
			RedirectURIs: []string{"https://harbor.example.org/cb"}, AskEveryTime: &on})
		f.must(f.dir.AddClientPrincipal(ctx, directory.System, harbor.ID, directory.RootID))
		_, sess := f.login("")
		bot := f.user(directory.RootID, "deploy-bot")
		botSess := *sess
		botSess.UserID = bot.ID

		// Asked although signed in; asked by the request; no mark from the endpoint whatever the
		// browser holds.
		q := request(harbor)
		toLogin(t, "signed in", f.decide(q, sess), false)
		toLogin(t, "no cookies", f.decide(q, nil), false)
		res := f.decide(request(f.wiki, "prompt", "select_account"), sess)
		toLogin(t, "select_account", res, false)
		if queryOf(t, res.URL).Get("prompt") != "select_account" {
			t.Errorf("select_account kept: %s", res.URL)
		}
		if res := f.decide(request(f.wiki), sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("wiki without select_account: %+v", res)
		}

		// Not asked again: a mark for alice, then her code, without the mark.
		mq := f.marked(q, f.alice)
		res = f.decide(mq, sess)
		if res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" || !strings.HasPrefix(res.URL, "https://harbor.example.org/cb?") {
			t.Fatalf("marked: %+v", res)
		}
		noMark(t, "code redirect", res)

		// A mark of another user, of another request, expired, forged, truncated: absent.
		toLogin(t, "another user's session", f.decide(mq, &botSess), false)
		toLogin(t, "no session", f.decide(mq, nil), false)
		other := request(harbor, "state", "s2")
		other.Set(ChoiceParam, mq.Get(ChoiceParam))
		toLogin(t, "another request", f.decide(other, sess), false)
		other = request(harbor, "code_challenge", s256("another verifier"))
		other.Set(ChoiceParam, mq.Get(ChoiceParam))
		toLogin(t, "another code challenge", f.decide(other, sess), false)
		mark := mq.Get(ChoiceParam)
		exp, mac, _ := strings.Cut(mark, ".")
		e, _ := strconv.ParseInt(exp, 10, 64)
		for name, v := range map[string]string{
			"forged":       exp + "." + strings.Repeat("A", len(mac)),
			"truncated":    mark[:len(mark)-1],
			"no expiry":    "." + mac,
			"later expiry": strconv.FormatInt(e+3600, 10) + "." + mac,
			"padded":       "0" + mark,
			"bare":         "1",
		} {
			bad := request(harbor)
			bad.Set(ChoiceParam, v)
			toLogin(t, name, f.decide(bad, sess), false)
		}
		twice := f.marked(q, f.alice)
		twice.Add(ChoiceParam, mark)
		redirectErr(t, "given twice", f.decide(twice, sess), "invalid_request")
		saved := *f.clock
		*f.clock = saved.Add(61 * time.Minute)
		toLogin(t, "expired", f.decide(mq, sess), false)
		*f.clock = saved.Add(59 * time.Minute)
		if res := f.decide(mq, sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("59 minutes: %+v", res)
		}
		*f.clock = saved

		// A new request asks again.
		toLogin(t, "new request", f.decide(request(harbor, "state", "s3"), sess), false)

		// prompt=none.
		redirectErr(t, "silent, signed in", f.decide(request(harbor, "prompt", "none"), sess), "account_selection_required")
		redirectErr(t, "silent, signed out", f.decide(request(harbor, "prompt", "none"), nil), "login_required")
		redirectErr(t, "silent, forced", f.decide(request(harbor, "prompt", "none", "max_age", "0"), sess), "login_required")
		redirectErr(t, "none select_account", f.decide(request(f.wiki, "prompt", "none select_account"), sess), "invalid_request")
		if res := f.decide(f.marked(request(harbor, "prompt", "none"), f.alice), sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("silent with a mark: %+v", res)
		}

		// Forced: max_age=0 and prompt=login go to the forced sign-in, return target without
		// max_age or prompt=login; its mark, made after the sign-in, verifies on the request.
		for name, extra := range map[string][]string{"max_age=0": {"max_age", "0"}, "select_account login": {"prompt", "select_account login"}} {
			res := f.decide(request(harbor, extra...), sess)
			toLogin(t, name, res, true)
			if rq := queryOf(t, res.URL); rq.Has("max_age") || strings.Contains(rq.Get("prompt"), "login") {
				t.Errorf("%s: forced target %s", name, res.URL)
			}
			back := f.marked(queryOf(t, res.URL), f.alice)
			if res := f.decide(back, sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
				t.Errorf("%s: after the sign-in: %+v", name, res)
			}
		}
		withAge := f.marked(request(harbor), f.alice)
		withAge.Set("max_age", "3600")
		if res := f.decide(withAge, sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("mark without max_age, request with: %+v", res)
		}
		// Without a session, max_age is kept for /login.
		if res := f.decide(request(harbor, "max_age", "3600"), nil); res.Outcome != SignIn || queryOf(t, res.URL).Get("max_age") != "3600" {
			t.Errorf("max_age kept: %+v", res)
		}

		// The built-in admin client asks only with select_account.
		adm := *f.s.admin
		if res := f.decide(request(adm), sess); res.Outcome == SignIn {
			t.Errorf("admin client without select_account asked: %+v", res)
		}
		toLogin(t, "admin client with select_account", f.decide(request(adm, "prompt", "select_account"), sess), false)

		// Answered on a mark: the step-up, the enrolment page and the refusal keep it.
		f.setSecondFactors("totp")
		f.must2(f.dir.UpdateClient(ctx, directory.System, harbor.ID, directory.ClientPatch{RequireSecondFactor: &on}))
		res = f.decide(mq, sess)
		if res.Outcome != SecondFactorNeeded || queryOf(t, res.URL).Get(ChoiceParam) != mark {
			t.Errorf("enrolment page: %+v", res)
		}
		f.addTOTP()
		ageMark := f.marked(request(harbor, "max_age", "3600"), f.alice)
		res = f.decide(ageMark, sess)
		if rq := queryOf(t, res.URL); res.Outcome != StepUp || rq.Get(ChoiceParam) != ageMark.Get(ChoiceParam) || rq.Get("max_age") != "3600" {
			t.Errorf("step-up: %+v", res)
		}
		otp := f.withFactors(sess, "pwd otp mfa", "password totp")
		if res := f.decide(queryOf(t, res.URL), otp); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("after the step-up: %+v", res)
		}
		f.list(harbor)
		res = f.decide(mq, otp)
		if res.Outcome != Denied || queryOf(t, res.URL).Get(ChoiceParam) != mark {
			t.Errorf("refused: %+v", res)
		}
		toLogin(t, "refused without a mark", f.decide(q, otp), false)

		// Asks: the client switch or select_account, mark or not.
		for ret, want := range map[string]bool{
			"/oauth2/authorize?" + q.Encode():                                           true,
			"/oauth2/authorize?" + mq.Encode():                                          true,
			"/oauth2/authorize?" + request(f.wiki).Encode():                             false,
			"/oauth2/authorize?" + request(f.wiki, "prompt", "select_account").Encode(): true,
			"/oauth2/authorize?client_id=nobody&prompt=login":                           false,
			"/profile/": false,
		} {
			if got, err := f.s.Asks(ctx, ret); err != nil || got != want {
				t.Errorf("Asks(%s) = %v, %v", ret, got, err)
			}
		}
	})
}

func (f *fx) must2(_ any, err error) {
	f.t.Helper()
	f.must(err)
}

// TestChoiceLengthBound: a request that asks is refused when its return target with max_age and
// a mark would exceed 2048 bytes; at exactly 2048 it is accepted.
func TestChoiceLengthBound(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		on := true
		harbor, _ := f.client(directory.ClientInput{Slug: "harbor", Name: "Harbor", GrantTypes: []string{"authorization_code"},
			RedirectURIs: []string{"https://harbor.example.org/cb"}, AskEveryTime: &on})
		_, sess := f.login("")
		// The bound that binds: the marked return target as a sign-in flow's JSON holds it
		// (auth.MaxFlowReturn, & taking 6 bytes there), within the 2048 of a return target.
		flowLen := func(ret string) int {
			j, _ := json.Marshal(ret)
			return len(j)
		}
		sized := func(total int) url.Values {
			q := request(harbor, "max_age", "3600", "acr_values", "x")
			_, canon := canonicalOf(q)
			canon.Set("max_age", "3600")
			base := flowLen("/oauth2/authorize?"+canon.Encode()+"&"+ChoiceParam+"=") + markRoom - len("&"+ChoiceParam+"=")
			q.Set("acr_values", "x"+strings.Repeat("a", total-base))
			return q
		}
		q := sized(auth.MaxFlowReturn)
		res := f.decide(q, sess)
		toLogin(t, "at the bound", res, false)
		back := f.marked(queryOf(t, res.URL), f.alice)
		if n := flowLen("/oauth2/authorize?" + back.Encode()); n != auth.MaxFlowReturn {
			t.Errorf("marked return target %d bytes in the flow, want %d", n, auth.MaxFlowReturn)
		}
		over := sized(auth.MaxFlowReturn + 1)
		over.Set("state", "xyz") // one byte longer still
		q.Set("state", "xyz")
		// The scenario "No room for the mark": 2050 bytes with max_age and the mark.
		huge := request(harbor, "max_age", "3600", "state", "xyz")
		huge.Set("acr_values", "x")
		_, hc := canonicalOf(huge)
		hc.Set("max_age", "3600")
		huge.Set("acr_values", "x"+strings.Repeat("a", 2050-len("/oauth2/authorize?"+hc.Encode())-markRoom))
		if res := f.decide(huge, sess); queryOf(t, res.URL).Get("error") != "invalid_request" || queryOf(t, res.URL).Get("state") != "xyz" {
			t.Errorf("2050 bytes: %+v", res)
		}
		if res := f.decide(over, sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("error") != "invalid_request" ||
			!strings.Contains(queryOf(t, res.URL).Get("error_description"), "too long") || queryOf(t, res.URL).Get("state") != q.Get("state") {
			t.Errorf("over the bound: %+v", res)
		}
		// An unmeetable requirement wins over the length: refused access_denied, not too long.
		ms := []string{"passkey"}
		f.setSecondFactors("totp", "passkey")
		if _, err := f.dir.UpdateClient(context.Background(), directory.System, harbor.ID, directory.ClientPatch{SecondFactorMethods: &ms}); err != nil {
			t.Fatal(err)
		}
		f.setSecondFactors("totp", "mail")
		if res := f.decide(over, sess); queryOf(t, res.URL).Get("error") != "access_denied" {
			t.Errorf("unmeetable and too long: %+v", res)
		}
		f.setSecondFactors()
		// The same request for a client that does not ask is not bound by the mark.
		w := over
		w.Set("client_id", f.wiki.Slug)
		w.Set("redirect_uri", f.wiki.RedirectURIs[0])
		if res := f.decide(w, sess); res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
			t.Errorf("wiki over the bound: %+v", res)
		}
	})
}

// TestDiscoveryPromptValues: discovery lists select_account and consent (oidc › Discovery).
func TestDiscoveryPromptValues(t *testing.T) {
	var d map[string]any
	if err := json.Unmarshal(discoveryDocument(issuer), &d); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(d["prompt_values_supported"]); string(got) != `["none","login","select_account","consent"]` {
		t.Errorf("prompt_values_supported %s", got)
	}
}

// TestDiscoveryLocales: discovery lists the offered languages (oidc › Discovery).
func TestDiscoveryLocales(t *testing.T) {
	var d map[string]any
	if err := json.Unmarshal(discoveryDocument(issuer), &d); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(d["ui_locales_supported"]); string(got) != `["en","de","es","fr","ja","ko","zh-Hans"]` {
		t.Errorf("ui_locales_supported %s", got)
	}
}

// TestCanonicalLocales: the canonical request keeps ui_locales reduced to the offered language it
// matched, tag by tag, and drops it when none matched; a long or malformed value is no error.
func TestCanonicalLocales(t *testing.T) {
	for in, want := range map[string]string{
		"de-AT pt": "de", "pt de-CH": "de", "gsw en": "de", "en-GB": "en", "pt": "", "nl zh-TW": "",
		"x!y de": "de", strings.Repeat("pt ", 400): "",
	} {
		_, canon := canonicalOf(url.Values{"client_id": {"wiki"}, "ui_locales": {in}})
		if got := canon.Get("ui_locales"); got != want || canon.Has("ui_locales") != (want != "") {
			t.Errorf("%.20q: %q, want %q", in, got, want)
		}
		// Idempotent: the rebuilt request rebuilds to itself, so a mark bound to it verifies.
		c1, q := canonicalOf(url.Values{"client_id": {"wiki"}, "ui_locales": {in}})
		if c2, _ := canonicalOf(q); c1 != c2 {
			t.Errorf("%.20q: %s then %s", in, c1, c2)
		}
	}
}
