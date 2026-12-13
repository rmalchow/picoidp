package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics/metricstest"
)

var ctx = context.Background()

const (
	issuer   = "https://www.idp.acmealias.org"
	password = "correct horse battery staple"
	callback = "https://wiki.example.org/callback"
	adminURL = "https://admin.idp.acmealias.org"
)

type nomail struct{}

// lastCode is the code of the last mail code sent, for the tests that complete a code flow.
var lastCode string

func (nomail) Go(job func(context.Context)) { job(context.Background()) }
func (nomail) Send(_ context.Context, m mail.Message) error {
	if c := field(m, "Code"); c != "" {
		lastCode = c
	}
	return nil
}

type fx struct {
	t      *testing.T
	s      *Service
	dir    *directory.Service
	a      *auth.Service
	gdb    *gorm.DB
	clock  *time.Time
	alice  directory.User
	wiki   directory.Client
	secret string
}

func setup(t *testing.T, gdb *gorm.DB) *fx {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	dir := directory.New(gdb, log)
	hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
	keys := kek.New(bytes.Repeat([]byte("k"), 32))
	a := auth.New(gdb, dir, hasher, nomail{}, auth.Config{BaseURL: issuer, IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: keys}, log)
	// The hooks the web layer sets, in their plainest form: every target is My profile, the
	// server's methods count with nothing required, and no target asks for the account.
	a.App = func(context.Context, string) (string, error) { return auth.AppProfile, nil }
	a.Requirement = func(ctx context.Context, _ string) (directory.Requirement, error) {
		pol, err := dir.Policy(ctx)
		r := pol.Floor()
		r.SecondFactor = false
		return r, err
	}
	a.Asks = func(context.Context, string) (bool, error) { return false, nil }
	a.Chosen = func(string, uuid.UUID) bool { return false }
	clock := time.Now()
	f := &fx{t: t, dir: dir, a: a, gdb: gdb, clock: &clock}
	f.s = New(gdb, dir, a, keys, issuer, adminURL, log)
	f.s.now = func() time.Time { return *f.clock }
	var err error
	if f.alice, err = dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{
		Username: "alice", Email: "alice@example.org", DisplayName: "Alice", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	h, _ := hasher.Hash(ctx, password)
	if err := gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Table("users").Where("id = ?", f.alice.ID).Update("password_hash", h).Error; err != nil {
		t.Fatal(err)
	}
	f.wiki, f.secret = f.client(directory.ClientInput{Slug: "wiki", Name: "Team wiki", Confidential: true,
		GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{callback}})
	if err := dir.AddClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
		t.Fatal(err)
	}
	// No second factor on, the admin app's included (the break-glass variable): the tests sign
	// alice in with her password alone; the levels' tests (policy_test.go) set their own.
	f.setSecondFactors()
	f.adminRequires(false)
	// The service's clock starts after the client exists: a token issued before the client's
	// creation second is refused (tokenClient), and the setup may cross a second.
	*f.clock = time.Now()
	return f
}

// client creates a client; implicit unless in says otherwise, so that the tests written before
// client-consent keep their meaning (client-consent tasks 3.7).
func (f *fx) client(in directory.ClientInput) (directory.Client, string) {
	f.t.Helper()
	if in.ImplicitConsent == nil {
		in.ImplicitConsent = implicitConsent
	}
	c, secret, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, in)
	if err != nil {
		f.t.Fatal(err)
	}
	return c, secret
}

// login signs alice in through auth, replacing the session of prev, and returns the cookie and session.
func (f *fx) login(prev string) (string, *auth.Session) {
	f.t.Helper()
	out, err := f.a.Login(ctx, "", "alice", password, "", auth.Requester{}, prev)
	if err != nil {
		f.t.Fatal(err)
	}
	cur, err := f.a.Session(ctx, out.Cookie, auth.AppProfile)
	if err != nil || cur == nil {
		f.t.Fatal("no session", err)
	}
	return out.Cookie, &cur.Session
}

