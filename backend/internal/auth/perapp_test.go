package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Sessions per application (per-app-sign-ins design.md Decisions 1-4, 11, 13).

// wikiReturn is an authorization request of the client wiki, as a return target.
const wikiReturn = "/oauth2/authorize?client_id=wiki&redirect_uri=https%3A%2F%2Fwiki.example.org%2Fcb"

// perApp gives the fixture a client wiki and the App hook the web layer installs: an
// authorization request of wiki is wiki's, anything else My profile's.
func (f *fixture) perApp(t *testing.T) directory.Client {
	t.Helper()
	wiki, _, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{
		Slug: "wiki", Name: "Wiki", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://wiki.example.org/cb"}})
	if err != nil {
		t.Fatal(err)
	}
	f.s.App = func(_ context.Context, ret string) (string, error) {
		if u, err := url.Parse(ret); err == nil && u.Path == "/oauth2/authorize" && u.Query().Get("client_id") == "wiki" {
			return wiki.ID.String(), nil
		}
		return AppProfile, nil
	}
	return wiki
}

// signIn signs login in with the password for ret in the browser of prev ("" for none) and
// returns the new browser token.
func (f *fixture) signIn(t *testing.T, login, ret, prev string) string {
	t.Helper()
	o, err := f.s.Login(ctx, "", login, "correct horse battery", ret, requester, prev)
	if err != nil || o.Cookie == "" {
		t.Fatal(o, err)
	}
	return o.Cookie
}

// sessionOf is the browser's valid session for app, nil for none.
func (f *fixture) sessionOf(t *testing.T, cookie, app string) *Session {
	t.Helper()
	cur, err := f.s.Session(ctx, cookie, app)
	if err != nil {
		t.Fatal(err)
	}
	if cur == nil {
		return nil
	}
	return &cur.Session
}

// bob is a second user with alice's password.
func (f *fixture) bob(t *testing.T) directory.User {
	t.Helper()
	bob, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
		directory.UserInput{Username: "bob", Email: "bob@example.org", DisplayName: "Bob", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.gdb.Table("directory_objects").Where("id = ?", bob.ID).Update("email_verified", true).Error; err != nil {
		t.Fatal(err)
	}
	var h string
	if err := f.gdb.Model(&credential{}).Select("password_hash").Where("id = ?", f.alice.ID).Scan(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.gdb.Model(&credential{}).Where("id = ?", bob.ID).Update("password_hash", h).Error; err != nil {
		t.Fatal(err)
	}
	return bob
}

// TestTwoApplicationsOneToken: a sign-in for My profile and one for wiki give two sessions under
// one browser token; each application sees only its own; the second sign-in rotates the token
// and keeps My profile's session valid under it, the old token naming nothing.
func TestTwoApplicationsOneToken(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		first := f.signIn(t, "alice", "/profile/", "")
		profile := f.sessionOf(t, first, AppProfile)
		if profile == nil || profile.App != AppProfile || f.sessionOf(t, first, wiki.ID.String()) != nil {
			t.Fatalf("after My profile's sign-in: %+v", profile)
		}
		second := f.signIn(t, "alice", wikiReturn, first)
		if second == first {
			t.Fatal("the browser token was not rotated")
		}
		w, p := f.sessionOf(t, second, wiki.ID.String()), f.sessionOf(t, second, AppProfile)
		if w == nil || p == nil || p.ID != profile.ID || w.ID == p.ID || w.TokenHash != p.TokenHash {
			t.Fatalf("after wiki's sign-in: wiki %+v, My profile %+v", w, p)
		}
		if f.sessionOf(t, first, AppProfile) != nil || f.sessionOf(t, first, wiki.ID.String()) != nil {
			t.Error("the old browser token still names a session")
		}
		if ok, err := f.s.BrowserHasSession(ctx, first); ok || err != nil {
			t.Errorf("BrowserHasSession(old token) = %v %v", ok, err)
		}
		if ok, err := f.s.BrowserHasSession(ctx, second); !ok || err != nil {
			t.Errorf("BrowserHasSession(new token) = %v %v", ok, err)
		}
		// The audit detail names the application: profile, then the client's client id.
		evs := f.signins(t)
		var apps []string
		for _, e := range evs {
			if e.Action == "signin.success" {
				apps = append(apps, e.Detail)
			}
		}
		if len(apps) != 2 || !strings.Contains(apps[0], `"app":"profile"`) || !strings.Contains(apps[1], `"app":"wiki"`) {
			t.Errorf("sign-in events: %v", apps)
		}
		// An unknown client's request (the hook answers My profile) and the admin app's id.
		if l, err := f.s.AppLabel(ctx, directory.AdminClientID.String()); l != "admin" || err != nil {
			t.Errorf("admin label: %q %v", l, err)
		}
		if l, err := f.s.AppLabel(ctx, uuid.Must(uuid.NewV7()).String()); l != "" || err != nil {
			t.Errorf("deleted client's label: %q %v", l, err)
		}
	})
}

// TestSignInAgainKeepsID: signing in again and stepping up keep the session's id under a new
// token; a session that ended is replaced by a new one, never revived.
func TestSignInAgainKeepsID(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		app := wiki.ID.String()
		c1 := f.signIn(t, "alice", wikiReturn, "")
		s1 := f.sessionOf(t, c1, app)
		*f.clock = f.clock.Add(time.Minute)
		c2 := f.signIn(t, "alice", wikiReturn, c1)
		s2 := f.sessionOf(t, c2, app)
		if s2 == nil || s2.ID != s1.ID || !s2.AuthTime.After(s1.AuthTime) || f.sessionOf(t, c1, app) != nil {
			t.Fatalf("signed in again: %+v, was %+v", s2, s1)
		}

		// The step-up: same id, same authentication time, the factor added, a new token.
		cur, err := f.s.Session(ctx, c2, app)
		if err != nil || cur == nil {
			t.Fatal(cur, err)
		}
		seed, _ := f.enrolTOTP(t, cur)
		*f.clock = f.clock.Add(90 * time.Second)
		c3, err := f.s.StepUp(ctx, cur, c2, wikiReturn, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		s3 := f.sessionOf(t, c3, app)
		if s3 == nil || s3.ID != s1.ID || !s3.AuthTime.Equal(s2.AuthTime) || s3.Factors != "password totp" || c3 == c2 || f.sessionOf(t, c2, app) != nil {
			t.Fatalf("stepped up: %+v", s3)
		}
		if !s3.ExpiresAt.Equal(s2.ExpiresAt) {
			t.Errorf("the step-up moved the maximum age: %v, was %v", s3.ExpiresAt, s2.ExpiresAt)
		}

		// Idle for 9 hours: ended. Signing in for wiki again makes a new session.
		*f.clock = f.clock.Add(9 * time.Hour)
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", wikiReturn, requester, c3)
		if err != nil || o.Flow == "" { // alice holds a TOTP secret now: the second-factor step
			t.Fatal(o, err)
		}
		out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, c3)
		if err != nil || out.Cookie == "" {
			t.Fatal(out, err)
		}
		s4 := f.sessionOf(t, out.Cookie, app)
		if s4 == nil || s4.ID == s1.ID {
			t.Errorf("an ended session was revived: %+v", s4)
		}
		var n int64
		if err := f.gdb.Model(&Session{}).Where("id = ?", s1.ID).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("the ended row is still there: %d %v", n, err)
		}
	})
}

