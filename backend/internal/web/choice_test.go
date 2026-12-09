package web

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The account choice on the pages, end to end from /oauth2/authorize (authentication › Account
// choice on the sign-in page, account-choice tasks 4.9, 4.10). "Harbor" asks every time; bob plays
// deploy-bot.

const harborCB = "https://harbor.example.org/cb"

func harborURL(extra ...string) string {
	return authorizeURL(append([]string{"client_id", "harbor", "redirect_uri", harborCB}, extra...)...)
}

// withHarbor adds the client harbor, asking every time and admitting everybody.
func withHarbor(t *testing.T, f *oidcFixture) directory.Client {
	t.Helper()
	on := true
	h, _, err := f.dir.CreateClient(context.Background(), directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
		Slug: "harbor", Name: "Harbor", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{harborCB}, AskEveryTime: &on})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.dir.AddClientPrincipal(context.Background(), directory.System, h.ID, directory.RootID); err != nil {
		t.Fatal(err)
	}
	return h
}

var (
	reChoose  = regexp.MustCompile(`action="/login/choose" class="remembered session">\s*<input type="hidden" name="return" value="[^"]*">\s*<input type="hidden" name="csrf" value="([^"]+)"`)
	reReturn  = regexp.MustCompile(`name="return" value="([^"]+)"`)
	reChip    = regexp.MustCompile(`<a class="chip" href="([^"]+)"`)
	reAnother = regexp.MustCompile(`<a class="another" href="([^"]+)"`)
)

// asked follows the authorization request to /login, which must carry no mark, and returns its
// return target.
func (b *tab) asked(req string) string {
	b.t.Helper()
	resp := b.send("GET", req, nil)
	loc := resp.Header.Get("Location")
	u := location(b.t, resp)
	if u.Path != "/login" || strings.Contains(loc, oidc.ChoiceParam) {
		b.t.Fatalf("not asked: %s", loc)
	}
	return u.Query().Get("return")
}

// marked checks that a redirect leads to the request ret with a mark, and returns that target.
func marked(t *testing.T, resp *http.Response, ret string) string {
	t.Helper()
	got := resp.Header.Get("Location")
	u, err := url.Parse(got)
	if err != nil || resp.StatusCode != http.StatusSeeOther || u.Path != "/oauth2/authorize" || u.Query().Get(oidc.ChoiceParam) == "" {
		t.Fatalf("no mark: %d %s", resp.StatusCode, got)
	}
	want, _ := url.Parse(ret)
	q := u.Query()
	q.Del(oidc.ChoiceParam)
	if q.Encode() != want.Query().Encode() {
		t.Fatalf("marked target %s is not %s", got, ret)
	}
	return got
}

// code follows target to the client's redirect with a code, which carries no mark.
func (b *tab) code(target string) {
	b.t.Helper()
	resp := b.send("GET", target, nil)
	loc := resp.Header.Get("Location")
	u := location(b.t, resp)
	if u.Host != "harbor.example.org" || u.Query().Get("code") == "" || strings.Contains(loc, oidc.ChoiceParam) {
		b.t.Fatalf("no code for %s: %d %s", target, resp.StatusCode, loc)
	}
}

// continueTo presses the remembered card on the account choice for ret and completes the resume:
// the marked target, which issues a code.
func (b *tab) continueTo(ret string) string {
	b.t.Helper()
	page := body(b.send("POST", "/login/continue", url.Values{"return": {ret}, "csrf": {match(b.t, reContinue, body(b.send("GET", loginPage(ret), nil)))}}))
	target := match(b.t, reReturn, page)
	challenge, id := match(b.t, reChallenge, page), match(b.t, reID, page)
	if loc := b.send("POST", "/login/resume", url.Values{"return": {target}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}}).Header.Get("Location"); loc != target {
		b.t.Fatalf("resume: %s", loc)
	}
	b.code(target)
	return target
}

