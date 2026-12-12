package web

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// implicitConsent is the clients of the tests written before client-consent: implicit, so that they
// keep their meaning (client-consent tasks 3.7); the consent tests create clients that ask.
var implicitConsent = func() *bool { b := true; return &b }()

// The consent page and its post, end to end from /oauth2/authorize (authentication › Consent page,
// theming › Theme of a page; client-consent tasks 5.5).

const notesCB = "https://notes.example.org/cb"

var (
	reConsentCSRF    = regexp.MustCompile(`<form method="post" action="/oauth2/consent" class="consent-answer">\s*<input type="hidden" name="csrf" value="([^"]*)">`)
	reConsentRequest = regexp.MustCompile(`name="request" value="([^"]+)"`)
)

func notesURL(extra ...string) string {
	return authorizeURL(append([]string{"client_id", "notes", "redirect_uri", notesCB}, extra...)...)
}

// withNotes adds the client notes, named Notes, asking for consent and admitting everybody.
func withNotes(t *testing.T, f *oidcFixture, in directory.ClientInput) directory.Client {
	t.Helper()
	no := false
	in.Slug, in.Name, in.ImplicitConsent = "notes", "Notes", &no
	in.GrantTypes, in.RedirectURIs = []string{"authorization_code", "refresh_token"}, []string{notesCB}
	c, _, err := f.dir.CreateClient(context.Background(), directory.System, directory.RootID, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.dir.AddClientPrincipal(context.Background(), directory.System, c.ID, directory.RootID); err != nil {
		t.Fatal(err)
	}
	return c
}

// consentPage gets req in the tab and returns the consent page, its form token and sealed request.
func (b *tab) consentPage(req string) (page, csrf, sealed string) {
	b.t.Helper()
	resp := b.send("GET", req, nil)
	page = body(resp)
	if resp.StatusCode != 200 || !strings.Contains(page, `action="/oauth2/consent"`) {
		b.t.Fatalf("no consent page for %s: %d %s\n%s", req, resp.StatusCode, resp.Header.Get("Location"), page)
	}
	if resp.Header.Get("Content-Security-Policy") != csp {
		b.t.Errorf("consent page CSP %q, want the 403 page's", resp.Header.Get("Content-Security-Policy"))
	}
	return page, match(b.t, reConsentCSRF, page), match(b.t, reConsentRequest, page)
}

func (b *tab) post(csrf, sealed, answer string) *http.Response {
	b.t.Helper()
	form := url.Values{"csrf": {csrf}, "request": {sealed}}
	if answer != "" {
		form.Set("answer", answer)
	}
	return b.send("POST", "/oauth2/consent", form)
}

func (f *oidcFixture) storedConsent(t *testing.T, user string, c directory.Client) string {
	t.Helper()
	got, err := directory.ConsentOf(f.gdb, f.users[user].ID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		return ""
	}
	return strings.Join(got.Scope, " ")
}

// codeAt checks a redirect to cb with a code, state xyz and no mark.
func codeAt(t *testing.T, resp *http.Response, cb string) {
	t.Helper()
	u := location(t, resp)
	if !strings.HasPrefix(u.String(), cb+"?") || u.Query().Get("code") == "" || u.Query().Get("state") != "xyz" || u.Query().Has(oidc.ChoiceParam) {
		t.Fatalf("no code at %s: %s", cb, u)
	}
}

func ptr[T any](v T) *T { return &v }

// TestConsentPage: the page in few words, Allow to a code, covered afterwards, openid alone without
// rows, Deny and a missing or unknown answer.
func TestConsentPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		notes := withNotes(t, f, directory.ClientInput{})
		ctx := context.Background()
		msg := "Use your company account."
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Message: &msg}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.users["alice"].ID, directory.UserPatch{DisplayName: ptr("Alice Smith")}); err != nil {
			t.Fatal(err)
		}
		b := f.browser(t)
		req := notesURL("scope", "openid profile email offline_access")
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		page, csrf, sealed := b.consentPage(req)
		for _, want := range []string{
			"<title>Allow Notes?</title>",
			`<h1 class="visually-hidden">Allow Notes?</h1>`,
			`<span class="visually-hidden">Signing in to Notes</span><span aria-hidden="true">Notes</span>`,
			`<span class="consent-arrow" aria-hidden="true">`,
			`<strong>Alice Smith</strong> <span class="who-sub">alice</span>`,
			`<span aria-hidden="true">Name</span><span class="visually-hidden">Name, username and picture</span>`,
			`<span aria-hidden="true">Email</span><span class="visually-hidden">Email</span>`,
			`<span aria-hidden="true">Stay signed in</span><span class="visually-hidden">Stay signed in while you are away</span>`,
			`<button type="submit" name="answer" value="deny" class="secondary">Deny</button>`,
			`<button type="submit" name="answer" value="allow">Allow</button>`,
			`<details class="account" name="top-menu">`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("no %q in\n%s", want, page)
			}
		}
		if i, j, k := strings.Index(page, ">Name<"), strings.Index(page, ">Email<"), strings.Index(page, ">Stay signed in<"); i >= j || j >= k {
			t.Error("rows out of order")
		}
		for _, no := range []string{msg, "Groups", `class="msg`, `<p class="lede`} {
			if strings.Contains(page, no) {
				t.Errorf("the consent page shows %q", no)
			}
		}
		codeAt(t, b.post(csrf, sealed, "allow"), notesCB)
		if got := f.storedConsent(t, "alice", notes); got != "email offline_access openid profile" {
			t.Errorf("stored %q", got)
		}
		codeAt(t, b.send("GET", notesURL("scope", "openid email"), nil), notesCB)

		// openid alone: band, arrow, card, buttons, no row; Deny, a missing and an unknown answer refuse.
		b2 := f.browser(t)
		req = notesURL("scope", "openid")
		b2.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {req}})
		page, csrf, sealed = b2.consentPage(req)
		if strings.Contains(page, "consent-rows") || !strings.Contains(page, `class="who"`) {
			t.Errorf("openid alone:\n%s", page)
		}
		for _, answer := range []string{"deny", "", "later"} {
			u := location(t, b2.post(csrf, sealed, answer))
			if !strings.HasPrefix(u.String(), notesCB+"?") || u.Query().Get("error") != "access_denied" || u.Query().Get("state") != "xyz" {
				t.Errorf("answer %q: %s", answer, u)
			}
		}
		if f.storedConsent(t, "bob", notes) != "" {
			t.Error("bob's denial stored a consent")
		}
	})
}