// anyApp is the session lookup of an authorization request that answers sess whatever the
// application: for the tests of the protocol's decisions, where which application a session is
// for does not matter. The web layer's lookup answers only the browser's session for the client.
func anyApp(sess *auth.Session) func(string) (*auth.Session, error) {
	return func(string) (*auth.Session, error) { return sess, nil }
}

var implicitConsent = func() *bool { b := true; return &b }()

const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

// code runs an authorization for c and returns the code.
func (f *fx) code(c directory.Client, sess *auth.Session, scope string) string {
	f.t.Helper()
	res, err := f.s.Authorize(ctx, url.Values{
		"client_id": {c.Slug}, "redirect_uri": {c.RedirectURIs[0]}, "response_type": {"code"}, "scope": {scope},
		"code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}, "nonce": {"n-0S6_WzA2Mj"}, "state": {"xyz"},
	}, anyApp(sess))
	if err != nil {
		f.t.Fatal(err)
	}
	u, _ := url.Parse(res.URL)
	if res.Outcome != Redirect || u.Query().Get("code") == "" {
		f.t.Fatalf("no code: %+v", res)
	}
	return u.Query().Get("code")
}

func (f *fx) exchange(c directory.Client, code, v string) (tokenResponse, error) {
	return f.s.token(ctx, c, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.RedirectURIs[0]}, "code_verifier": {v}})
}

func (f *fx) refresh(c directory.Client, rt string) (tokenResponse, error) {
	return f.s.token(ctx, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}})
}

func (f *fx) tokens(c directory.Client, sess *auth.Session, scope string) tokenResponse {
	f.t.Helper()
	tr, err := f.exchange(c, f.code(c, sess, scope), verifier)
	if err != nil {
		f.t.Fatal(err)
	}
	return tr
}