// sameQuery reports whether two return targets carry the same parameters, in any order.
func sameQuery(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && ua.Path == ub.Path && ua.Query().Encode() == ub.Query().Encode()
}

func loginPage(ret string) string { return "/login?return=" + url.QueryEscape(ret) }

// isChoice checks the account choice for ret: the cards, "Another account", nothing else.
func isChoice(t *testing.T, page, ret string) {
	t.Helper()
	another := "/login?prompt=login&another=1&return=" + url.QueryEscape(ret)
	if !strings.Contains(page, `<a class="another" href="`+html.EscapeString(another)+`"`) || !strings.Contains(page, "<span>Another account</span>") {
		t.Errorf("no Another account in\n%s", page)
	}
	for _, no := range []string{`name="login"`, "Remember me", "Sign in with a passkey", "Create account", `class="chip"`, `class="lede`} {
		if strings.Contains(page, no) {
			t.Errorf("the account choice shows %q", no)
		}
	}
}

func isSignInPage(t *testing.T, page string) {
	t.Helper()
	if !strings.Contains(page, `name="login"`) || strings.Contains(page, "/login/continue") || strings.Contains(page, `class="another"`) ||
		strings.Contains(page, `class="chip"`) {
		t.Errorf("not the plain sign-in page:\n%s", page)
	}
}

// TestChoiceContinue: the remembered card on the account choice; Continue adds the mark before
// the resume; no silent resume, also with the remembered user's own session; prompt=none answers.
func TestChoiceContinue(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		b.restart()

		if u := location(t, b.send("GET", harborURL("prompt", "none"), nil)); u.Query().Get("error") != "login_required" {
			t.Errorf("prompt=none, no session: %s", u)
		}
		ret := b.asked(harborURL())
		resp := b.send("GET", loginPage(ret), nil)
		page := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(page, `aria-label="Continue as alice"`) || !strings.Contains(page, `aria-label="Forget alice on this browser"`) {
			t.Fatalf("choice: %d %s", resp.StatusCode, page)
		}
		isChoice(t, page, ret)
		if u := location(t, b.send("GET", "/login/resume?return="+url.QueryEscape(ret), nil)); u.String() != noResume(ret) {
			t.Errorf("GET /login/resume: %s", u)
		}

		// Continue: the resume's target carries alice's mark; the request then issues a code.
		token := match(t, reContinue, page)
		resp = b.send("POST", "/login/continue", url.Values{"return": {ret}, "csrf": {token}})
		page = body(resp)
		target := match(t, reReturn, page)
		if resp.StatusCode != 200 || !strings.Contains(page, "data-resume") || !strings.Contains(target, oidc.ChoiceParam+"=") {
			t.Fatalf("Continue: %d %s", resp.StatusCode, page)
		}
		// A stale challenge: the marked target does not ask again, the resume page waits for a
		// press; the unmarked request still asks.
		if loc := b.send("POST", "/login/resume", url.Values{"return": {target}, "challenge": {"stale"}, "signature": {"x"}}).Header.Get("Location"); loc != "/login/resume?return="+url.QueryEscape(target)+"&retry=1" {
			t.Fatalf("stale challenge: %s", loc)
		}
		resp = b.send("GET", "/login/resume?return="+url.QueryEscape(target)+"&retry=1", nil)
		page = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(page, "data-manual") || html.UnescapeString(match(t, reReturn, page)) != target {
			t.Fatalf("retry after Continue: %d %s %s", resp.StatusCode, resp.Header.Get("Location"), page)
		}
		if u := location(t, b.send("GET", "/login/resume?return="+url.QueryEscape(ret)+"&retry=1", nil)); u.String() != noResume(ret) {
			t.Errorf("retry, unmarked: %s", u)
		}
		challenge, id := match(t, reChallenge, page), match(t, reID, page)
		resp = b.send("POST", "/login/resume", url.Values{"return": {target}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}})
		if loc := resp.Header.Get("Location"); loc != target {
			t.Fatalf("resumed to %s", loc)
		}
		b.code(target)

		// A new request asks again, though alice holds her session for Harbor; no silent resume,
		// not even the step-up; Continue leads through the step-up page with her mark.
		ret = b.asked(harborURL("state", "s2"))
		if u := location(t, b.send("GET", "/login/resume?return="+url.QueryEscape(ret), nil)); u.String() != noResume(ret) {
			t.Errorf("own session, GET /login/resume: %s", u)
		}
		page = body(b.send("GET", loginPage(ret), nil))
		isChoice(t, page, ret)
		if strings.Contains(page, "/login/choose") {
			t.Error("a session card for the remembered user")
		}
		if u := location(t, b.send("GET", harborURL("prompt", "none", "state", "s2"), nil)); u.Query().Get("error") != "account_selection_required" || u.Query().Get("state") != "s2" {
			t.Errorf("prompt=none, signed in: %s", u)
		}
		u := location(t, b.send("POST", "/login/continue", url.Values{"return": {ret}, "csrf": {match(t, reContinue, page)}}))
		if u.Path != "/login/mfa" {
			t.Fatalf("Continue with a session: %s", u)
		}
		target = u.Query().Get("return")
		if !strings.Contains(target, oidc.ChoiceParam+"=") {
			t.Fatalf("step-up target without a mark: %s", target)
		}
		if loc := b.send("GET", u.String(), nil).Header.Get("Location"); loc != target {
			t.Fatalf("step-up page: %s", loc)
		}
		b.code(target)
		if n := len(f.events(t, "remember.resume")); n != 1 {
			t.Errorf("%d resumes recorded", n)
		}
	})
}

