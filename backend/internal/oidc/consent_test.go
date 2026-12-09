package oidc

import (
	"bytes"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// The consent step and the check at use (oidc › Consent, Consent at use; client-consent tasks 3.8, 4.2).

var off = func() *bool { b := false; return &b }()

// asking creates a client that asks for consent, admitting everybody, allowed refresh tokens.
func (f *fx) asking(slug string, in directory.ClientInput) directory.Client {
	f.t.Helper()
	in.Slug, in.Name, in.ImplicitConsent = slug, strings.ToUpper(slug[:1])+slug[1:], off
	if in.GrantTypes == nil {
		in.GrantTypes = []string{"authorization_code", "refresh_token"}
	}
	in.RedirectURIs = []string{"https://" + slug + ".example.org/cb"}
	in.Confidential = true
	c, _ := f.client(in)
	f.must(f.dir.AddClientPrincipal(ctx, directory.System, c.ID, directory.RootID))
	return c
}

// stored is alice's stored consent to c, "" for none.
func (f *fx) stored(c directory.Client) string {
	f.t.Helper()
	got, err := directory.ConsentOf(f.gdb, f.alice.ID, c.ID)
	f.must(err)
	if got == nil {
		return ""
	}
	return strings.Join(got.Scope, " ")
}

// page asks for the consent page of q and fails unless it is one, showing want.
func (f *fx) page(q url.Values, sess *auth.Session, want string) Result {
	f.t.Helper()
	res := f.decide(q, sess)
	if res.Outcome != Consent || strings.Join(res.Scopes, " ") != want || res.Form == "" {
		f.t.Fatalf("want the consent page showing %q: %+v", want, res)
	}
	return res
}

// answer posts the consent form of page with a matching form token from the browser of sess.
func (f *fx) answer(page Result, sess *auth.Session, answer string) (Result, error) {
	return f.s.Answer(ctx, page.Form, true, anyApp(sess), answer)
}

func (f *fx) allow(page Result, sess *auth.Session) Result {
	f.t.Helper()
	res, err := f.answer(page, sess, "allow")
	f.must(err)
	return res
}

func isCode(t *testing.T, name string, res Result) {
	t.Helper()
	if res.Outcome != Redirect || queryOf(t, res.URL).Get("code") == "" {
		t.Errorf("%s: %+v, want a code", name, res)
	}
	noMark(t, name, res)
}

func (f *fx) grants() int64 {
	var n int64
	f.must(f.gdb.Model(&grant{}).Count(&n).Error)
	return n
}

// TestConsentAsked: first authorization asks, Allow stores and issues the code, covered requests are
// not asked again, more scopes ask with every row, and a scope not effective is neither shown nor stored.
func TestConsentAsked(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		p := f.page(request(notes, "scope", "openid profile email"), sess, "openid profile email")
		if f.grants() != 0 {
			t.Error("a grant before the answer")
		}
		isCode(t, "allowed", f.allow(p, sess))
		if got := f.stored(notes); got != "email openid profile" {
			t.Errorf("stored %q", got)
		}
		// Another browser, a new session: covered, no page.
		_, other := f.login("")
		isCode(t, "covered", f.decide(request(notes, "scope", "openid email"), other))
		// More scopes ask again, with every effective scope.
		p = f.page(request(notes, "scope", "openid email offline_access"), other, "openid email offline_access")
		isCode(t, "more", f.allow(p, other))
		if got := f.stored(notes); got != "email offline_access openid profile" {
			t.Errorf("after more: %q", got)
		}
		// Unknown scopes and groups (not sent) change nothing.
		isCode(t, "calendar", f.decide(request(notes, "scope", "openid calendar"), other))
		if n := len(f.events("consent.grant")); n != 2 {
			t.Errorf("%d consent.grant events, want 2", n)
		}
	})
}

func (f *fx) events(action string) []directory.AuditEvent {
	f.t.Helper()
	var evs []directory.AuditEvent
	f.must(f.gdb.Where("action = ?", action).Find(&evs).Error)
	return evs
}