// TestConsentPost: an altered seal, one of another key, a post without the browser's session and
// token, and a cross-site post are refused with 403; two tabs: the same user's sign-in elsewhere leads
// back to the request (303), which asks again; another user's refuses (403).
func TestConsentPost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		notes := withNotes(t, f, directory.ClientInput{})
		b := f.browser(t)
		req := notesURL()
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		_, csrf, sealed := b.consentPage(req)
		forbidden := func(name string, resp *http.Response) {
			t.Helper()
			page := body(resp)
			if resp.StatusCode != 403 || !strings.Contains(page, msgFormExpired) {
				t.Errorf("%s: %d\n%s", name, resp.StatusCode, page)
			}
		}
		altered := []byte(sealed)
		altered[len(altered)-3] ^= 1
		forbidden("altered", b.post(csrf, string(altered), "allow"))
		other, err := kek.New(bytes.Repeat([]byte("o"), 32)).Seal(kek.ConsentForm, map[string]string{"r": req}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		forbidden("other key", b.post(csrf, other, "allow"))
		forbidden("no token, no session", f.do(t, "POST", "/oauth2/consent", "", url.Values{"request": {sealed}, "answer": {"allow"}}))
		if resp := b.send("POST", "/oauth2/consent", url.Values{"csrf": {csrf}, "request": {sealed}, "answer": {"allow"}}, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}

		// The same user signs in for wiki in another tab: the token is stale, the session for notes
		// the sealed one: back to the request, which asks again.
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {authorizeURL()}})
		u := location(t, b.post(csrf, sealed, "allow"))
		if u.Path != "/oauth2/authorize" || !sameQuery(u.String(), req) {
			t.Errorf("stale token: %s, want %s", u, req)
		}
		_, csrf2, sealed2 := b.consentPage(u.String())
		// Another user signs in in another tab: 403, nothing stored for either.
		b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {authorizeURL()}})
		forbidden("another user", b.post(csrf2, sealed2, "allow"))
		if f.storedConsent(t, "alice", notes) != "" || f.storedConsent(t, "bob", notes) != "" {
			t.Error("a refused post stored a consent")
		}
	})
}