// TestChoiceSessionCard: nothing remembered; the plain sign-in page when nothing can be offered,
// the sign-in adding the mark; then bob's session card, its token, and the card after the
// session ended.
func TestChoiceSessionCard(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		b := f.browser(t)

		ret := b.asked(harborURL())
		isSignInPage(t, body(b.send("GET", loginPage(ret), nil)))
		target := marked(t, b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ret}}), ret)
		b.code(target)

		ret = b.asked(harborURL("state", "s2"))
		page := body(b.send("GET", loginPage(ret), nil))
		isChoice(t, page, ret)
		if !strings.Contains(page, `aria-label="Continue as bob"`) || strings.Contains(page, "Forget") || strings.Contains(page, "/login/continue") {
			t.Fatalf("session card: %s", page)
		}
		token := match(t, reChoose, page)
		if resp := b.send("POST", "/login/choose", url.Values{"return": {ret}}); resp.StatusCode != 403 || resp.Header.Get("Location") != "" {
			t.Errorf("without token: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := b.send("POST", "/login/choose", url.Values{"return": {ret}, "csrf": {token}}, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}
		b.code(marked(t, b.send("POST", "/login/choose", url.Values{"return": {ret}, "csrf": {token}}), ret))

		// A target that does not ask is passed on unchanged.
		wiki := authorizeURL()
		if loc := b.send("POST", "/login/choose", url.Values{"return": {wiki}, "csrf": {token}}).Header.Get("Location"); loc != noResume(wiki) {
			t.Errorf("wiki without a session: %s", loc)
		}

		// The session ends while the card is shown: back to the sign-in page, no mark.
		ret = b.asked(harborURL("state", "s3"))
		page = body(b.send("GET", loginPage(ret), nil))
		token = match(t, reChoose, page)
		if resp := b.send("POST", "/logout", url.Values{"return": {ret}, "csrf": {csrfToken(b.value(cookieName))}}); resp.StatusCode != 303 {
			t.Fatalf("sign-out: %d", resp.StatusCode)
		}
		if loc := b.send("POST", "/login/choose", url.Values{"return": {ret}, "csrf": {token}}).Header.Get("Location"); loc != noResume(ret) {
			t.Errorf("after the session ended: %s", loc)
		}

		// A session for My profile only: nothing to offer.
		other := f.browser(t)
		other.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/profile/"}})
		isSignInPage(t, body(other.send("GET", loginPage(other.asked(harborURL())), nil)))
	})
}

