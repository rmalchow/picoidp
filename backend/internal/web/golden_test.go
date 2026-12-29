package web

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/")

// goldenViews are fixed views of every page: no random passkey state, CSRF or reset token.
func goldenViews() map[string]struct {
	page string
	v    *view
} {
	pk := &auth.PasskeyOptions{JSON: `{"challenge":"Y2hhbGxlbmdl","rpId":"www.idp.acmealias.org"}`, State: "fixed-state"}
	signedIn := &state{cookie: "fixed-cookie", cur: &auth.Current{
		Session: auth.Session{ID: uuid.MustParse("0193a5c4-0000-7000-8000-000000000001")},
		User:    directory.User{Username: "alice", DisplayName: "Alice Example"},
	}}
	card := &cardView{Username: "alice", DisplayName: "Alice Example", Continue: "fixed-continue", Forget: "fixed-forget"}
	bot := &cardView{Username: "deploy-bot", DisplayName: "Deploy Bot"}
	harborReq := "/oauth2/authorize?client_id=harbor&state=x"
	harborBand := &clientBand{Lead: i18n.BandSigningIn, Name: "Harbor", Logo: "/client-logos/0193a5b2-0000-7000-8000-000000000001?v=1a2b3c4d"}
	return map[string]struct {
		page string
		v    *view
	}{
		"login":                 {"login", &view{Return: "/oauth2/authorize?client_id=crm&state=x"}},
		"login-client":          {"login", &view{Return: "/oauth2/authorize?client_id=jellyfin&state=x", Client: &clientBand{Lead: i18n.BandSigningIn, Name: "Jellyfin", Logo: "/client-logos/0193a5b2-0000-7000-8000-000000000002?v=5e6f7a8b"}}},
		"login-client-nologo":   {"login", &view{Return: "/oauth2/authorize?client_id=wiki&state=x", Client: &clientBand{Lead: i18n.BandSigningIn, Name: "Company Wiki"}}},
		"login-signup":          {"login", &view{Return: "/profile/", Signup: &signupView{Link: "/signup?return=%2Fprofile%2F"}}},
		"login-enrol":           {"login", &view{st: signedIn, Return: "/profile/security", EnrolWish: auth.EnrolPassword, Locked: true, Login: "alice", Signup: &signupView{Link: "/signup"}}},
		"login-passkey":         {"login", &view{Return: "/profile/", Passkey: pk, PasskeyHint: i18n.MsgPasskeyHint, Error: i18n.MsgBadCredentials, Login: "alice"}},
		"login-password":        {"login-password", &view{Return: "/profile/", Passkey: pk, PasskeyHint: i18n.MsgPasskeyHint, Error: i18n.MsgBadCredentials, Field: "password", Login: "alice"}},
		"mfa":                   {"mfa", &view{MFA: &auth.Pending{Return: "/profile/", Name: "alice", TOTP: true, Recovery: true, Passkey: pk}, Passkey: pk}},
		"mfa-passkey-only":      {"mfa", &view{MFA: &auth.Pending{Return: "/profile/", Name: "alice", Recovery: true, Passkey: pk, PasskeyOnly: true}, Passkey: pk}},
		"mfa-none":              {"mfa", &view{MFA: &auth.Pending{Return: "/profile/"}}},
		"mfa-stepup":            {"mfa", &view{st: signedIn, MFA: &auth.Pending{TOTP: true, Recovery: true, Passkey: pk}, Passkey: pk, StepUp: true, Return: "/oauth2/authorize?client_id=crm&state=x", Requires: i18n.Of(i18n.AppThis)}},
		"mfa-stepup-passkey":    {"mfa", &view{st: signedIn, MFA: &auth.Pending{Passkey: pk, PasskeyOnly: true}, Passkey: pk, StepUp: true, Return: "/admin/", Requires: i18n.Of(i18n.AppAdministration)}},
		"logout":                {"logout", &view{st: signedIn, Action: "/oauth2/logout", Hidden: map[string]string{"client_id": "crm", "state": "s"}, Leaving: i18n.Plain("CRM")}},
		"logout-profile":        {"logout", &view{st: signedIn, Leaving: i18n.Of(i18n.AppMyProfile), Cancel: "/"}},
		"code":                  {"code", &view{Flow: &auth.FlowPage{Return: "/profile/", Purpose: auth.PurposeSignIn, Name: "carl"}, Error: i18n.MsgCodeWrong, Field: "code"}},
		"code-reset":            {"code", &view{Flow: &auth.FlowPage{Return: "/profile/", Purpose: auth.PurposeSignIn, Reset: true, Name: "alice"}, Notice: i18n.MsgCodeResent}},
		"code-confirm":          {"code", &view{Flow: &auth.FlowPage{Return: "/profile/", Purpose: auth.PurposeConfirm, Name: "bob@example.org"}}},
		"code-second-factor":    {"code", &view{Flow: &auth.FlowPage{Return: "/profile/", Purpose: auth.PurposeSecondFactor, Name: "carl"}}},
		"code-locked":           {"code", &view{st: signedIn, Flow: &auth.FlowPage{Return: "/profile/security", Purpose: auth.PurposeConfirm, Name: "alice", Locked: true}}},
		"login-password-noname": {"login-password", &view{Return: "/profile/"}},
		"code-noname":           {"code", &view{Flow: &auth.FlowPage{Return: "/profile/", Purpose: auth.PurposeConfirm}}},
		"recovery":              {"recovery", &view{st: signedIn, Return: "/profile/", Flow: &auth.FlowPage{Return: "/profile/"}, Enrol: &enrolView{Codes: []string{"k3m7p-x2r6q", "abcde-fghij"}}}},
		"password-new":          {"password-new", &view{Flow: &auth.FlowPage{Return: "/profile/", Name: "alice"}, Login: "alice", Error: i18n.MsgMismatch, Field: "repeat"}},
		"notice":                {"notice", &view{Notice: i18n.MsgFormExpired}},
		"notice-with-link":      {"notice", &view{st: signedIn, Notice: i18n.MsgInvalidLink, Link: "/signup", LinkText: i18n.LinkSignUpAgain}},
		"notice-denied":         {"notice", &view{st: signedIn, Denied: true, Notice: i18n.M(i18n.MsgNoAccess, "app", "Team wiki"), Return: "/oauth2/authorize?client_id=wiki&state=x", Link: "/logout?return=%2Foauth2%2Fauthorize%3Fclient_id%3Dwiki%26state%3Dx", LinkText: i18n.LinkSignOut}},
		"notice-done":           {"notice", &view{Notice: i18n.MsgDeviceDone, Done: true, Closable: true}},
		"notice-closable":       {"notice", &view{Notice: i18n.MsgDeviceCancelled, Closable: true}},
		"enrol":                 {"enrol", &view{Enrol: &enrolView{EnrolPage: &auth.EnrolPage{FlowPage: auth.FlowPage{Return: "/profile/"}, TOTP: true, Passkey: true, Mail: true, Required: true}}}},
		"enrol-optional":        {"enrol", &view{Enrol: &enrolView{EnrolPage: &auth.EnrolPage{FlowPage: auth.FlowPage{Return: "/profile/"}, TOTP: true, Passkey: true, Optional: true}}}},
		"enrol-totp":            {"enrol-totp", &view{Enrol: &enrolView{Setup: &totpView{QR: "data:image/png;base64,iVBORw0KGgo=", Secret: "JBSWY3DPEHPK3PXP", State: "fixed-state"}}}},
		"password-new-hint":     {"password-new", &view{Flow: &auth.FlowPage{Return: "/profile/", Name: "bea.tanaka133"}, Login: "bea.tanaka133", Error: i18n.MN(i18n.MsgPasswordMin, 8), Field: "new"}},
		"signup":                {"signup", &view{Return: "/profile/", Signup: &signupView{Errors: map[string]i18n.Key{}}}},
		"signup-confirm":        {"signup-confirm", &view{Signup: &signupView{Username: "nina", Email: "nina@example.org", Token: "fixed-token"}}},
		"login-remembered":      {"login", &view{Return: "/oauth2/authorize?client_id=crm&state=x", Box: true, Card: card}},
		"login-box":             {"login", &view{Return: "/profile/", Box: true, Remember: true, Passkey: pk, PasskeyHint: i18n.MsgPasskeyHint}},
		"login-password-box":    {"login-password", &view{Return: "/profile/", Box: true, Login: "alice"}},
		"password-new-box":      {"password-new", &view{Flow: &auth.FlowPage{Return: "/profile/", Name: "carl"}, Login: "carl", Box: true}},
		"resume":                {"resume", &view{Return: "/oauth2/authorize?client_id=crm&state=x", Card: card, Resume: &resumeView{ID: "0193a5c4-0000-7000-8000-0000000000aa", Challenge: "fixed-challenge"}}},
		"resume-manual":         {"resume", &view{Return: "/profile/", Card: card, Resume: &resumeView{ID: "0193a5c4-0000-7000-8000-0000000000aa", Challenge: "fixed-challenge", Manual: true}}},
		"login-choice":          {"login", &view{Return: harborReq, Choice: true, Card: card, Client: harborBand}},
		"login-choice-two":      {"login", &view{st: signedIn, Return: harborReq, Choice: true, Card: card, Session: bot, Client: harborBand}},
		"login-choice-session":  {"login", &view{st: signedIn, Return: harborReq, Choice: true, Session: bot, Client: harborBand}},
		"login-another":         {"login", &view{Return: harborReq, Forced: true, Another: true, Box: true, Client: harborBand}},
		"consent": {"consent", &view{st: signedIn, Client: &clientBand{Lead: i18n.BandSigningIn, Name: "Notes"},
			Consent: &consentView{Client: "Notes", Form: "fixed-form", Rows: []consentRow{consentRows["profile"], consentRows["email"], consentRows["groups"], consentRows["offline_access"]}}}},
		"consent-openid": {"consent", &view{st: signedIn, Client: &clientBand{Lead: i18n.BandSigningIn, Name: "Notes"}, Consent: &consentView{Client: "Notes", Form: "fixed-form"}}},
		"unavailable":    {"unavailable", &view{Return: "/oauth2/authorize?client_id=wiki&state=x", Requires: i18n.Plain("Team wiki")}},
		"device":         {"device", &view{DeviceCode: [2]string{"KDRT", "WQPL"}}},
		"device-wrong":   {"device", &view{Error: i18n.MsgDeviceCodeWrong, Field: "code"}},
		"device-confirm": {"device-confirm", &view{st: signedIn, Client: &clientBand{Lead: i18n.BandSigningIn, Name: "kubectl"},
			Device: &deviceConfirmView{Client: "kubectl", ID: uuid.MustParse("0193a5c4-0000-7000-8000-0000000000d1"), Session: uuid.MustParse("0193a5c4-0000-7000-8000-0000000000e1"),
				Scope: "openid profile offline_access", Rows: []consentRow{consentRows["profile"], consentRows["offline_access"]}}}},
	}
}

// TestGoldenPages proves that, with no theme stored, theming changed no byte of any page
// (login-theming design.md Decision 6). The golden files were written before the templates
// changed; -update rewrites them.
func TestGoldenPages(t *testing.T) {
	for name, g := range goldenViews() {
		g.v.Theme = builtinTheme()
		g.v.Lang, g.v.Dir = "en", "ltr"
		var b bytes.Buffer
		if err := pages["en"][g.page].ExecuteTemplate(&b, "layout", g.v); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("testdata", "golden", name+".html")
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b.Bytes(), want) {
			t.Errorf("%s differs from %s:\n%s", name, path, b.String())
		}
	}
}
