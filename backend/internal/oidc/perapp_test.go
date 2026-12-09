package oidc

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Sessions per application, as the protocol sees them (per-app-sign-ins tasks 4.6).

// perApp installs the App hook the web layer installs: an authorization request names its
// client's session, the admin app's its own, anything else My profile's.
func (f *fx) perApp() {
	f.a.App = func(ctx context.Context, ret string) (string, error) {
		u, err := url.Parse(ret)
		if err != nil || u.Path != "/oauth2/authorize" {
			return auth.AppProfile, nil
		}
		c, err := f.s.Client(ctx, u.Query().Get("client_id"))
		if err != nil {
			return auth.AppProfile, nil
		}
		return c.ID.String(), nil
	}
}

// loginFor signs alice in for the application of client ("" for My profile) in the browser of
// prev and returns the new browser token and the application's session.
func (f *fx) loginFor(client, prev string) (string, *auth.Session) {
	f.t.Helper()
	ret, app := "/profile/", auth.AppProfile
	if client != "" {
		c, err := f.s.Client(ctx, client)
		if err != nil {
			f.t.Fatal(err)
		}
		ret, app = "/oauth2/authorize?client_id="+url.QueryEscape(client), c.ID.String()
	}
	out, err := f.a.Login(ctx, "", "alice", password, ret, auth.Requester{}, prev)
	if err != nil || out.Cookie == "" {
		f.t.Fatal(out, err)
	}
	cur, err := f.a.Session(ctx, out.Cookie, app)
	if err != nil || cur == nil {
		f.t.Fatal("no session", err)
	}
	return out.Cookie, &cur.Session
}

// TestEndSessionExplicit: ending a session ends every sign-in made in it, offline ones
// included; a session id that is not the user's ends nothing.
func TestEndSessionExplicit(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		_, sess := f.loginFor("wiki", "")
		online := f.tokens(f.wiki, sess, "openid").RefreshToken
		offline := f.tokens(f.wiki, sess, "openid offline_access").RefreshToken

		// A foreign session id: another user's id with this session, nothing happens.
		if err := f.s.EndSession(ctx, uuid.Must(uuid.NewV7()), sess.ID); err != nil {
			t.Fatal(err)
		}
		if ok, err := f.a.SessionValid(ctx, sess.ID); !ok || err != nil {
			t.Fatalf("a foreign id ended the session: %v", err)
		}
		tr, err := f.refresh(f.wiki, online)
		if err != nil {
			t.Fatalf("online grant after a foreign id: %v", err)
		}
		online = tr.RefreshToken

		if err := f.s.EndSession(ctx, f.alice.ID, sess.ID); err != nil {
			t.Fatal(err)
		}
		if ok, _ := f.a.SessionValid(ctx, sess.ID); ok {
			t.Error("session valid after its end")
		}
		for name, rt := range map[string]string{"online": online, "offline": offline} {
			if _, err := f.refresh(f.wiki, rt); errCode(err) != "invalid_grant" {
				t.Errorf("%s grant after the session's end: %v", name, err)
			}
		}
	})
}

// TestProfileSignOutLeavesWiki: signing out of My profile ends My profile's session only; wiki's
// session and its sign-in in the same browser keep working.
func TestProfileSignOutLeavesWiki(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		c, w := f.loginFor("wiki", "")
		online := f.tokens(f.wiki, w, "openid").RefreshToken
		_, p := f.loginFor("", c)
		if err := f.s.EndSession(ctx, f.alice.ID, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, online); err != nil {
			t.Errorf("wiki's sign-in after My profile's sign-out: %v", err)
		}
		if ok, _ := f.a.SessionValid(ctx, w.ID); !ok {
			t.Error("wiki's session ended with My profile's")
		}
	})
}