// TestChoiceAnotherAccount: "Another account", its Back chip and the flow's chips keeping
// another=1; without "Remember me" alice stays remembered and both cards are offered next; with
// it bob becomes the remembered account.
func TestChoiceAnotherAccount(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		b := f.browser(t)
		b.remember("alice", authorizeURL()) // remembered, holding a session for wiki
		wikiCookie := b.value(cookieName)

		ret := b.asked(harborURL())
		page := body(b.send("GET", loginPage(ret), nil))
		another := match(t, reAnother, page)
		page = body(b.send("GET", another, nil))
		back := match(t, reChip, page)
		if back != noResume(ret) || !strings.Contains(page, `<span class="chip-name">Back</span>`) || strings.Contains(page, "/login/continue") ||
			!strings.Contains(page, `name="login"`) || !strings.Contains(page, `<input type="hidden" name="another" value="1">`) {
			t.Fatalf("Another account: %s", page)
		}
		if !strings.Contains(body(b.send("GET", back, nil)), `aria-label="Continue as alice"`) {
			t.Error("Back does not show the account choice")
		}
		// A forced page without another=1 has no chip.
		if page := body(b.send("GET", "/login?prompt=login&return="+url.QueryEscape(ret), nil)); strings.Contains(page, `class="chip"`) || strings.Contains(page, "/login/continue") {
			t.Errorf("forced page: %s", page)
		}
		// A failed passkey on "Another account" keeps the page: Back, no card; a forced page without
		// another=1 stays forced (no card, no chip).
		failed := func(extra url.Values) string {
			form := url.Values{"state": {"x"}, "credential": {`{"id":"x"}`}, "return": {ret}, "prompt": {"login"}}
			for k, v := range extra {
				form[k] = v
			}
			resp := b.send("POST", "/login/passkey", form)
			if resp.StatusCode != 401 {
				t.Fatalf("failed passkey: %d", resp.StatusCode)
			}
			return body(resp)
		}
		if page := failed(url.Values{"another": {"1"}}); match(t, reChip, page) != noResume(ret) || strings.Contains(page, "/login/continue") ||
			!strings.Contains(page, `<input type="hidden" name="another" value="1">`) {
			t.Errorf("failed passkey on Another account: %s", page)
		}
		if page := failed(nil); strings.Contains(page, `class="chip"`) || strings.Contains(page, "/login/continue") {
			t.Errorf("failed passkey on a forced page: %s", page)
		}
		// The name, then the password page's chip keeps another=1; that page has the Back chip again.
		u := location(t, b.send("POST", "/login", url.Values{"login": {"bob"}, "return": {ret}, "prompt": {"login"}, "another": {"1"}}))
		page = body(b.send("GET", u.String(), nil))
		chip := match(t, reChip, page)
		if chip != backToLogin(ret, true, true) || !strings.Contains(chip, "&another=1") {
			t.Fatalf("password page chip: %s", chip)
		}
		page = body(b.send("GET", chip, nil))
		if match(t, reChip, page) != noResume(ret) || strings.Contains(page, "/login/continue") {
			t.Errorf("back from the password page: %s", page)
		}
		// bob's password, without "Remember me": the mark for bob, a code; alice's wiki session
		// ended, her remembered sign-in kept.
		resp := b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ret}, "prompt": {"login"}, "another": {"1"}})
		b.code(marked(t, resp, ret))
		cookie := b.value(cookieName)
		if f.userOf(t, cookie).Username != "bob" || f.holds(t, wikiCookie, f.wiki.ID.String()) || f.holds(t, cookie, f.wiki.ID.String()) ||
			f.rememberedRows(t) != 1 || b.value(rememberCookieName) == "" {
			t.Errorf("after bob's sign-in: remembered %d", f.rememberedRows(t))
		}
		// The next request: alice's card with ×, then bob's, then Another account.
		ret = b.asked(harborURL("state", "s2"))
		page = body(b.send("GET", loginPage(ret), nil))
		isChoice(t, page, ret)
		a, s, o := strings.Index(page, `aria-label="Continue as alice"`), strings.Index(page, `aria-label="Continue as bob"`), strings.Index(page, `class="another"`)
		if a < 0 || s < a || o < s || strings.Count(page, "Forget") != 1 {
			t.Fatalf("two cards: %s", page)
		}
		// Another account with "Remember me": bob becomes the remembered account.
		resp = b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ret}, "prompt": {"login"}, "another": {"1"},
			"remember": {"1"}, "remember_key": {b.spki()}})
		b.code(marked(t, resp, ret))
		var row auth.Remembered
		if err := gdb.Take(&row).Error; err != nil || row.UserID != f.users["bob"].ID || f.rememberedRows(t) != 1 {
			t.Fatalf("remembered: %+v %v", row, err)
		}
		ret = b.asked(harborURL("state", "s3"))
		page = body(b.send("GET", loginPage(ret), nil))
		if !strings.Contains(page, `aria-label="Forget bob on this browser"`) || strings.Contains(page, "alice") || strings.Contains(page, "/login/choose") {
			t.Errorf("bob remembered: %s", page)
		}
	})
}