// TestConsentGroups: groups is shown and stored only while the client sends groups; switching it on
// asks, refuses a refresh of the old grant, and a page open across the switch shows Groups again on
// Allow without storing anything.
func TestConsentGroups(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		crm := f.asking("crm", directory.ClientInput{SendGroups: off})
		_, sess := f.login("")
		q := request(crm, "scope", "openid groups offline_access")
		p := f.page(q, sess, "openid offline_access")
		res := f.allow(p, sess)
		isCode(t, "allowed", res)
		if got := f.stored(crm); got != "offline_access openid" {
			t.Errorf("stored %q", got)
		}
		tr, err := f.exchange(crm, queryOf(t, res.URL).Get("code"), verifier)
		f.must(err)
		// A page opened before the switch, answered after it.
		open := f.page(request(crm, "scope", "openid groups offline_access", "prompt", "consent"), sess, "openid offline_access")
		yes := true
		crm, err = f.dir.UpdateClient(ctx, directory.System, crm.ID, directory.ClientPatch{SendGroups: &yes})
		f.must(err)
		before := f.grants()
		again := f.allow(open, sess)
		if again.Outcome != Consent || strings.Join(again.Scopes, " ") != "openid groups offline_access" {
			t.Errorf("scopes grew while open: %+v", again)
		}
		if f.stored(crm) != "offline_access openid" || f.grants() != before {
			t.Errorf("stored %q, grants %d (before %d)", f.stored(crm), f.grants(), before)
		}
		// The old grant is now effectively openid groups offline_access: refused, kept.
		if _, err := f.refresh(crm, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after groups switched on: %v", err)
		}
		if f.grants() != before {
			t.Error("the refused refresh ended its grant")
		}
		f.page(q, sess, "openid groups offline_access")
	})
}

// TestConsentDeny: Deny, a missing and an unknown answer redirect with access_denied and the state,
// store nothing and keep an earlier consent; a Deny with the session ended still answers so.
func TestConsentDeny(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		for _, a := range []string{"deny", "", "maybe"} {
			p := f.page(request(notes), sess, "openid")
			res, err := f.answer(p, sess, a)
			f.must(err)
			if res.Outcome != Redirect || !strings.HasPrefix(res.URL, notes.RedirectURIs[0]+"?") {
				t.Fatalf("answer %q: %+v", a, res)
			}
			redirectErr(t, "answer "+a, res, "access_denied")
			if q := queryOf(t, res.URL); q.Get("iss") != issuer {
				t.Errorf("answer %q: no iss: %s", a, res.URL)
			}
			if f.stored(notes) != "" || f.grants() != 0 {
				t.Errorf("answer %q stored something", a)
			}
		}
		// Ended session: still access_denied, not a sign-in.
		p := f.page(request(notes), sess, "openid")
		res, err := f.s.Answer(ctx, p.Form, true, anyApp(nil), "deny")
		f.must(err)
		redirectErr(t, "deny after the session ended", res, "access_denied")
		// An earlier consent stays.
		isCode(t, "allow", f.allow(f.page(request(notes), sess, "openid"), sess))
		res, err = f.answer(f.page(request(notes, "prompt", "consent"), sess, "openid"), sess, "deny")
		f.must(err)
		redirectErr(t, "deny under prompt=consent", res, "access_denied")
		if f.stored(notes) != "openid" {
			t.Errorf("deny took the consent away: %q", f.stored(notes))
		}
	})
}

// TestConsentPrompt: the prompt table of design.md Decision 6, and the precedence of prompt=none's
// errors (Decision 3).
func TestConsentPrompt(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		// Missing: page; none: consent_required; none with no session: login_required.
		f.page(request(notes), sess, "openid")
		redirectErr(t, "none, missing", f.decide(request(notes, "prompt", "none"), sess), "consent_required")
		redirectErr(t, "none, no session", f.decide(request(notes, "prompt", "none"), nil), "login_required")
		redirectErr(t, "none consent", f.decide(request(notes, "prompt", "none consent"), sess), "invalid_request")
		toLogin(t, "login consent", f.decide(request(notes, "prompt", "login consent"), sess), true)
		// Not admitted: the gate, never the page.
		f.list(notes)
		if res := f.decide(request(notes), sess); res.Outcome != Denied {
			t.Errorf("not admitted: %+v", res)
		}
		redirectErr(t, "none, not admitted", f.decide(request(notes, "prompt", "none"), sess), "access_denied")
		f.list(notes, directory.RootID)
		// Covered: code; prompt=consent asks anyway, and its Allow issues a code without a second page,
		// storing and recording nothing.
		isCode(t, "allow", f.allow(f.page(request(notes), sess, "openid"), sess))
		isCode(t, "covered", f.decide(request(notes), sess))
		isCode(t, "none, covered", f.decide(request(notes, "prompt", "none"), sess))
		events := len(f.events("consent.grant"))
		p := f.page(request(notes, "prompt", "consent"), sess, "openid")
		isCode(t, "allow under prompt=consent", f.allow(p, sess))
		if n := len(f.events("consent.grant")); n != events || f.stored(notes) != "openid" {
			t.Errorf("prompt=consent Allow recorded %d events, stored %q", n-events, f.stored(notes))
		}
		// Implicit: never asked, nothing stored; the admin client neither.
		for _, extra := range [][]string{nil, {"prompt", "consent"}} {
			isCode(t, "implicit", f.decide(request(f.wiki, extra...), sess))
			if got, _ := directory.ConsentOf(f.gdb, f.alice.ID, f.wiki.ID); got != nil {
				t.Error("consent stored for an implicit client")
			}
		}
		if asksConsent(f.wiki) || asksConsent(*f.s.admin) {
			t.Error("implicit or admin client asks")
		}
		// Switched to implicit and back: the consent stays and counts.
		yes, no := true, false
		_, err := f.dir.UpdateClient(ctx, directory.System, notes.ID, directory.ClientPatch{ImplicitConsent: &yes})
		f.must(err)
		_, err = f.dir.UpdateClient(ctx, directory.System, notes.ID, directory.ClientPatch{ImplicitConsent: &no})
		f.must(err)
		isCode(t, "switched and back", f.decide(request(notes), sess))
	})
}