// TestSharedBrowser: bob left his session for wiki in a shared browser; alice signing in there
// for My profile ends every session of bob's in that browser, and wiki asks her to sign in.
func TestSharedBrowser(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		bob := f.bob(t)
		left := f.signIn(t, "bob", wikiReturn, "")
		left = f.signIn(t, "bob", "/profile/", left)
		alice := f.signIn(t, "alice", "/profile/", left)
		if s := f.sessionOf(t, alice, wiki.ID.String()); s != nil {
			t.Errorf("alice's browser holds bob's wiki session: %+v", s)
		}
		if s := f.sessionOf(t, alice, AppProfile); s == nil || s.UserID != f.alice.ID {
			t.Errorf("alice's session for My profile: %+v", s)
		}
		var n int64
		if err := f.gdb.Model(&Session{}).Where("user_id = ?", bob.ID).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("bob's sessions left: %d %v", n, err)
		}
	})
}

// TestIdlePerApplication: each session idles on its own clock.
func TestIdlePerApplication(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		c := f.signIn(t, "alice", "/profile/", "")
		c = f.signIn(t, "alice", wikiReturn, c)
		for range 9 {
			*f.clock = f.clock.Add(time.Hour)
			if f.sessionOf(t, c, AppProfile) == nil {
				t.Fatal("My profile's session ended while used")
			}
		}
		if s := f.sessionOf(t, c, wiki.ID.String()); s != nil {
			t.Errorf("wiki's session after 9 idle hours: %+v", s)
		}
	})
}