// TestChoiceForgetAndForced: × on the account choice leaves the plain sign-in page, whose sign-in
// carries the mark; a forced request shows no choice and is not asked after its sign-in.
func TestChoiceForgetAndForced(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		harbor := withHarbor(t, f)
		b := f.browser(t)
		b.remember("alice", authorizeURL())
		cookie := b.value(cookieName)
		// alice holds sessions for the wiki and for Harbor.
		b.continueTo(b.asked(harborURL("state", "s0")))
		cookie = b.value(cookieName)
		if !f.holds(t, cookie, f.wiki.ID.String()) || !f.holds(t, cookie, harbor.ID.String()) {
			t.Fatal("alice without both sessions")
		}

		ret := b.asked(harborURL())
		page := body(b.send("GET", loginPage(ret), nil))
		if loc := b.send("POST", "/login/forget", url.Values{"return": {ret}, "csrf": {match(t, reForget, page)}}).Header.Get("Location"); loc != noResume(ret) {
			t.Fatalf("×: %s", loc)
		}
		if f.rememberedRows(t) != 0 || f.holds(t, cookie, f.wiki.ID.String()) || f.holds(t, cookie, harbor.ID.String()) {
			t.Error("× left alice's sign-ins")
		}
		isSignInPage(t, body(b.send("GET", noResume(ret), nil)))
		b.code(marked(t, b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}}), ret))

		// max_age=0: the forced page, no card, no chip; the sign-in's mark ends the choice.
		other := f.browser(t)
		other.remember("alice", "/profile/")
		u := location(t, other.send("GET", harborURL("max_age", "0"), nil))
		ret = u.Query().Get("return")
		if u.Path != "/login" || u.Query().Get("prompt") != "login" || strings.Contains(ret, "max_age") || strings.Contains(u.String(), oidc.ChoiceParam) {
			t.Fatalf("forced: %s", u)
		}
		page = body(other.send("GET", u.String(), nil))
		if strings.Contains(page, "/login/continue") || strings.Contains(page, `class="chip"`) || strings.Contains(page, `class="another"`) {
			t.Errorf("forced page: %s", page)
		}
		other.code(marked(t, other.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}, "prompt": {"login"}}), ret))
	})
}