// TestConsentAdminClient: the built-in admin client never asks.
func TestConsentAdminClient(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.adminLogin("")
		res := f.decide(request(*f.s.admin), sess)
		if res.Outcome == Consent {
			t.Errorf("admin client asked: %+v", res)
		}
	})
}

// TestConsentAfterUpgrade: a session short of the requirement steps up first; the page comes after.
func TestConsentAfterUpgrade(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		f.setSecondFactors(directory.MethodTOTP)
		f.addTOTP()
		pwd := f.withFactors(sess, "pwd", "password")
		if res := f.decide(request(notes), pwd); res.Outcome != StepUp {
			t.Errorf("short session: %+v, want the step-up", res)
		}
		mfa := f.withFactors(sess, "pwd otp mfa", "password totp")
		f.page(request(notes), mfa, "openid")
	})
}

// TestConsentForm: the seal binds the request (max_age and mark included), the session and the
// scopes; a forged, truncated, other-key or other-purpose seal and another session are refused; an
// expired seal and a stale token with the session unchanged lead back to the request without the mark.
func TestConsentForm(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		yes := true
		harbor := f.asking("harbor", directory.ClientInput{AskEveryTime: &yes})
		_, sess := f.login("")
		q := f.marked(request(harbor, "max_age", "86400"), f.alice)
		p := f.page(q, sess, "openid")
		var form consentForm
		f.must(f.s.keys.Open(kek.ConsentForm, p.Form, &form))
		fq := queryOf(t, form.Request)
		if fq.Get("max_age") != "86400" || fq.Get(ChoiceParam) != q.Get(ChoiceParam) || fq.Get("client_id") != "harbor" ||
			form.Session != sess.ID || form.User != f.alice.ID || !slices.Equal(form.Scopes, []string{"openid"}) {
			t.Errorf("sealed %+v", form)
		}

		refused := func(name, sealed string, csrf bool, s *auth.Session) {
			t.Helper()
			res, err := f.s.Answer(ctx, sealed, csrf, anyApp(s), "allow")
			if !errors.Is(err, ErrConsentForm) {
				t.Errorf("%s: %+v, %v; want ErrConsentForm", name, res, err)
			}
		}
		b := []byte(p.Form)
		b[len(b)-5] ^= 1
		refused("altered", string(b), true, sess)
		refused("truncated", p.Form[:len(p.Form)-8], true, sess)
		refused("empty", "", true, sess)
		otherKey, _ := kek.New(bytes.Repeat([]byte("o"), 32)).Seal(kek.ConsentForm, form, time.Hour)
		refused("other key", otherKey, true, sess)
		otherPurpose, _ := f.s.keys.Seal(kek.RememberContinue, form, time.Hour)
		refused("other purpose", otherPurpose, true, sess)
		_, bob := f.login("")
		refused("other session", p.Form, true, bob)
		refused("other session, stale token", p.Form, false, bob)
		refused("stale token, sealed session gone", p.Form, false, nil)
		if f.stored(harbor) != "" || f.grants() != 0 {
			t.Fatal("a refused post stored something")
		}

		retry := func(name, sealed string, csrf bool) {
			t.Helper()
			res, err := f.s.Answer(ctx, sealed, csrf, anyApp(sess), "allow")
			f.must(err)
			rq := queryOf(t, res.URL)
			if res.Outcome != Retry || !strings.HasPrefix(res.URL, "/oauth2/authorize?") || rq.Has(ChoiceParam) ||
				rq.Get("max_age") != "86400" || rq.Get("state") != "s1" || res.Request != form.Request {
				t.Errorf("%s: %+v", name, res)
			}
		}
		expired, _ := f.s.keys.Seal(kek.ConsentForm, form, -time.Minute)
		retry("expired", expired, true)
		retry("stale token", p.Form, false)
		if f.stored(harbor) != "" || f.grants() != 0 {
			t.Fatal("a stale post stored something")
		}

		// The mark travels: Allow is answered on it, a code without the account choice, no mark sent.
		isCode(t, "allow on the mark", f.allow(p, sess))
		if f.stored(harbor) != "openid" {
			t.Errorf("stored %q", f.stored(harbor))
		}
	})
}