// TestSIDStaysOnSignInAgain: signing in again for wiki keeps the session, so the ID token's sid
// stays the same and the online sign-in keeps working.
func TestSIDStaysOnSignInAgain(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		c, s1 := f.loginFor("wiki", "")
		first := f.tokens(f.wiki, s1, "openid")
		_, s2 := f.loginFor("wiki", c)
		second := f.tokens(f.wiki, s2, "openid")
		a, b := payload(t, first.IDToken)["sid"], payload(t, second.IDToken)["sid"]
		if a != b || a != s1.ID.String() {
			t.Errorf("sid %v then %v, session %s", a, b, s1.ID)
		}
		if _, err := f.refresh(f.wiki, first.RefreshToken); err != nil {
			t.Errorf("first online grant after signing in again: %v", err)
		}
	})
}

// TestOnlineGrantIdles: wiki's online sign-in ends when wiki's session idles out, though My
// profile's session in the same browser is in use; an offline one stays.
func TestOnlineGrantIdles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		c, w := f.loginFor("wiki", "")
		online := f.tokens(f.wiki, w, "openid").RefreshToken
		offline := f.tokens(f.wiki, w, "openid offline_access").RefreshToken
		f.loginFor("", c)
		if err := gdb.Model(&auth.Session{}).Where("id = ?", w.ID).Update("last_seen_at", time.Now().UTC().Add(-9*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.refresh(f.wiki, online); errCode(err) != "invalid_grant" {
			t.Errorf("online grant of an idle session: %v", err)
		}
		if _, err := f.refresh(f.wiki, offline); err != nil {
			t.Errorf("offline grant after the session idled: %v", err)
		}
	})
}

// TestAdminSignOutEndsAdminAppOnly: the admin sign-out ends the admin session and the admin
// app's session; My profile's session in the same browser stays.
func TestAdminSignOutEndsAdminAppOnly(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		c, p := f.loginFor("", "")
		_, a := f.loginFor(AdminClientSlug, c)
		if a.App != directory.AdminClientID.String() {
			t.Fatalf("admin app's session for %q", a.App)
		}
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, a, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.AdminSignOut(ctx, cookie); err != nil {
			t.Fatal(err)
		}
		if as, _, _ := f.s.AdminSession(ctx, cookie); as != nil {
			t.Error("admin session after the sign-out")
		}
		if ok, _ := f.a.SessionValid(ctx, a.ID); ok {
			t.Error("the admin app's session after the sign-out")
		}
		if ok, _ := f.a.SessionValid(ctx, p.ID); !ok {
			t.Error("My profile's session ended by the admin sign-out")
		}
	})
}

// adminLogin signs alice in for the admin app in the browser of prev: the session an admin
// session is made from.
func (f *fx) adminLogin(prev string) (string, *auth.Session) {
	f.t.Helper()
	f.perApp()
	return f.loginFor(AdminClientSlug, prev)
}

// TestAdminSessionAnchor: an admin session lives on the admin app's session only. My profile's
// sign-out leaves it; one anchored to another application's session (as a migrated session can
// be) is not found, and its sign-out leaves that session alone.
func TestAdminSessionAnchor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.perApp()
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		c, p := f.loginFor("", "")
		_, a := f.loginFor(AdminClientSlug, c)
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, a, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.EndSession(ctx, f.alice.ID, p.ID); err != nil {
			t.Fatal(err)
		}
		if as, _, err := f.s.AdminSession(ctx, cookie); as == nil || err != nil {
			t.Errorf("admin session after My profile's sign-out: %v", err)
		}

		// Made from My profile's session (anyApp: what a migrated grant can point at).
		_, p2 := f.loginFor("", "")
		other, err := f.s.AdminSignIn(ctx, f.code(admin, p2, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if as, _, _ := f.s.AdminSession(ctx, other); as != nil {
			t.Error("admin session anchored to My profile's session found")
		}
		if err := f.s.AdminSignOut(ctx, other); err != nil {
			t.Fatal(err)
		}
		if ok, _ := f.a.SessionValid(ctx, p2.ID); !ok {
			t.Error("the admin sign-out ended My profile's session")
		}
	})
}