func errCode(err error) string {
	var pe *protoError
	if errors.As(err, &pe) {
		return pe.code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func payload(t *testing.T, jwt string) map[string]any {
	t.Helper()
	b, err := b64.DecodeString(strings.Split(jwt, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestKeys(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		// Mid-window: one key, however often and concurrently maintained.
		ws := windowStart(time.Now()).Add(keyWindow)
		*f.clock = ws.Add(10 * 24 * time.Hour)
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				if err := f.s.Maintain(ctx); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		count := func() (n int64) {
			gdb.Model(&signingKey{}).Count(&n)
			return n
		}
		if n := count(); n != 1 {
			t.Fatalf("%d keys after concurrent maintenance", n)
		}
		// 6 days before the window ends: the next key is published, the current one signs.
		*f.clock = ws.Add(keyWindow - 6*24*time.Hour)
		if err := f.s.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		ks, err := f.s.keyset(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		var cur signingKey
		gdb.Where("window_start = ?", ws).Take(&cur)
		if len(ks.published) != 2 || ks.kid != cur.ID.String() {
			t.Errorf("published %d, signing %s, current %s", len(ks.published), ks.kid, cur.ID)
		}
		// 12 hours after the window ended the old key is still published; 2 days after, deleted.
		*f.clock = ws.Add(keyWindow + 12*time.Hour)
		if err := f.s.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		if ks, _ := f.s.keyset(ctx, true); ks.published[cur.ID.String()] == nil {
			t.Error("retired key no longer published after 12 hours")
		}
		*f.clock = ws.Add(keyWindow + 2*24*time.Hour)
		if err := f.s.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		var left int64
		gdb.Model(&signingKey{}).Where("id = ?", cur.ID).Count(&left)
		if left != 0 {
			t.Error("retired key not deleted after 2 days")
		}
	})
}

func TestCodeFlow(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		tr := f.tokens(f.wiki, sess, "openid email calendar")
		if tr.TokenType != "Bearer" || tr.ExpiresIn != 300 || tr.Scope != "openid email" || tr.RefreshToken == "" {
			t.Errorf("response: %+v", tr)
		}
		if _, err := f.s.verifyToken(ctx, tr.AccessToken, typAccess, false); err != nil {
			t.Error("access token:", err)
		}
		if _, err := f.s.verifyToken(ctx, tr.IDToken, typID, false); err != nil {
			t.Error("id token:", err)
		}
		id := payload(t, tr.IDToken)
		if id["nonce"] != "n-0S6_WzA2Mj" || id["acr"] != "pwd" || id["sid"] != sess.ID.String() || id["sub"] != f.alice.ID.String() ||
			id["email"] != "alice@example.org" || id["email_verified"] != true || id["aud"] != "wiki" {
			t.Errorf("id token: %v", id)
		}
		if amr, _ := id["amr"].([]any); len(amr) != 1 || amr[0] != "pwd" {
			t.Errorf("amr: %v", id["amr"])
		}
		if info, err := f.s.UserInfo(ctx, tr.AccessToken); err != nil || info["email_verified"] != true {
			t.Errorf("userinfo: %v %v", info, err)
		}
		// email_verified is the user's flag: after an email change, false in both (the
		// session goes on; email-verification design.md Decision 6).
		other := "alice@example.net"
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Email: &other}); err != nil {
			t.Fatal(err)
		}
		if info, err := f.s.UserInfo(ctx, tr.AccessToken); err != nil || info["email_verified"] != false || info["email"] != other {
			t.Errorf("userinfo, unverified: %v %v", info, err)
		}
		if id := payload(t, f.tokens(f.wiki, sess, "openid email").IDToken); id["email_verified"] != false {
			t.Errorf("id token, unverified: %v", id)
		}

		// Wrong verifier.
		_, err := f.exchange(f.wiki, f.code(f.wiki, sess, "openid"), strings.Repeat("x", 43))
		if errCode(err) != "invalid_grant" {
			t.Errorf("wrong verifier: %v", err)
		}
		// Code used twice: refused, and the first refresh token dies.
		code := f.code(f.wiki, sess, "openid")
		first, err := f.exchange(f.wiki, code, verifier)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.exchange(f.wiki, code, verifier); errCode(err) != "invalid_grant" {
			t.Errorf("second exchange: %v", err)
		}
		if _, err := f.refresh(f.wiki, first.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after replay: %v", err)
		}

		// Rotation, then the old token revokes the family.
		next, err := f.refresh(f.wiki, tr.RefreshToken)
		if err != nil || next.RefreshToken == tr.RefreshToken || next.IDToken == "" {
			t.Fatalf("refresh: %+v %v", next, err)
		}
		if p := payload(t, next.IDToken); p["sid"] != sess.ID.String() || p["nonce"] != "n-0S6_WzA2Mj" {
			t.Errorf("refreshed id token: %v", p)
		}
		if _, err := f.refresh(f.wiki, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("reuse: %v", err)
		}
		if _, err := f.refresh(f.wiki, next.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("family survived reuse: %v", err)
		}

		// Removing refresh_token from the client stops its refresh tokens.
		rt := f.tokens(f.wiki, sess, "openid").RefreshToken
		gts := []string{"authorization_code"}
		if _, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{GrantTypes: &gts}); err != nil {
			t.Fatal(err)
		}
		wiki, _ := f.dir.Client(ctx, f.wiki.ID)
		if _, err := f.refresh(wiki, rt); errCode(err) != "unauthorized_client" {
			t.Errorf("refresh after grant type removal: %v", err)
		}
	})
}

func TestOnlineOffline(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		cookie, s1 := f.login("")
		online := f.tokens(f.wiki, s1, "openid").RefreshToken
		offline := f.tokens(f.wiki, s1, "openid offline_access").RefreshToken

		// Signing in again as alice keeps the session's id, and its sign-ins with it
		// (per-app-sign-ins design.md Decision 4).
		_, s2 := f.login(cookie)
		if s2.ID != s1.ID {
			t.Errorf("signing in again made a new session %s, want %s", s2.ID, s1.ID)
		}
		tr, err := f.refresh(f.wiki, online)
		if err != nil {
			t.Fatalf("online grant after re-authentication: %v", err)
		}
		online = tr.RefreshToken
		var n int64
		gdb.Model(&grant{}).Where("session_id = ?", s2.ID).Count(&n)
		if n != 2 {
			t.Errorf("%d grants with the session", n)
		}

		// The session running out (here: deleted as the purge does) ends the online grant only.
		if err := gdb.Where("id = ?", s2.ID).Delete(&auth.Session{}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, online); errCode(err) != "invalid_grant" {
			t.Errorf("online grant after logout: %v", err)
		}
		tr, err = f.refresh(f.wiki, offline)
		if err != nil {
			t.Fatalf("offline grant after logout: %v", err)
		}

		// Disabling and re-enabling alice leaves the offline grant revoked.
		off, on := false, true
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &on}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("offline grant after re-enable: %v", err)
		}
	})
}