// TestCredentialChangeEndsBrowsersOtherApps: a removal in My profile ends the same browser's
// session for wiki; My profile's stays.
func TestCredentialChangeEndsBrowsersOtherApps(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		c := f.signIn(t, "alice", wikiReturn, "")
		c = f.signIn(t, "alice", "/profile/", c)
		cur, err := f.s.Session(ctx, c, AppProfile)
		if err != nil || cur == nil {
			t.Fatal(cur, err)
		}
		f.enrolTOTP(t, cur)
		if err := f.s.RemoveTOTP(ctx, cur); err != nil { // the password sign-in is the proof
			t.Fatal(err)
		}
		if f.sessionOf(t, c, wiki.ID.String()) != nil {
			t.Error("wiki's session survived the removal")
		}
		if f.sessionOf(t, c, AppProfile) == nil {
			t.Error("the session that removed ended")
		}
	})
}

// TestClientDeletedEndsSessions: deleting a client ends its sessions, nobody else's.
func TestClientDeletedEndsSessions(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		c := f.signIn(t, "alice", wikiReturn, "")
		c = f.signIn(t, "alice", "/profile/", c)
		if err := f.dir.DeleteClient(ctx, directory.System, wiki.ID); err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := f.gdb.Model(&Session{}).Where("app = ?", wiki.ID.String()).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("wiki's sessions after its deletion: %d %v", n, err)
		}
		if f.sessionOf(t, c, AppProfile) == nil {
			t.Error("My profile's session ended with the client")
		}
	})
}

// TestEnrolmentLockPerApplication: a session for wiki neither locks an enrolment link for My
// profile nor is changed by it.
func TestEnrolmentLockPerApplication(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		wiki := f.perApp(t)
		c := f.signIn(t, "alice", wikiReturn, "")
		w := f.sessionOf(t, c, wiki.ID.String())
		// The web layer passes the browser's session for the link's return target: none here.
		o, err := f.s.StartEnrolment(ctx, nil, "alice", EnrolProof, "/profile/security", requester)
		if err != nil || f.s.SignInLocked(o.Flow) {
			t.Fatalf("locked by another application's session: %v", err)
		}
		next := f.signIn(t, "alice", "/profile/security", c)
		if s := f.sessionOf(t, next, wiki.ID.String()); s == nil || s.ID != w.ID || s.Factors != w.Factors || !s.AuthTime.Equal(w.AuthTime) {
			t.Errorf("wiki's session changed by My profile's sign-in: %+v, was %+v", s, w)
		}
	})
}

// TestTwoTabsSignIn: a sign-in in another tab that moved the kept session to its own token while
// this one ran (simulated inside this sign-in's transaction) keeps it; this sign-in makes a new
// session under its own token instead of updating one its cookie would not name.
func TestTwoTabsSignIn(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.perApp(t)
		c := f.signIn(t, "alice", "/profile/", "")
		first := f.sessionOf(t, c, AppProfile)
		moved := hashOf("the other tab's token")
		in, err := f.s.completeLogin(ctx, f.alice, "", methods{AMR: "pwd", Factors: "password"}, f.s.ts(), "/profile/", requester, c,
			func(tx *gorm.DB, keep *uuid.UUID) error {
				if keep == nil || *keep != first.ID {
					t.Errorf("kept %v, want %s", keep, first.ID)
				}
				return tx.Model(&Session{}).Where("id = ?", first.ID).Update("token_hash", moved).Error
			}, rememberOpts{})
		if err != nil {
			t.Fatal(err)
		}
		s := f.sessionOf(t, in.Cookie, AppProfile)
		if s == nil || s.ID == first.ID {
			t.Errorf("this tab's session: %+v", s)
		}
		var other Session
		if err := f.gdb.Where("id = ?", first.ID).Take(&other).Error; err != nil || other.TokenHash != moved {
			t.Errorf("the other tab's session: %+v %v", other, err)
		}
	})
}

func hashOf(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}