// TestChoiceStepUpAndRefusal: after Continue the step-up keeps the mark and is asked once; the
// enrolment page's link and the refusal page's sign-out keep it too.
func TestChoiceStepUpAndRefusal(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		harbor := withHarbor(t, f)
		bb := f.browser(t)
		bobRet := bb.asked(harborURL("state", "bob"))
		target := marked(t, bb.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {bobRet}}), bobRet)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		secret, _ := f.enrolTOTP(t, b.value(cookieName))
		b.restart()
		setSecondFactors(t, f.dir, "totp")
		on := true
		if _, err := f.dir.UpdateClient(context.Background(), directory.System, harbor.ID, directory.ClientPatch{RequireSecondFactor: &on}); err != nil {
			t.Fatal(err)
		}

		ret := b.asked(harborURL())
		page := body(b.send("POST", "/login/continue", url.Values{"return": {ret}, "csrf": {match(t, reContinue, body(b.send("GET", loginPage(ret), nil)))}}))
		aliceTarget := match(t, reReturn, page)
		challenge, id := match(t, reChallenge, page), match(t, reID, page)
		if loc := b.send("POST", "/login/resume", url.Values{"return": {aliceTarget}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}}).Header.Get("Location"); loc != aliceTarget {
			t.Fatalf("resume: %s", loc)
		}
		u := location(t, b.send("GET", aliceTarget, nil))
		stepUp := u.Query().Get("return")
		if u.Path != "/login/mfa" || !sameQuery(stepUp, aliceTarget) {
			t.Fatalf("step-up: %s", u)
		}
		resp := b.send("POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}, "return": {stepUp}})
		if loc := resp.Header.Get("Location"); loc != stepUp {
			t.Fatalf("after the code: %d %s", resp.StatusCode, loc)
		}
		b.code(stepUp)

		// bob, without a second factor, signed in before Harbor required one: the enrolment
		// page's link keeps his mark.
		resp = bb.send("GET", target, nil)
		page = body(resp)
		tu, _ := url.Parse(target)
		mark := url.QueryEscape(oidc.ChoiceParam + "=" + tu.Query().Get(oidc.ChoiceParam))
		markOf := func(target string) string {
			tu, _ := url.Parse(target)
			return url.QueryEscape(oidc.ChoiceParam + "=" + tu.Query().Get(oidc.ChoiceParam))
		}
		if resp.StatusCode != 403 || !strings.Contains(page, `href="/login?enrol=second-factor&amp;return=`) || !strings.Contains(page, mark) {
			t.Errorf("enrolment page: %d %s", resp.StatusCode, page)
		}

		// The enrolment link to its end: bob's password, an authenticator, his recovery codes,
		// whose Return carries a mark for him and issues a code.
		link := html.UnescapeString(match(t, regexp.MustCompile(`href="(/login\?enrol=second-factor[^"]*)"`), page))
		lu, _ := url.Parse(link)
		resp = bb.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "enrol": {"second-factor"}, "return": {lu.Query().Get("return")}})
		if loc := resp.Header.Get("Location"); loc == "/login/code" { // the mailed confirm code first
			resp = bb.send("POST", "/login/code", url.Values{"code": {f.lastCode(t)}})
		}
		if loc := resp.Header.Get("Location"); loc == "/login/enrol" {
			resp = bb.send("POST", "/login/enrol", url.Values{"choice": {"totp"}})
		}
		if loc := resp.Header.Get("Location"); loc != "/login/enrol/totp" {
			t.Fatalf("enrolment: %d %s", resp.StatusCode, loc)
		}
		page = body(bb.send("GET", "/login/enrol/totp", nil))
		key := strings.ReplaceAll(match(t, regexp.MustCompile(`<code>([A-Z2-7 ]+)</code>`), page), " ", "")
		resp = bb.send("POST", "/login/enrol/totp", url.Values{"state": {match(t, regexp.MustCompile(`name="state" value="([^"]+)"`), page)},
			"code": {totpCode(t, key, 0)}})
		page = body(resp)
		done := html.UnescapeString(match(t, regexp.MustCompile(`class="button[^"]*" href="(/oauth2/authorize[^"]*)"`), page))
		if resp.StatusCode != 200 || !strings.Contains(done, oidc.ChoiceParam+"=") {
			t.Fatalf("recovery codes: %d %s", resp.StatusCode, page)
		}
		bb.code(done)
		target = done

		// Refused by the gate: the sign-out keeps the mark and lands on the sign-in page for it.
		setSecondFactors(t, f.dir)
		if _, err := f.dir.UpdateClient(context.Background(), directory.System, harbor.ID, directory.ClientPatch{RequireSecondFactor: new(bool)}); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.RemoveClientPrincipal(context.Background(), directory.System, harbor.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		mark = markOf(target)
		resp = bb.send("GET", target, nil)
		page = body(resp)
		if resp.StatusCode != 403 || !strings.Contains(page, ">Sign out</a>") || strings.Count(page, mark) < 2 {
			t.Fatalf("refusal: %d %s", resp.StatusCode, page)
		}
		if loc := bb.send("POST", "/logout", url.Values{"return": {target}, "csrf": {csrfToken(bb.value(cookieName))}}).Header.Get("Location"); loc != noResume(target) {
			t.Errorf("sign-out: %s", loc)
		}
	})
}