// TestCredentialChange: a factor removed in My profile and a password reset revoke the user's
// offline sign-ins, the current session's included; the online sign-in of the session that stays
// keeps working.
func TestCredentialChange(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		cookie, s1 := f.login("")
		online := f.tokens(f.wiki, s1, "openid").RefreshToken
		offline := f.tokens(f.wiki, s1, "openid offline_access").RefreshToken

		cur, err := f.a.Session(ctx, cookie, auth.AppProfile)
		if err != nil || cur == nil {
			t.Fatal("no session", err)
		}
		if _, _, err := f.a.AddTOTPForTest(ctx, cur.User); err != nil {
			t.Fatal(err)
		}
		proved := time.Now()
		cur.Session.ProvedAt = &proved
		if err := f.a.RemoveTOTP(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, offline); errCode(err) != "invalid_grant" {
			t.Errorf("offline grant after the removal: %v", err)
		}
		if _, err := f.refresh(f.wiki, online); err != nil {
			t.Errorf("online grant of the staying session after the removal: %v", err)
		}

		offline = f.tokens(f.wiki, s1, "openid offline_access").RefreshToken
		// A password set through Forgot's mail code.
		if err := gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", true).Error; err != nil {
			t.Fatal(err)
		}
		out, err := f.a.StartSignIn(ctx, "alice", "/profile/", auth.Requester{})
		if err == nil {
			out, err = f.a.Forgot(ctx, out.Flow, "/profile/", auth.Requester{})
		}
		if err != nil {
			t.Fatal(err)
		}
		next, _, err := f.a.EnterCode(ctx, out.Flow, lastCode, auth.Requester{}, "")
		if err != nil || next.Next != auth.NextNewPassword {
			t.Fatal(next, err)
		}
		if _, _, err := f.a.SetNewPassword(ctx, next.Flow, "yet another fine passphrase", auth.Requester{}, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, offline); errCode(err) != "invalid_grant" {
			t.Errorf("offline grant after password reset: %v", err)
		}
	})
}

func TestGateAndGroups(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		apps, err := f.dir.CreateFolder(ctx, directory.System, directory.RootID, "apps")
		if err != nil {
			t.Fatal(err)
		}
		wf, _ := f.dir.CreateFolder(ctx, directory.System, apps.ID, "wiki")
		editors, _ := f.dir.CreateGroup(ctx, directory.System, wf.ID, "wiki-editors", "")
		staff, _ := f.dir.CreateGroup(ctx, directory.System, directory.RootID, "staff", "")
		for _, g := range []uuid.UUID{editors.ID, staff.ID} {
			if err := f.dir.AddMember(ctx, directory.System, g, f.alice.ID, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		off, path := false, "path"
		// The root folder off the list: an empty list admits nobody.
		if err := f.dir.RemoveClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		res, err := f.s.Authorize(ctx, url.Values{"client_id": {"wiki"}, "redirect_uri": {callback}, "response_type": {"code"},
			"scope": {"openid"}, "code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}}, anyApp(sess))
		if err != nil || res.Outcome != Denied {
			t.Errorf("empty list: %+v %v", res, err)
		}

		// A folder-only list puts no group into the claim.
		if err := f.dir.AddClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		if g := payload(t, f.tokens(f.wiki, sess, "openid groups").IDToken)["groups"]; !equalJSON(g, []string{}) {
			t.Errorf("folder-only groups: %v", g)
		}
		if err := f.dir.RemoveClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}

		if err := f.dir.AddClientPrincipal(ctx, directory.System, f.wiki.ID, editors.ID); err != nil {
			t.Fatal(err)
		}
		tr := f.tokens(f.wiki, sess, "openid groups")
		if g := payload(t, tr.IDToken)["groups"]; !equalJSON(g, []string{"wiki-editors"}) {
			t.Errorf("client/name groups: %v", g)
		}
		f.wiki, _ = f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{GroupsFormat: &path})
		if g := payload(t, f.tokens(f.wiki, sess, "openid groups").IDToken)["groups"]; !equalJSON(g, []string{"/apps/wiki/wiki-editors"}) {
			t.Errorf("path groups: %v", g)
		}
		f.wiki, _ = f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{SendGroups: &off})
		if g, ok := payload(t, f.tokens(f.wiki, sess, "openid groups").IDToken)["groups"]; ok {
			t.Errorf("send_groups off still sends groups: %v", g)
		}
		on := true
		f.wiki, _ = f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{SendGroups: &on})

		// Removal from the only listed group: the next refresh fails.
		if err := f.dir.RemoveMember(ctx, directory.System, editors.ID, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after removal: %v", err)
		}
	})
}