// TestConsentThemedAnswers: the consent page and the pages answering its post belong to the sealed
// request's client: its theme and band, and the top bar's Sign out carrying its request.
func TestConsentThemedAnswers(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		ctx := context.Background()
		crm, key := f.crm.ID, f.crm.ID.String()
		no := false
		if _, err := f.dir.UpdateClient(ctx, directory.System, crm, directory.ClientPatch{ImplicitConsent: &no, SendGroups: &no}); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddClientPrincipal(ctx, directory.System, crm, directory.RootID); err != nil {
			t.Fatal(err)
		}
		req := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb", "scope", "openid groups")
		b := f.browser(t)
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		page, csrf, sealed := b.consentPage(req)
		if keyOf(page) != key || strings.Contains(page, "Use your company account.") || strings.Contains(page, ">Groups<") ||
			!strings.Contains(page, `<span class="visually-hidden">Signing in to Sales CRM</span><span aria-hidden="true">Sales CRM</span>`) {
			t.Errorf("consent page: theme %q\n%s", keyOf(page), page)
		}
		// Groups switched on while the page is open: the page again, crm's, with Groups and the menu.
		yes := true
		if _, err := f.dir.UpdateClient(ctx, directory.System, crm, directory.ClientPatch{SendGroups: &yes}); err != nil {
			t.Fatal(err)
		}
		resp := b.post(csrf, sealed, "allow")
		page = body(resp)
		signOut := `href="` + html.EscapeString("/logout?return="+url.QueryEscape(req)) + `"`
		if resp.StatusCode != 200 || keyOf(page) != key || !strings.Contains(page, ">Groups<") || !strings.Contains(page, `<details class="account" name="top-menu">`) ||
			!strings.Contains(page, signOut) {
			t.Errorf("page again: %d theme %q, no %s in\n%s", resp.StatusCode, keyOf(page), signOut, page)
		}
		if got, _ := directory.ConsentOf(gdb, f.users["alice"].ID, crm); got != nil {
			t.Error("stored while the scopes grew")
		}
		// The gate refuses meanwhile: crm's 403 page with its band.
		_, csrf, sealed = b.consentPage(req)
		if err := f.dir.RemoveClientPrincipal(ctx, directory.System, crm, directory.RootID); err != nil {
			t.Fatal(err)
		}
		resp = b.post(csrf, sealed, "allow")
		page = body(resp)
		if resp.StatusCode != 403 || keyOf(page) != key || !strings.Contains(page, "No access to Sales CRM") ||
			!strings.Contains(page, `<span class="visually-hidden">Signing in to Sales CRM</span><span aria-hidden="true">Sales CRM</span>`) {
			t.Errorf("refused: %d theme %q\n%s", resp.StatusCode, keyOf(page), page)
		}
		// A forged form names no client: the default theme.
		if page := body(b.post(csrf, "x"+sealed, "allow")); keyOf(page) != "default" {
			t.Errorf("forged: theme %q", keyOf(page))
		}
	})
}

// TestConsentAfterResume: a remembered sign-in resumed for a client never allowed leads to the page.
func TestConsentAfterResume(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		withNotes(t, f, directory.ClientInput{})
		b := f.browser(t)
		b.remember("alice", "/profile/")
		b.restart()
		req := notesURL()
		if u := location(t, b.send("GET", req, nil)); u.Path != "/login" {
			t.Fatalf("authorize: %s", u)
		}
		challenge, id := b.resumePage(req)
		if loc := b.send("POST", "/login/resume", url.Values{"return": {req}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}}).Header.Get("Location"); loc != req {
			t.Fatalf("resume: %s", loc)
		}
		b.consentPage(req)
	})
}

// TestConsentMarkKept: Harbor asks every time and for consent; the mark made at the sign-in travels
// through the consent page, and Allow issues a code without the account choice and without the mark.
func TestConsentMarkKept(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		harbor := withHarbor(t, f)
		no := false
		if _, err := f.dir.UpdateClient(context.Background(), directory.System, harbor.ID, directory.ClientPatch{ImplicitConsent: &no}); err != nil {
			t.Fatal(err)
		}
		b := f.browser(t)
		req := harborURL()
		ret := b.asked(req)
		target := location(t, b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}, "prompt": {"login"}}))
		if !target.Query().Has(oidc.ChoiceParam) {
			t.Fatalf("no mark after the sign-in: %s", target)
		}
		_, csrf, sealed := b.consentPage(target.String())
		codeAt(t, b.post(csrf, sealed, "allow"), harborCB)
	})
}

