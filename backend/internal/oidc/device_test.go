package oidc

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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
	"gitlab.rand0m.me/share/idp/backend/internal/metrics/metricstest"
)

// kubectl creates the public device client of the walkthrough, admitting everyone, with grant
// types gts (the device grant and refresh_token by default); the clock moves past its creation.
func (f *fx) kubectl(slug string, gts ...string) directory.Client {
	f.t.Helper()
	if gts == nil {
		gts = []string{directory.GrantDeviceCode, directory.GrantRefreshToken}
	}
	c, _ := f.client(directory.ClientInput{Slug: slug, Name: slug, GrantTypes: gts})
	f.must(f.dir.AddClientPrincipal(ctx, directory.System, c.ID, directory.RootID))
	*f.clock = time.Now().Add(time.Second)
	return c
}

// started is one device authorization as the device holds it, and its row's id once bound.
type started struct {
	resp deviceResponse
	id   uuid.UUID
}

// start asks for a device authorization of c with scope and binds it to the browser "browser".
func (f *fx) start(c directory.Client, scope string) started {
	f.t.Helper()
	resp, err := f.s.deviceAuthorize(ctx, c, url.Values{"scope": {scope}})
	if err != nil {
		f.t.Fatal(err)
	}
	code, ok := NormUserCode(resp.UserCode)
	if !ok {
		f.t.Fatalf("user code %q", resp.UserCode)
	}
	id, ok, err := f.s.DeviceByUserCode(ctx, code, "browser")
	if err != nil || !ok {
		f.t.Fatalf("bind: %v %v", ok, err)
	}
	return started{resp, id}
}

// poll polls for d's tokens, 5 seconds after the previous poll.
func (f *fx) poll(c directory.Client, d started) (tokenResponse, error) {
	*f.clock = f.clock.Add(DeviceInterval)
	return f.s.token(ctx, c, url.Values{"grant_type": {directory.GrantDeviceCode}, "device_code": {d.resp.DeviceCode}})
}

func (f *fx) wantPoll(c directory.Client, d started, want string) {
	f.t.Helper()
	if _, err := f.poll(c, d); errCode(err) != want {
		f.t.Errorf("poll: %v, want %s", err, want)
	}
}

// confirm decides the confirmation of d for sess in the bound browser and fails unless it is the page.
func (f *fx) confirm(d started, sess *auth.Session) DeviceResult {
	f.t.Helper()
	res, err := f.s.Device(ctx, d.id, "browser", anyApp(sess))
	if err != nil || res.Outcome != DeviceConfirm {
		f.t.Fatalf("want the confirmation: %+v %v", res, err)
	}
	return res
}

// answerDevice posts the confirmation page res of d with a matching form token.
func (f *fx) answerDevice(d started, sess *auth.Session, res DeviceResult, allow bool) DeviceOutcome {
	f.t.Helper()
	out, err := f.s.DeviceAnswer(ctx, d.id, "browser", true, anyApp(sess), res.Session, res.Scopes, allow)
	if err != nil {
		f.t.Fatal(err)
	}
	return out.Outcome
}