// TestChoiceNoMarkFromAuthorize: whatever the browser holds, no response of the authorization
// endpoint carries a mark (oidc › Account choice for authorization).
func TestChoiceNoMarkFromAuthorize(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		b := f.browser(t)
		check := func(name string) {
			t.Helper()
			for _, req := range []string{harborURL(), harborURL("prompt", "none"), harborURL("max_age", "0"), harborURL("prompt", "login"),
				authorizeURL("prompt", "select_account")} {
				resp := b.send("GET", req, nil)
				if loc := resp.Header.Get("Location"); strings.Contains(loc, oidc.ChoiceParam) || strings.Contains(body(resp), oidc.ChoiceParam) {
					t.Errorf("%s: %s carries a mark: %s", name, req, loc)
				}
			}
		}
		check("no cookies")
		b.remember("alice", authorizeURL())
		check("wiki session and remembered")
		ret := b.asked(harborURL())
		b.send("POST", "/login/forget", url.Values{"return": {ret}, "csrf": {match(t, reForget, body(b.send("GET", loginPage(ret), nil)))}})
		b.code(marked(t, b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}}), ret))
		check("Harbor session")
		// A mark from alice's answer is refused for bob's session in Harbor.
		ret2 := b.asked(harborURL("state", "s2"))
		page := body(b.send("GET", loginPage(ret2), nil))
		aliceTarget := marked(t, b.send("POST", "/login/choose", url.Values{"return": {ret2}, "csrf": {match(t, reChoose, page)}}), ret2)
		bob := f.browser(t)
		bob.code(marked(t, bob.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ret2}}), ret2))
		if u := location(t, bob.send("GET", aliceTarget, nil)); u.Path != "/login" || strings.Contains(u.String(), oidc.ChoiceParam) {
			t.Errorf("alice's mark in bob's browser: %s", u)
		}
	})
}

// TestChoiceThemed: the account choice under a theme with a message: its heading, accent and
// logo as on /login, under the same Content-Security-Policy, and not the message.
func TestChoiceThemed(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		s := func(v string) *string { return &v }
		if _, err := f.dir.UpdateTheme(context.Background(), directory.System, directory.DefaultSettingsID, directory.ThemePatch{
			Heading: s("Sign in to ACME"), Message: s("Use your company account."), Accent: s("#0b5cad")}); err != nil {
			t.Fatal(err)
		}
		b := f.browser(t)
		b.remember("alice", "/profile/")
		ret := b.asked(harborURL())
		resp := b.send("GET", loginPage(ret), nil)
		page := body(resp)
		isChoice(t, page, ret)
		plain := f.browser(t).send("GET", "/login?return=%2Fprofile%2F", nil)
		plainPage := body(plain)
		if !strings.Contains(page, "<h1>Sign in to ACME</h1>") || strings.Contains(page, "Use your company account.") ||
			!strings.Contains(plainPage, "Use your company account.") || !strings.Contains(page, `href="/theme/`) ||
			resp.Header.Get("Content-Security-Policy") != plain.Header.Get("Content-Security-Policy") {
			t.Errorf("themed choice: %s", page)
		}
	})
}