// TestAllowedApps: GET and DELETE /api/me/consents (profile › Allowed applications): listed with the
// client's id, name and scopes; a client switched to implicit is neither listed nor revocable; Revoke
// ends the grants, keeps the session, and the next authorization asks again; another user's, an
// unknown id and a cross-site request are refused.
func TestAllowedApps(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		notes := withNotes(t, f, directory.ClientInput{})
		b := f.browser(t)
		req := notesURL("scope", "openid email offline_access")
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		_, csrf, sealed := b.consentPage(req)
		code := location(t, b.post(csrf, sealed, "allow")).Query().Get("code")
		resp := f.do(t, "POST", "/oauth2/token", "", url.Values{"grant_type": {"authorization_code"}, "client_id": {"notes"}, "code": {code},
			"redirect_uri": {notesCB}, "code_verifier": {rpVerifier}})
		tok := jsonOf(t, resp)
		if resp.StatusCode != 200 || tok["refresh_token"] == nil {
			t.Fatalf("exchange: %d %v", resp.StatusCode, tok)
		}
		alice := f.login(t, "alice")
		bob := f.login(t, "bob")
		list := func(cookie string) []any {
			t.Helper()
			resp := f.do(t, "GET", "/api/me/consents", cookie, nil)
			var out []any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != 200 {
				t.Fatalf("list: %d %v", resp.StatusCode, err)
			}
			return out
		}
		got := list(alice)
		if len(got) != 1 {
			t.Fatalf("listed %v", got)
		}
		e := got[0].(map[string]any)
		if e["id"] != notes.ID.String() || e["client_id"] != "notes" || e["name"] != "Notes" || e["granted_at"] == nil || e["logo_url"] != nil ||
			jsonText(t, e["scopes"]) != `["email","offline_access","openid"]` {
			t.Errorf("entry %v", e)
		}
		if n := len(list(bob)); n != 0 {
			t.Errorf("bob lists %d", n)
		}
		del := func(cookie, id string, hdr ...string) int {
			t.Helper()
			return f.do(t, "DELETE", "/api/me/consents/"+id, cookie, nil, hdr...).StatusCode
		}
		if s := del(bob, notes.ID.String()); s != 404 {
			t.Errorf("bob's delete: %d", s)
		}
		if s := del(alice, "nope"); s != 404 {
			t.Errorf("unknown id: %d", s)
		}
		if s := del(alice, uuid.NewString()); s != 404 {
			t.Errorf("unknown uuid: %d", s)
		}
		if s := del(alice, notes.ID.String(), "Sec-Fetch-Site", "cross-site"); s != 403 {
			t.Errorf("cross-site: %d", s)
		}
		// Implicit: neither listed nor revocable.
		yes, no := true, false
		if _, err := f.dir.UpdateClient(ctx, directory.System, notes.ID, directory.ClientPatch{ImplicitConsent: &yes}); err != nil {
			t.Fatal(err)
		}
		if n := len(list(alice)); n != 0 {
			t.Errorf("implicit listed: %d", n)
		}
		if s := del(alice, notes.ID.String()); s != 404 {
			t.Errorf("implicit delete: %d", s)
		}
		if _, err := f.dir.UpdateClient(ctx, directory.System, notes.ID, directory.ClientPatch{ImplicitConsent: &no}); err != nil {
			t.Fatal(err)
		}
		// Revoke: the grant ends, the session for notes stays, the next authorization asks.
		if s := del(alice, notes.ID.String()); s != 204 {
			t.Fatalf("revoke: %d", s)
		}
		if f.storedConsent(t, "alice", notes) != "" || len(list(alice)) != 0 {
			t.Error("consent after the revoke")
		}
		resp = f.do(t, "POST", "/oauth2/token", "", url.Values{"grant_type": {"refresh_token"}, "client_id": {"notes"}, "refresh_token": {tok["refresh_token"].(string)}})
		if m := jsonOf(t, resp); resp.StatusCode != 400 || m["error"] != "invalid_grant" {
			t.Errorf("refresh after the revoke: %d %v", resp.StatusCode, m)
		}
		if !f.holds(t, b.value(cookieName), notes.ID.String()) {
			t.Error("the session for notes ended")
		}
		b.consentPage(req)
		if n := len(f.events(t, "consent.revoke")); n != 1 {
			t.Errorf("%d consent.revoke events", n)
		}
	})
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestImplicitConsentAdmin: implicit_consent in the admin API (admin-api › Client administration):
// false unless created with true, recorded in client.create, set by PATCH and audited, an unchanged
// value recording nothing.
func TestImplicitConsentAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		h := baseHost
		admin := f.login("admin")
		events := func(action string) []directory.AuditEvent {
			var evs []directory.AuditEvent
			if err := gdb.Where("action = ?", action).Order("occurred_at, id").Find(&evs).Error; err != nil {
				t.Fatal(err)
			}
			return evs
		}
		create := func(slug string, extra map[string]any) map[string]any {
			in := map[string]any{"client_id": slug, "display_name": slug, "grant_types": []string{"authorization_code"},
				"redirect_uris": []string{"https://" + slug + ".example.org/cb"}}
			for k, v := range extra {
				in[k] = v
			}
			resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", in, admin)
			c := jsonOf(t, resp)
			if resp.StatusCode != 201 {
				t.Fatalf("create %s: %d %v", slug, resp.StatusCode, c)
			}
			return c
		}
		notes := create("notes", nil)
		if notes["implicit_consent"] != false {
			t.Errorf("new client: %v", notes["implicit_consent"])
		}
		if c := create("gitlab", map[string]any{"implicit_consent": true}); c["implicit_consent"] != true {
			t.Errorf("created with true: %v", c["implicit_consent"])
		}
		if evs := events("client.create"); !strings.Contains(evs[len(evs)-1].Detail, `"implicit_consent":true`) {
			t.Errorf("client.create detail: %s", evs[len(evs)-1].Detail)
		}
		obj := "/api/objects/" + notes["id"].(string)
		before := len(events("client.update"))
		resp := f.req("PATCH", h, obj, map[string]any{"implicit_consent": true}, admin)
		if c := jsonOf(t, resp); resp.StatusCode != 200 || c["implicit_consent"] != true {
			t.Fatalf("patch: %d %v", resp.StatusCode, c)
		}
		evs := events("client.update")
		if len(evs) != before+1 || !strings.Contains(evs[len(evs)-1].Detail, `"implicit_consent":[false,true]`) {
			t.Errorf("audit: %d new events", len(evs)-before)
		}
		f.req("PATCH", h, obj, map[string]any{"implicit_consent": true}, admin)
		if n := len(events("client.update")); n != before+1 {
			t.Errorf("unchanged value recorded: %d new events", n-before)
		}
		if c := jsonOf(t, f.req("GET", h, obj, nil, admin)); c["implicit_consent"] != true {
			t.Errorf("GET after patch: %v", c["implicit_consent"])
		}
	})
}