// TestConsentWhileOpen: Allow re-judges the request now. max_age passing, the session ending and the
// gate refusing are answered as such, storing nothing.
func TestConsentWhileOpen(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		*f.clock = sess.AuthTime.Add(5 * time.Minute)
		p := f.page(request(notes, "scope", "openid email", "max_age", "600"), sess, "openid email")
		*f.clock = sess.AuthTime.Add(15 * time.Minute)
		res := f.allow(p, sess)
		toLogin(t, "max_age passed", res, true)
		if strings.Contains(res.URL, "max_age") {
			t.Errorf("forced target keeps max_age: %s", res.URL)
		}
		*f.clock = sess.AuthTime.Add(time.Minute)
		p = f.page(request(notes), sess, "openid")
		res, err := f.s.Answer(ctx, p.Form, true, anyApp(nil), "allow")
		f.must(err)
		toLogin(t, "session ended", res, false)
		f.list(notes)
		if res := f.allow(p, sess); res.Outcome != Denied {
			t.Errorf("gate refuses: %+v", res)
		}
		if f.stored(notes) != "" || f.grants() != 0 {
			t.Errorf("stored %q, %d grants", f.stored(notes), f.grants())
		}
	})
}

// TestConsentAtUse: the code exchange, refresh, userinfo and introspection need the stored consent of
// the token's client for its scopes, the introspecting caller's setting aside; a refused refresh keeps
// its grant, which works again after Allow; implicit clients never look consents up.
func TestConsentAtUse(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		isCode(t, "allow", f.allow(f.page(request(notes, "scope", "openid email offline_access"), sess, "openid email offline_access"), sess))
		tr := f.tokens(notes, sess, "openid email offline_access")
		if _, err := f.s.UserInfo(ctx, tr.AccessToken); err != nil {
			t.Fatalf("userinfo before the revoke: %v", err)
		}
		// Revoked between code and exchange.
		code := f.code(notes, sess, "openid email")
		actor := directory.Actor{ID: f.alice.ID, Name: f.alice.Username}
		f.must(f.s.RevokeConsent(ctx, actor, f.alice.ID, notes.ID))
		if _, err := f.exchange(notes, code, verifier); errCode(err) != "invalid_grant" {
			t.Errorf("exchange after the revoke: %v", err)
		}
		if f.grants() != 0 {
			t.Errorf("%d grants after the revoke", f.grants())
		}
		if _, err := f.s.UserInfo(ctx, tr.AccessToken); !errors.Is(err, errToken) {
			t.Errorf("userinfo after the revoke: %v", err)
		}
		// Another client, implicit, introspects: inactive.
		if m, err := f.s.Introspect(ctx, f.wiki, tr.AccessToken); err != nil || m != nil {
			t.Errorf("introspection by wiki after the revoke: %v %v", m, err)
		}
		if err := f.s.RevokeConsent(ctx, actor, f.alice.ID, notes.ID); !errors.Is(err, directory.ErrNotFound) {
			t.Errorf("second revoke: %v", err)
		}
		if err := f.s.RevokeConsent(ctx, actor, f.alice.ID, f.wiki.ID); !errors.Is(err, directory.ErrNotFound) {
			t.Errorf("revoke for an implicit client: %v", err)
		}

		// Switched from implicit: wiki's refresh token without consent is refused and kept, and works
		// again after Allow.
		wt := f.tokens(f.wiki, sess, "openid offline_access")
		no := false
		_, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{ImplicitConsent: &no})
		f.must(err)
		wiki, err := f.dir.Client(ctx, f.wiki.ID)
		f.must(err)
		before := f.grants()
		if _, err := f.refresh(wiki, wt.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after the switch: %v", err)
		}
		if m, err := f.s.Introspect(ctx, wiki, wt.RefreshToken); err != nil || m != nil {
			t.Errorf("introspection of the refresh token after the switch: %v %v", m, err)
		}
		if f.grants() != before {
			t.Error("refused refresh ended its grant")
		}
		p := f.page(request(wiki, "scope", "openid offline_access"), sess, "openid offline_access")
		isCode(t, "allow wiki", f.allow(p, sess))
		if _, err := f.refresh(wiki, wt.RefreshToken); err != nil {
			t.Errorf("refresh after Allow: %v", err)
		}
	})
}