// TestChoiceLastAnswerWins: alice's Continue leads to the password page (not resumable) with her
// mark; she goes back and signs in as bob through "Another account": the completion replaces the
// mark with bob's, and the request issues bob's code.
func TestChoiceLastAnswerWins(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		b.restart()
		if err := gdb.Table("directory_objects").Where("id = ?", f.users["alice"].ID).Update("email_verified", false).Error; err != nil {
			t.Fatal(err)
		}
		ret := b.asked(harborURL())
		resp := b.send("POST", "/login/continue", url.Values{"return": {ret}, "csrf": {match(t, reContinue, body(b.send("GET", loginPage(ret), nil)))}})
		u := location(t, resp)
		aliceTarget := u.Query().Get("return")
		if u.Path != "/login/password" || !strings.Contains(aliceTarget, oidc.ChoiceParam) {
			t.Fatalf("Continue, not resumable: %s", u)
		}
		chip := match(t, reChip, body(b.send("GET", u.String(), nil)))
		page := body(b.send("GET", chip, nil))
		isChoice(t, page, aliceTarget)
		page = body(b.send("GET", match(t, reAnother, page), nil))
		resp = b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {aliceTarget}, "prompt": {"login"}, "another": {"1"}})
		bobTarget := marked(t, resp, ret)
		if bobTarget == aliceTarget || strings.Count(bobTarget, oidc.ChoiceParam) != 1 {
			t.Errorf("mark not replaced: %s", bobTarget)
		}
		b.code(bobTarget)
		if f.userOf(t, b.value(cookieName)).Username != "bob" {
			t.Error("not bob's browser")
		}
	})
}

// TestChoiceCompletions: the sign-ins that end elsewhere than the password page carry the mark
// too: a code by mail for an account without a password, "Forgot your password?", a passkey alone.
func TestChoiceCompletions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withHarbor(t, f)
		ctx := context.Background()
		if _, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		newPassword := func(b *tab, ret string) {
			t.Helper()
			if loc := b.send("POST", "/login/code", url.Values{"code": {f.lastCode(t)}}).Header.Get("Location"); loc != "/login/password-new" {
				t.Fatalf("code: %s", loc)
			}
			pw := "a fresh horse battery"
			b.code(marked(t, b.send("POST", "/login/password-new", url.Values{"new": {pw}, "repeat": {pw}}), ret))
		}

		// carl, without a password: a code by mail, his new password.
		b := f.browser(t)
		ret := b.asked(harborURL())
		if loc := b.send("POST", "/login", url.Values{"login": {"carl"}, "return": {ret}}).Header.Get("Location"); loc != "/login/code" {
			t.Fatalf("carl: %s", loc)
		}
		newPassword(b, ret)

		// bob forgot his password.
		b = f.browser(t)
		ret = b.asked(harborURL())
		b.send("POST", "/login", url.Values{"login": {"bob"}, "return": {ret}})
		if loc := b.send("POST", "/login/forgot", url.Values{"return": {ret}}).Header.Get("Location"); loc != "/login/code" {
			t.Fatalf("forgot: %s", loc)
		}
		newPassword(b, ret)

		// alice with a passkey alone.
		k := f.addPasskey(t, f.login(t, "alice"))
		setPasskeySignIn(t, f.dir, true)
		b = f.browser(t)
		ret = b.asked(harborURL())
		state, opts := passkeyForm(t, body(b.send("GET", loginPage(ret), nil)))
		b.code(marked(t, b.send("POST", "/login/passkey", url.Values{"state": {state}, "credential": {string(k.Assert(opts, true))}, "return": {ret}}), ret))
	})
}