// TestConsentExpiredForm: a page left open for 61 minutes, answered with a matching token, leads back
// to the sealed request (303), max_age kept, without the mark; nothing is stored.
func TestConsentExpiredForm(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		notes := withNotes(t, f, directory.ClientInput{})
		b := f.browser(t)
		req := notesURL("max_age", "86400")
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		_, csrf, sealed := b.consentPage(req)
		// The same form as sealed 61 minutes ago (valid for 60), its request carrying a mark.
		var form map[string]any
		if err := testKeys.Open(kek.ConsentForm, sealed, &form); err != nil {
			t.Fatal(err)
		}
		form["r"] = form["r"].(string) + "&" + oidc.ChoiceParam + "=mark"
		old, err := testKeys.Seal(kek.ConsentForm, form, oidc.ConsentFormTTL-61*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		for _, answer := range []string{"allow", "deny"} {
			resp := b.post(csrf, old, answer)
			u := location(t, resp)
			if resp.StatusCode != 303 || u.Path != "/oauth2/authorize" || u.Query().Get("max_age") != "86400" || u.Query().Has(oidc.ChoiceParam) {
				t.Errorf("%s on an expired form: %d %s", answer, resp.StatusCode, u)
			}
		}
		if f.storedConsent(t, "alice", notes) != "" {
			t.Error("an expired form stored a consent")
		}
	})
}

// TestConsentReplayedElsewhere: alice's sealed form posted from bob's browser, which holds no session
// for notes and its own form token: Allow leads to the sign-in, Deny answers access_denied on the
// registered redirect URI; nothing is stored.
func TestConsentReplayedElsewhere(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		notes := withNotes(t, f, directory.ClientInput{})
		a := f.browser(t)
		req := notesURL()
		a.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {req}})
		_, _, sealed := a.consentPage(req)
		b := f.browser(t)
		b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/profile/"}})
		csrf := csrfToken(b.value(cookieName))
		if u := location(t, b.post(csrf, sealed, "allow")); u.Path != "/login" {
			t.Errorf("allow: %s, want the sign-in", u)
		}
		u := location(t, b.post(csrf, sealed, "deny"))
		if !strings.HasPrefix(u.String(), notesCB+"?") || u.Query().Get("error") != "access_denied" || u.Query().Get("state") != "xyz" {
			t.Errorf("deny: %s", u)
		}
		if f.storedConsent(t, "alice", notes) != "" || f.storedConsent(t, "bob", notes) != "" {
			t.Error("a replayed form stored a consent")
		}
	})
}