var userCodeForm = regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`)

// TestDeviceAuthorization: the answer, the row holding hashes only, the scope filtered, the grant
// type and the admin client refused (device-code design.md Decision 5).
func TestDeviceAuthorization(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		resp, err := f.s.deviceAuthorize(ctx, kc, url.Values{"scope": {"openid profile offline_access calendar profile"}, "nonce": {"n"}})
		if err != nil {
			t.Fatal(err)
		}
		if !userCodeForm.MatchString(resp.UserCode) || len(resp.DeviceCode) != 43 || resp.ExpiresIn != 600 || resp.Interval != 5 ||
			resp.VerificationURI != issuer+"/device" || resp.VerificationURIComplete != issuer+"/device?user_code="+resp.UserCode {
			t.Errorf("answer: %+v", resp)
		}
		var row deviceAuthorization
		f.must(gdb.Where("client_id = ?", kc.ID).Take(&row).Error)
		norm, _ := NormUserCode(resp.UserCode)
		if row.Scope != "openid profile offline_access" || row.Status != devicePending || row.DeviceCodeHash != kek.Hash(resp.DeviceCode) ||
			row.UserCodeHash != kek.Hash(norm) || row.BrowserHash != nil || !row.ExpiresAt.Equal(row.CreatedAt.Add(DeviceTTL)) {
			t.Errorf("row: %+v", row)
		}
		// offline_access only with refresh_token; openid required.
		only := f.kubectl("tv", directory.GrantDeviceCode)
		if r, err := f.s.deviceAuthorize(ctx, only, url.Values{"scope": {"openid offline_access"}}); err != nil {
			t.Fatal(err)
		} else {
			var row deviceAuthorization
			f.must(gdb.Where("user_code_hash = ?", kek.Hash(strings.ReplaceAll(r.UserCode, "-", ""))).Take(&row).Error)
			if row.Scope != "openid" {
				t.Errorf("scope without refresh_token: %q", row.Scope)
			}
		}
		if _, err := f.s.deviceAuthorize(ctx, kc, url.Values{"scope": {"profile"}}); errCode(err) != "invalid_scope" {
			t.Errorf("without openid: %v", err)
		}
		if _, err := f.s.deviceAuthorize(ctx, f.wiki, url.Values{"scope": {"openid"}}); errCode(err) != "unauthorized_client" {
			t.Errorf("wiki: %v", err)
		}
		admin := *f.s.admin
		admin.GrantTypes += " " + directory.GrantDeviceCode
		if _, err := f.s.deviceAuthorize(ctx, admin, url.Values{"scope": {"openid"}}); errCode(err) != "unauthorized_client" {
			t.Errorf("admin client: %v", err)
		}
	})
}

// TestDeviceEndpoint: the endpoint over HTTP: discovery names it, a confidential client needs its
// secret, and 30 a minute per address, then 429 slow_down with Retry-After.
func TestDeviceEndpoint(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.kubectl("kubectl")
		deploy, secret := f.client(directory.ClientInput{Slug: "deploy-cli", Name: "Deploy", Confidential: true, GrantTypes: []string{directory.GrantDeviceCode}})
		_ = deploy
		mux := http.NewServeMux()
		f.s.Mount(mux)
		post := func(body, basic string) (int, map[string]any, http.Header) {
			r := httptest.NewRequest("POST", "/oauth2/device_authorization", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if basic != "" {
				r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(basic)))
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			m := map[string]any{}
			_ = json.NewDecoder(w.Body).Decode(&m)
			return w.Code, m, w.Header()
		}
		var disc map[string]any
		f.must(json.Unmarshal(f.s.discovery, &disc))
		gts, _ := json.Marshal(disc["grant_types_supported"])
		if disc["device_authorization_endpoint"] != issuer+"/oauth2/device_authorization" || disc["ui_locales_supported"] == nil ||
			string(gts) != `["authorization_code","refresh_token","client_credentials","urn:ietf:params:oauth:grant-type:device_code"]` {
			t.Errorf("discovery: %v", disc)
		}
		if code, m, h := post("client_id=kubectl&scope=openid", ""); code != 200 || m["user_code"] == nil || h.Get("Cache-Control") != "no-store" {
			t.Errorf("public client: %d %v", code, m)
		}
		if code, m, _ := post("scope=openid", "deploy-cli:wrong"); code != 401 || m["error"] != "invalid_client" {
			t.Errorf("wrong secret: %d %v", code, m)
		}
		if code, m, _ := post("scope=openid", "deploy-cli:"+secret); code != 200 || m["device_code"] == nil {
			t.Errorf("right secret: %d %v", code, m)
		}
		for i := 3; i < auth.DeviceAuthorizationRate; i++ {
			post("client_id=kubectl&scope=openid", "")
		}
		if code, m, h := post("client_id=kubectl&scope=openid", ""); code != 429 || m["error"] != "slow_down" || h.Get("Retry-After") == "" {
			t.Errorf("over the limit: %d %v %v", code, m, h)
		}
	})
}

// TestDevicePolling: each answer of a poll in its order, the confirmation's outcomes, the tokens
// once with the session's sid, amr and acr and no nonce, a second poll revoking, and the device
// grant's user tokens at userinfo and introspection (device-code design.md Decisions 6, 7, 9).
func TestDevicePolling(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		_, sess := f.login("")
		d := f.start(kc, "openid profile offline_access")

		f.wantPoll(kc, d, "authorization_pending")
		// Polled again at once: slow_down; the interval later: pending again.
		if _, err := f.s.token(ctx, kc, url.Values{"grant_type": {directory.GrantDeviceCode}, "device_code": {d.resp.DeviceCode}}); errCode(err) != "slow_down" {
			t.Errorf("at once: %v", err)
		}
		f.wantPoll(kc, d, "authorization_pending")
		// Another client's device code, and an unknown one.
		other := f.kubectl("other")
		f.wantPoll(other, d, "invalid_grant")
		f.wantPoll(kc, started{resp: deviceResponse{DeviceCode: "nosuch"}}, "invalid_grant")

		// The confirmation: another browser goes to /device; no session signs in for the target.
		if res, _ := f.s.Device(ctx, d.id, "another", anyApp(sess)); res.Outcome != DeviceElsewhere {
			t.Errorf("another browser: %+v", res)
		}
		if res, _ := f.s.Device(ctx, d.id, "", anyApp(sess)); res.Outcome != DeviceElsewhere {
			t.Errorf("no cookie: %+v", res)
		}
		if res, _ := f.s.Device(ctx, d.id, "browser", anyApp(nil)); res.Outcome != DeviceJudged || res.Result.Outcome != SignIn || res.Result.URL != DeviceTarget(d.id) {
			t.Errorf("no session: %+v", res)
		}
		page := f.confirm(d, sess)
		if strings.Join(page.Scopes, " ") != "openid profile offline_access" || page.Session != sess.ID || page.ClientName != "kubectl" {
			t.Errorf("page: %+v", page)
		}
		// A stale form token of the same session asks again; another session is refused.
		if out, err := f.s.DeviceAnswer(ctx, d.id, "browser", false, anyApp(sess), sess.ID, page.Scopes, true); err != nil || out.Outcome != DeviceRetry {
			t.Errorf("stale token: %+v %v", out, err)
		}
		_, bob := f.login("")
		if _, err := f.s.DeviceAnswer(ctx, d.id, "browser", true, anyApp(bob), sess.ID, page.Scopes, true); err != ErrConsentForm {
			t.Errorf("other session: %v", err)
		}
		if o := f.answerDevice(d, sess, page, true); o != DeviceDone {
			t.Fatalf("allow: %v", o)
		}
		if ev := f.events("device.approve"); len(ev) != 1 || ev[0].TargetID == nil || *ev[0].TargetID != f.alice.ID ||
			ev[0].RelatedID == nil || *ev[0].RelatedID != kc.ID || !strings.Contains(ev[0].Detail, "offline_access") {
			t.Errorf("audit: %+v", ev)
		}
		// Allowed once: a second Allow or a Deny finds it no longer pending.
		if out, _ := f.s.DeviceAnswer(ctx, d.id, "browser", true, anyApp(sess), sess.ID, page.Scopes, false); out.Outcome != DeviceGone {
			t.Errorf("deny after allow: %+v", out)
		}

		before := metricstest.Scrape()
		tr, err := f.poll(kc, d)
		if err != nil || tr.RefreshToken == "" {
			t.Fatalf("tokens: %+v %v", tr, err)
		}
		const issued = `picoidp_tokens_issued_total{grant="urn:ietf:params:oauth:grant-type:device_code"}`
		if dv := metricstest.Value(metricstest.Scrape(), issued) - metricstest.Value(before, issued); dv != 1 {
			t.Errorf("metric moved by %v", dv)
		}
		id := payload(t, tr.IDToken)
		if id["sid"] != sess.ID.String() || id["sub"] != f.alice.ID.String() || id["acr"] != "pwd" || id["nonce"] != nil ||
			int64(id["auth_time"].(float64)) != sess.AuthTime.Unix() {
			t.Errorf("id token: %v", id)
		}
		if m, err := f.s.UserInfo(ctx, tr.AccessToken); err != nil || m["sub"] != f.alice.ID.String() {
			t.Errorf("userinfo of a device-only client: %v %v", m, err)
		}
		intro, _ := f.client(directory.ClientInput{Slug: "rs", Name: "RS", Confidential: true, GrantTypes: []string{"client_credentials"}})
		if m, err := f.s.Introspect(ctx, intro, tr.AccessToken); err != nil || m == nil || m["active"] != true {
			t.Errorf("introspection: %v %v", m, err)
		}
		// Tokens once: the next poll revokes the sign-in.
		f.wantPoll(kc, d, "invalid_grant")
		if f.grants() != 0 {
			t.Error("the second poll left the grant")
		}
		// After the expiry: expired_token, nothing revoked.
		*f.clock = f.clock.Add(DeviceTTL)
		f.wantPoll(kc, d, "expired_token")
	})
}

// TestDeviceDecisions: Deny, an expired code, a session ended before pickup, the scope filtered
// again, the device code refused as an authorization code, the step-up and enrolment outcomes, the
// gate, consent stored for a client that asks, concurrent polls, and the purge.
func TestDeviceDecisions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		kc := f.kubectl("kubectl")
		_, sess := f.login("")

		// Deny: cancelled once, access_denied at the device, a second Deny the expired page.
		d := f.start(kc, "openid")
		page := f.confirm(d, sess)
		if o := f.answerDevice(d, sess, page, false); o != DeviceCancelled {
			t.Errorf("deny: %v", o)
		}
		f.wantPoll(kc, d, "access_denied")
		if o := f.answerDevice(d, sess, page, false); o != DeviceGone {
			t.Errorf("deny again: %v", o)
		}

		// Expired between the page and the post: gone.
		d = f.start(kc, "openid")
		page = f.confirm(d, sess)
		*f.clock = f.clock.Add(DeviceTTL)
		if o := f.answerDevice(d, sess, page, true); o != DeviceGone {
			t.Errorf("allow after expiry: %v", o)
		}
		f.wantPoll(kc, d, "expired_token")

		// Ended before pickup: invalid_grant.
		d = f.start(kc, "openid")
		f.answerDevice(d, sess, f.confirm(d, sess), true)
		_, ended := f.login("")
		d2 := f.start(kc, "openid")
		f.answerDevice(d2, ended, f.confirm(d2, ended), true)
		f.must(f.s.EndSession(ctx, ended.UserID, ended.ID))
		f.wantPoll(kc, d2, "invalid_grant")

		// The device code as an authorization code: refused, and the sign-in with it.
		if _, err := f.s.exchangeCode(ctx, kc, url.Values{"code": {d.resp.DeviceCode}, "code_verifier": {verifier}}); errCode(err) != "invalid_grant" {
			t.Errorf("device code exchanged: %v", err)
		}
		f.wantPoll(kc, d, "invalid_grant")

		// refresh_token taken away meanwhile: offline_access dropped from the page and the grant.
		d = f.start(kc, "openid offline_access")
		gts := []string{directory.GrantDeviceCode}
		_, err := f.dir.UpdateClient(ctx, directory.System, kc.ID, directory.ClientPatch{GrantTypes: &gts})
		f.must(err)
		page = f.confirm(d, sess)
		if strings.Join(page.Scopes, " ") != "openid" {
			t.Errorf("scopes after refresh_token went: %v", page.Scopes)
		}
		f.answerDevice(d, sess, page, true)
		var g grant
		f.must(gdb.Where("code_hash = ?", kek.Hash(d.resp.DeviceCode)).Take(&g).Error)
		if g.Scope != "openid" || g.SessionID != sess.ID || g.Nonce != "" || g.CodeChallenge != "" {
			t.Errorf("grant: %+v", g)
		}
		// The grant type taken away: the page is gone.
		d = f.start(kc, "openid")
		gts = []string{"authorization_code"}
		_, err = f.dir.UpdateClient(ctx, directory.System, kc.ID, directory.ClientPatch{GrantTypes: &gts, RedirectURIs: &[]string{callback}})
		f.must(err)
		if res, _ := f.s.Device(ctx, d.id, "browser", anyApp(sess)); res.Outcome != DeviceGone {
			t.Errorf("grant type removed: %+v", res)
		}

		// Step-up and enrolment, as for an authorization request.
		tv := f.kubectl("tv")
		f.setSecondFactors("totp")
		d = f.start(tv, "openid")
		if res, _ := f.s.Device(ctx, d.id, "browser", anyApp(sess)); res.Outcome != DeviceJudged || res.Result.Outcome != SecondFactorNeeded {
			t.Errorf("no factor: %+v", res)
		}
		f.addTOTP()
		if res, _ := f.s.Device(ctx, d.id, "browser", anyApp(sess)); res.Outcome != DeviceJudged || res.Result.Outcome != StepUp || res.Result.URL != DeviceTarget(d.id) {
			t.Errorf("step-up: %+v", res)
		}
		f.setSecondFactors()

		// The gate: an empty list admits nobody.
		closed, _ := f.client(directory.ClientInput{Slug: "closed", Name: "Closed", GrantTypes: []string{directory.GrantDeviceCode}})
		*f.clock = time.Now().Add(time.Second)
		d = f.start(closed, "openid")
		if res, _ := f.s.Device(ctx, d.id, "browser", anyApp(sess)); res.Outcome != DeviceJudged || res.Result.Outcome != Denied {
			t.Errorf("gate: %+v", res)
		}

		// A client that asks: the confirmation is its consent page; Allow stores what it showed.
		notes := f.asking("notes", directory.ClientInput{GrantTypes: []string{directory.GrantDeviceCode}})
		*f.clock = time.Now().Add(time.Second)
		d = f.start(notes, "openid email")
		if o := f.answerDevice(d, sess, f.confirm(d, sess), true); o != DeviceDone {
			t.Errorf("notes: %v", o)
		}
		if got := f.stored(notes); got != "email openid" {
			t.Errorf("consent stored: %q", got)
		}

		// Two polls at once: one passes the interval.
		d = f.start(kc, "openid")
		*f.clock = f.clock.Add(DeviceInterval)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = f.s.token(ctx, kc, url.Values{"grant_type": {directory.GrantDeviceCode}, "device_code": {d.resp.DeviceCode}})
			}()
		}
		wg.Wait()
		if got := []string{errCode(errs[0]), errCode(errs[1])}; strings.Count(strings.Join(got, " "), "slow_down") != 1 {
			t.Errorf("concurrent polls: %v", got)
		}

		// The purge: an hour after the expiry.
		var n int64
		count := func() int64 {
			f.must(gdb.Model(&deviceAuthorization{}).Count(&n).Error)
			return n
		}
		before := count()
		var last deviceAuthorization
		f.must(gdb.Order("expires_at DESC").Take(&last).Error)
		*f.clock = last.ExpiresAt.Add(59 * time.Minute)
		f.must(f.s.Maintain(ctx))
		if count() == 0 {
			t.Error("purged within the hour")
		}
		*f.clock = last.ExpiresAt.Add(61 * time.Minute)
		f.must(f.s.Maintain(ctx))
		if before == 0 || count() != 0 {
			t.Errorf("%d rows left of %d", n, before)
		}
	})
}

func TestUserCode(t *testing.T) {
	for in, want := range map[string]string{"kdrt wqpl": "KDRTWQPL", "KDRT-WQPL": "KDRTWQPL", "kdrtwqpl": "KDRTWQPL",
		"KDRT-WQP": "", "KDRT-WQPA": "", "1234-5678": "", "KDRT-WQPLB": ""} {
		got, ok := NormUserCode(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for range 100 {
		if c := newUserCode(); !userCodeForm.MatchString(ShowUserCode(c)) {
			t.Fatalf("drawn %q", c)
		}
	}
}