func equalJSON(got any, want []string) bool {
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	return string(a) == string(b)
}

func TestClientCredentials(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		job, _ := f.client(directory.ClientInput{Slug: "backup-job", Name: "Backup", Confidential: true, GrantTypes: []string{"client_credentials"}})
		tr, err := f.s.token(ctx, job, url.Values{"grant_type": {"client_credentials"}})
		if err != nil || tr.IDToken != "" || tr.RefreshToken != "" || payload(t, tr.AccessToken)["sub"] != job.ID.String() {
			t.Errorf("machine token: %+v %v", tr, err)
		}
		pub, _ := f.client(directory.ClientInput{Slug: "spa", Name: "SPA", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"http://localhost:3000/cb"}})
		if _, err := f.s.token(ctx, pub, url.Values{"grant_type": {"client_credentials"}}); errCode(err) != "unauthorized_client" {
			t.Errorf("public client: %v", err)
		}
	})
}

// TestTokenMetrics: each successful token response counts its grant, a reused refresh token
// counts as reuse and no grant, a refused request counts nothing (metrics design.md Decision 9).
func TestTokenMetrics(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		const (
			code    = `picoidp_tokens_issued_total{grant="authorization_code"}`
			refresh = `picoidp_tokens_issued_total{grant="refresh_token"}`
			machine = `picoidp_tokens_issued_total{grant="client_credentials"}`
			reuse   = `picoidp_refresh_reuse_total`
		)
		moved := func(before string, want map[string]float64) {
			t.Helper()
			after := metricstest.Scrape()
			for _, s := range []string{code, refresh, machine, reuse} {
				if d := metricstest.Value(after, s) - metricstest.Value(before, s); d != want[s] {
					t.Errorf("%s moved by %v, want %v", s, d, want[s])
				}
			}
		}
		_, sess := f.login("")
		before := metricstest.Scrape()
		tr := f.tokens(f.wiki, sess, "openid")
		moved(before, map[string]float64{code: 1})

		before = metricstest.Scrape()
		if _, err := f.refresh(f.wiki, tr.RefreshToken); err != nil {
			t.Fatal(err)
		}
		moved(before, map[string]float64{refresh: 1})

		before = metricstest.Scrape()
		if _, err := f.refresh(f.wiki, tr.RefreshToken); err == nil {
			t.Fatal("reused refresh token accepted")
		}
		moved(before, map[string]float64{reuse: 1})

		job, _ := f.client(directory.ClientInput{Slug: "backup-job", Name: "Backup", Confidential: true, GrantTypes: []string{"client_credentials"}})
		before = metricstest.Scrape()
		if _, err := f.s.token(ctx, job, url.Values{"grant_type": {"client_credentials"}}); err != nil {
			t.Fatal(err)
		}
		moved(before, map[string]float64{machine: 1})

		before = metricstest.Scrape()
		if _, err := f.s.token(ctx, job, url.Values{"grant_type": {"refresh_token"}}); err == nil {
			t.Fatal("refused request accepted")
		}
		moved(before, nil)
	})
}