// TestConsentNotLookedUp: implicit clients never read consents: with the table gone, their refresh,
// userinfo and introspection still answer.
func TestConsentNotLookedUp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		tr := f.tokens(f.wiki, sess, "openid offline_access")
		f.must(gdb.Exec("DROP TABLE consents").Error)
		next, err := f.refresh(f.wiki, tr.RefreshToken)
		if err != nil {
			t.Fatalf("refresh: %v", err)
		}
		if _, err := f.s.UserInfo(ctx, next.AccessToken); err != nil {
			t.Errorf("userinfo: %v", err)
		}
		if m, err := f.s.Introspect(ctx, f.wiki, next.AccessToken); err != nil || m == nil {
			t.Errorf("introspection: %v %v", m, err)
		}
		isCode(t, "authorize", f.decide(request(f.wiki), sess))
	})
}

// TestConsentAnswerBound: an answer counts only for the session and the user its page was sealed
// for; without a session the request goes to the sign-in, storing nothing.
func TestConsentAnswerBound(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		q := request(notes)
		f.page(q, sess, "openid")
		ans := &answered{shown: []string{"openid"}, session: sess.ID, user: sess.UserID}
		_, other := f.login("")
		otherUser := *sess
		otherUser.UserID = f.bobID(t)
		for name, s := range map[string]*auth.Session{"other session": other, "other user": &otherUser} {
			if _, err := f.s.authorize(ctx, q, anyApp(s), ans); !errors.Is(err, ErrConsentForm) {
				t.Errorf("%s: %v, want ErrConsentForm", name, err)
			}
		}
		res, err := f.s.authorize(ctx, q, anyApp(nil), ans)
		if err != nil || res.Outcome != SignIn {
			t.Errorf("no session: %+v %v, want the sign-in", res, err)
		}
		if f.stored(notes) != "" || f.grants() != 0 {
			t.Error("stored or issued")
		}
		isCode(t, "the sealed session", must(f.s.authorize(ctx, q, anyApp(sess), ans)))
	})
}

// bobID creates a user bob and returns his id.
func (f *fx) bobID(t *testing.T) uuid.UUID {
	t.Helper()
	u, err := f.dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "bob", Email: "bob@example.org", Enabled: true})
	f.must(err)
	return u.ID
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// TestConsentStoreCovers: the union stored is judged inside the code's transaction; one that no
// longer covers the effective scopes (the consent read before was revoked meanwhile) rolls back the
// consent and the code alike.
func TestConsentStoreCovers(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		notes := f.asking("notes", directory.ClientInput{})
		_, sess := f.login("")
		r := &authRequest{client: notes, redirectURI: notes.RedirectURIs[0], scope: "openid profile groups", challenge: strings.Repeat("a", 43)}
		actor := directory.Actor{ID: f.alice.ID, Name: f.alice.Username}
		eff := []string{"openid", "profile", "groups"}
		// Read before: groups stored, the page showed openid profile; the revoke left nothing.
		code, covered, err := f.s.codeWithConsent(ctx, r, sess, actor, []string{"openid", "profile"}, eff)
		if err != nil || covered || code != "" {
			t.Fatalf("not covered: %q %v %v", code, covered, err)
		}
		if f.stored(notes) != "" || f.grants() != 0 || len(f.events("consent.grant")) != 0 {
			t.Error("the rolled-back transaction kept something")
		}
		// Stored still there: the union covers, consent and code are kept.
		f.must(gdb.Transaction(func(tx *gorm.DB) error {
			_, _, err := f.dir.StoreConsent(tx, actor, f.alice.ID, notes.ID, []string{"groups", "openid"})
			return err
		}))
		code, covered, err = f.s.codeWithConsent(ctx, r, sess, actor, []string{"openid", "profile"}, eff)
		if err != nil || !covered || code == "" {
			t.Fatalf("covered: %v %v", covered, err)
		}
		if got := f.stored(notes); got != "groups openid profile" || f.grants() != 1 {
			t.Errorf("stored %q, %d grants", got, f.grants())
		}
	})
}
