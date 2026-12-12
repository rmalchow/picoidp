package auth

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"math/big"

	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// testDevice is the device value remember.js would post for 8|Linux|AMD Radeon 780M|Europe/Berlin:
// SHA-256, base64url.
const testDevice = "_u1T3qpLBTN4AuJ9OB8jEEZaGLo8rhQcOcxFqMGOlm8"

// browserKey is a test browser's key pair, as remember.js makes it.
type browserKey struct{ priv *ecdsa.PrivateKey }

func newBrowserKey(t *testing.T) browserKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return browserKey{k}
}

// spki is the public key as the box posts it: SPKI, base64url.
func (k browserKey) spki(t *testing.T) string {
	t.Helper()
	b, err := x509.MarshalPKIXPublicKey(&k.priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// sign is what remember.js posts: a P1363 signature (r ‖ s, 64 bytes) over challenge:id, base64url.
func (k browserKey) sign(t *testing.T, challenge string, id uuid.UUID) string {
	t.Helper()
	sum := sha256.Sum256([]byte(challenge + ":" + id.String()))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return base64.RawURLEncoding.EncodeToString(sig)
}

// remembering gives the fixture wiki and the admin app as applications: an authorization request
// of wiki is wiki's, /admin/ the admin app's, anything else My profile's.
func (f *fixture) remembering(t *testing.T) directory.Client {
	t.Helper()
	wiki := f.perApp(t)
	wikiApp := f.s.App
	f.s.App = func(c context.Context, ret string) (string, error) {
		if strings.HasPrefix(ret, "/admin/") {
			return directory.AdminClientID.String(), nil
		}
		return wikiApp(c, ret)
	}
	return wiki
}

// rememberMe signs alice in with the password for ret, "Remember me" ticked with key, in the
// browser of prev; it returns the outcome and the requester the browser then sends.
func (f *fixture) rememberMe(t *testing.T, login, ret string, key browserKey, prev string) (Outcome, Requester) {
	t.Helper()
	req := requester
	req.Choice = Choice{Remember: true, Key: key.spki(t)}
	o, err := f.s.Login(ctx, "", login, "correct horse battery", ret, req, prev)
	if err != nil || o.Cookie == "" || o.Remember == "" {
		t.Fatal(o, err)
	}
	return o, f.browser(o.Remember)
}

// browser is the requester of a browser sending the remembered cookie value.
func (f *fixture) browser(remember string) Requester {
	req := requester
	req.Remembered = f.s.OpenRemembered(remember)
	return req
}

func (f *fixture) row(t *testing.T, id uuid.UUID) *Remembered {
	t.Helper()
	var rows []Remembered
	if err := f.gdb.Where("id = ?", id).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func (f *fixture) action(t *testing.T, action string) []directory.AuditEvent {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Where("action = ?", action).Order("id").Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	return evs
}

// rememberFixture is backend/internal/web/testdata/remember/fixture.json, made once with Node's
// WebCrypto (Node 24) by this script, run as an ES module:
//
//	const { subtle } = globalThis.crypto;
//	const b64u = (b) => Buffer.from(b).toString('base64url');
//	const pair = await subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, ['sign', 'verify']);
//	const p384 = await subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-384' }, true, ['sign', 'verify']);
//	const challenge = b64u(globalThis.crypto.getRandomValues(new Uint8Array(32)));
//	const id = globalThis.crypto.randomUUID();
//	const sign = async (key, msg) => b64u(await subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, key, new TextEncoder().encode(msg)));
//	console.log(JSON.stringify({ command: '…', spki: b64u(await subtle.exportKey('spki', pair.publicKey)), challenge, id,
//	  signature: await sign(pair.privateKey, challenge + ':' + id),
//	  signature_uppercase_id: await sign(pair.privateKey, challenge + ':' + id.toUpperCase()),
//	  p384_spki: b64u(await subtle.exportKey('spki', p384.publicKey)),
//	  p384_signature: await sign(p384.privateKey, challenge + ':' + id) }, null, 2));
type rememberFixture struct {
	SPKI, Challenge, ID, Signature string
	SignatureUppercaseID           string `json:"signature_uppercase_id"`
	P384SPKI                       string `json:"p384_spki"`
	P384Signature                  string `json:"p384_signature"`
}

func b64(t *testing.T, v string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestBrowserSignatureFixture: a signature made by WebCrypto verifies; DER, 63 bytes, a P-384 key,
// a point off the curve, another id and the id in capitals do not (tasks 2.14).
func TestBrowserSignatureFixture(t *testing.T) {
	raw, err := os.ReadFile("../web/testdata/remember/fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx rememberFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	spki, sig := b64(t, fx.SPKI), b64(t, fx.Signature)
	id := uuid.MustParse(fx.ID)
	pub, err := ParseBrowserKey(spki)
	if err != nil {
		t.Fatal(err)
	}
	if postedKey(fx.SPKI) == nil {
		t.Error("the fixture's key not taken from a post")
	}
	if !verifyBrowserSignature(pub, fx.Challenge, id, sig) {
		t.Fatal("WebCrypto's signature does not verify")
	}
	der, err := asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])})
	if err != nil {
		t.Fatal(err)
	}
	for name, ok := range map[string]bool{
		"DER":          verifyBrowserSignature(pub, fx.Challenge, id, der),
		"63 bytes":     verifyBrowserSignature(pub, fx.Challenge, id, sig[:63]),
		"other id":     verifyBrowserSignature(pub, fx.Challenge, uuid.New(), sig),
		"uppercase id": verifyBrowserSignature(pub, fx.Challenge, id, b64(t, fx.SignatureUppercaseID)),
		"other text":   verifyBrowserSignature(pub, fx.Challenge+"x", id, sig),
	} {
		if ok {
			t.Errorf("%s verifies", name)
		}
	}
	if _, err := ParseBrowserKey(b64(t, fx.P384SPKI)); err == nil || postedKey(fx.P384SPKI) != nil {
		t.Error("P-384 key taken")
	}
	// The point moved off the curve: the last byte of y changed.
	off := append([]byte(nil), spki...)
	off[len(off)-1] ^= 1
	if _, err := ParseBrowserKey(off); err == nil {
		t.Error("point off the curve taken")
	}
	if postedKey(strings.Repeat("A", 4000)) != nil {
		t.Error("4000-byte key taken")
	}
	// ecdh refuses the same point: a sanity check of the off-curve case itself.
	if _, err := ecdh.P256().NewPublicKey(off[len(off)-65:]); err == nil {
		t.Error("the modified point is on the curve")
	}
}

// TestRememberMade: a sign-in with the choice and a valid key makes the row, without mail, and the
// cookie; without the choice or without a valid key nothing; a ticked post without key keeps the
// flow's key; the 21st row ends the least recently used (tasks 2.14).
func TestRememberMade(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		key := newBrowserKey(t)
		// Unticked, and ticked with keys that are not P-256 SPKI: no row.
		bad := []string{"", strings.Repeat("A", 4000), "not base64!"}
		for _, k := range bad {
			req := requester
			req.Choice = Choice{Remember: k != "", Key: k}
			o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", req, "")
			if err != nil || o.Cookie == "" || o.Remember != "" {
				t.Errorf("key %.10q: %+v %v", k, o, err)
			}
		}
		req := requester
		req.Choice = Choice{Key: key.spki(t)}
		if o, _ := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", req, ""); o.Remember != "" {
			t.Error("a key without the box ticked made a row")
		}
		if n := f.count(t, &Remembered{}); n != 0 {
			t.Fatalf("%d rows", n)
		}

		// The name step posts the key, the password step only the tick: the flow's key is used.
		req.Choice = Choice{Remember: true, Key: key.spki(t)}
		first, err := f.s.StartSignIn(ctx, "alice", "/profile/", req)
		if err != nil {
			t.Fatal(err)
		}
		if !f.s.Flags(first.Flow).Remember {
			t.Error("the flow lost the choice")
		}
		req.Choice = Choice{Remember: true}
		o, err := f.s.Login(ctx, first.Flow, "alice", "correct horse battery", "/profile/", req, "")
		if err != nil || o.Remember == "" {
			t.Fatalf("ticked without key: %+v %v", o, err)
		}
		id := f.s.OpenRemembered(o.Remember)
		row := f.row(t, *id)
		if row == nil || row.UserID != f.alice.ID || string(row.PublicKey) != string(b64(t, key.spki(t))) || row.Factors != "password" ||
			row.AMR != "pwd" || !row.ExpiresAt.Equal(row.CreatedAt.Add(RememberTTL)) {
			t.Fatalf("row: %+v", row)
		}
		evs := f.action(t, "remember.create")
		if len(evs) != 1 || !strings.Contains(evs[0].Detail, `"app"`) || strings.Contains(evs[0].Detail, "replaced") {
			t.Errorf("events: %+v", evs)
		}
		// Unticked on the password step after a key on the name step: no row, the key dropped.
		req.Choice = Choice{Remember: true, Key: key.spki(t)}
		first, _ = f.s.StartSignIn(ctx, "alice", "/profile/", req)
		req.Choice = Choice{}
		if o, _ := f.s.Login(ctx, first.Flow, "alice", "correct horse battery", "/profile/", req, ""); o.Remember != "" {
			t.Error("unticked on page 2 made a row")
		}
		// Twenty more browsers: the first row, the least recently used, goes.
		for i := 0; i < maxRememberedPerUser; i++ {
			*f.clock = f.clock.Add(time.Second)
			f.rememberMe(t, "alice", "/profile/", newBrowserKey(t), "")
		}
		if n := f.count(t, &Remembered{}); n != maxRememberedPerUser || f.row(t, *id) != nil {
			t.Errorf("%d rows, first kept: %v", n, f.row(t, *id) != nil)
		}
	})
}

// TestRememberReplaced: another user's row in the browser is replaced only by a sign-in with the
// choice; mail is left out; carried() keeps the choice through the passkey sign-in's flow.
func TestRememberReplaced(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.bob(t)
		_, alice := f.rememberMe(t, "alice", "/profile/", newBrowserKey(t), "")
		// bob without the box, in alice's remembered browser: alice's row stays.
		req := alice
		o, err := f.s.Login(ctx, "", "bob", "correct horse battery", "/profile/", req, "")
		if err != nil || o.Remember != "" || f.row(t, *alice.Remembered) == nil {
			t.Fatalf("bob unticked: %+v %v", o, err)
		}
		// bob with the box: alice's row replaced.
		req.Choice = Choice{Remember: true, Key: newBrowserKey(t).spki(t)}
		o, err = f.s.Login(ctx, "", "bob", "correct horse battery", "/profile/", req, "")
		if err != nil || o.Remember == "" || f.row(t, *alice.Remembered) != nil {
			t.Fatalf("bob ticked: %+v %v", o, err)
		}
		if evs := f.action(t, "remember.create"); len(evs) != 2 || !strings.Contains(evs[1].Detail, `"replaced":true`) {
			t.Errorf("events: %+v", evs)
		}
		amr, factors := withoutMail("pwd mail mfa", "password mail")
		if amr != "pwd" || factors != "password" {
			t.Errorf("without mail: %q %q", amr, factors)
		}
		if amr, factors := withoutMail("pwd otp mail mfa", "password totp mail"); amr != "pwd otp mfa" || factors != "password totp" {
			t.Errorf("without mail, TOTP kept: %q %q", amr, factors)
		}
		tok, err := f.s.sealFlow(flowState{B: true, Q: []byte{1}, O: true})
		if err != nil {
			t.Fatal(err)
		}
		if c := f.s.carried(tok); !c.B || len(c.Q) != 1 || !c.O {
			t.Errorf("carried: %+v", c)
		}
		// An enrolment link's flow never takes the choice.
		link := flowState{E: "totp"}
		applyChoice(&link, Choice{Remember: true, Key: newBrowserKey(t).spki(t)}, testDevice)
		if link.B || link.Q != nil {
			t.Error("an enrolment link took the choice")
		}
	})
}

// resumeOf issues a challenge for alice's remembered browser and posts it signed with key.
func (f *fixture) resumeOf(t *testing.T, req Requester, cookie, ret string, key browserKey) (Resumed, error) {
	t.Helper()
	d, err := f.s.StartResume(ctx, req, cookie, ret, false)
	if err != nil || d.Next != ResumeChallenge {
		t.Fatalf("start: %+v %v", d, err)
	}
	return f.s.Resume(ctx, req, cookie, d.Challenge, key.sign(t, d.Challenge, *req.Remembered), ret)
}

// TestResume: a signed challenge makes the session from the row (methods, factors, authentication
// time), slides the row, records remember.resume and no signin.success, counts the step; the
// challenge is single use and bound to its row and target (tasks 2.14).
func TestResume(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		f.remembering(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		id := *req.Remembered
		made := f.row(t, id)
		signins := len(f.signins(t))
		*f.clock = f.clock.Add(3 * time.Hour)

		d, err := f.s.StartResume(ctx, req, "", wikiReturn, false)
		if err != nil || d.Next != ResumeChallenge || d.Challenge == "" {
			t.Fatalf("start: %+v %v", d, err)
		}
		sig := key.sign(t, d.Challenge, id)
		// Another target, another row, a wrong challenge: stale, nothing changes.
		other := req
		otherID := uuid.New()
		other.Remembered = &otherID
		for name, try := range map[string]func() (Resumed, error){
			"target":    func() (Resumed, error) { return f.s.Resume(ctx, req, "", d.Challenge, sig, "/profile/") },
			"row":       func() (Resumed, error) { return f.s.Resume(ctx, other, "", d.Challenge, sig, wikiReturn) },
			"challenge": func() (Resumed, error) { return f.s.Resume(ctx, req, "", d.Challenge+"x", sig, wikiReturn) },
		} {
			if r, err := try(); err != nil || r.Next != ResumeStale && r.Next != ResumeLogin {
				t.Errorf("%s: %+v %v", name, r, err)
			}
		}
		// Two posts at once of one challenge: one session.
		var wg sync.WaitGroup
		results := make([]Resumed, 2)
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i], _ = f.s.Resume(ctx, req, "", d.Challenge, sig, wikiReturn)
			}()
		}
		wg.Wait()
		done := 0
		var res Resumed
		for _, r := range results {
			if r.Next == ResumeDone {
				done++
				res = r
			} else if r.Next != ResumeStale {
				t.Errorf("second post: %+v", r)
			}
		}
		if done != 1 {
			t.Fatalf("%d sessions from one challenge: %+v", done, results)
		}
		sess := f.sessionOf(t, res.Cookie, f.s.mustApp(t, wikiReturn))
		if sess == nil || sess.UserID != f.alice.ID || sess.AMR != made.AMR || sess.Factors != made.Factors || !sess.AuthTime.Equal(made.AuthTime) {
			t.Fatalf("session: %+v", sess)
		}
		row := f.row(t, id)
		if !row.ExpiresAt.Equal(f.s.ts().Add(RememberTTL)) || !row.LastUsedAt.Equal(f.s.ts()) || !row.AuthTime.Equal(made.AuthTime) {
			t.Errorf("slid: %+v", row)
		}
		if len(f.signins(t)) != signins || len(f.action(t, "remember.resume")) != 1 {
			t.Errorf("events: %d signins, %d resumes", len(f.signins(t))-signins, len(f.action(t, "remember.resume")))
		}
		// The same challenge again: stale.
		if r, _ := f.s.Resume(ctx, req, res.Cookie, d.Challenge, sig, wikiReturn); r.Next != ResumeStale {
			t.Errorf("used challenge: %+v", r)
		}
		// An expired challenge: stale.
		d, _ = f.s.StartResume(ctx, req, "", "/profile/", false)
		*f.clock = f.clock.Add(ChallengeTTL + time.Second)
		if r, _ := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, id), "/profile/"); r.Next != ResumeStale {
			t.Errorf("expired challenge: %+v", r)
		}
		if c := f.counts(t); c["resume/success"] != 1 {
			t.Errorf("counts: %v", c)
		}
	})
}

func (s *Service) mustApp(t *testing.T, ret string) string {
	t.Helper()
	app, err := s.appOf(ctx, ret)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

// TestResumeRefused: no signature keeps the row and records nothing; nokey and a bad signature end
// the row, record remember.forget via signature, count a failure and start the password flow
// (tasks 2.14). A session of the same user is never downgraded: the resume goes to the step-up.
func TestResumeRefused(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t)
		f.counting()
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		id := *req.Remembered
		// Absent: the password page, row kept, nothing recorded.
		d, _ := f.s.StartResume(ctx, req, "", "/profile/", true)
		r, err := f.s.Resume(ctx, req, "", d.Challenge, "", "/profile/")
		if err != nil || r.Next != ResumePassword || r.Clear || r.Flow.Next != "/login/password" || f.row(t, id) == nil ||
			len(f.action(t, "remember.forget")) != 0 {
			t.Fatalf("absent: %+v %v", r, err)
		}
		for _, sig := range []string{SignatureNone, newBrowserKey(t).sign(t, "x", id)} {
			_, req := f.rememberMe(t, "alice", "/profile/", key, "")
			d, _ := f.s.StartResume(ctx, req, "", "/profile/", true)
			if sig != SignatureNone {
				sig = newBrowserKey(t).sign(t, d.Challenge, *req.Remembered)
			}
			r, err := f.s.Resume(ctx, req, "", d.Challenge, sig, "/profile/")
			if err != nil || r.Next != ResumePassword || !r.Clear || r.Flow.Flow == "" || f.row(t, *req.Remembered) != nil {
				t.Errorf("%.5s: %+v %v", sig, r, err)
			}
		}
		evs := f.action(t, "remember.forget")
		if len(evs) != 2 || !strings.Contains(evs[0].Detail, `"via":"signature"`) || evs[0].ActorID != nil && *evs[0].ActorID == f.alice.ID {
			t.Errorf("forget events: %+v", evs)
		}
		if c := f.counts(t); c["resume/failure"] != 2 {
			t.Errorf("counts: %v", c)
		}
		// A valid session of alice for My profile: the step-up, the session untouched.
		o, req := f.rememberMe(t, "alice", "/profile/", key, "")
		before := f.sessionOf(t, o.Cookie, AppProfile)
		if d, err := f.s.StartResume(ctx, req, o.Cookie, "/profile/", false); err != nil || d.Next != ResumeStepUp {
			t.Errorf("own session: %+v %v", d, err)
		}
		if after := f.sessionOf(t, o.Cookie, AppProfile); after == nil || after.ID != before.ID || after.AMR != before.AMR {
			t.Errorf("session touched: %+v", after)
		}
	})
}

// TestResumeConditions: the automatic resume needs every condition of design.md Decision 7; the
// card's Continue skips another user's session and the admin app, and leads to the password page
// or a forced sign-in where those fail (tasks 2.14).
func TestResumeConditions(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		f.remembering(t)
		f.bob(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		decide := func(cookie, ret string, explicit bool) int {
			t.Helper()
			d, err := f.s.DecideResume(ctx, req, cookie, ret, explicit)
			if err != nil {
				t.Fatal(err)
			}
			return d.Next
		}
		if n := decide("", wikiReturn, false); n != ResumeChallenge {
			t.Fatalf("every condition holds: %d", n)
		}
		// The admin app: never automatic; Continue resumes.
		if n, e := decide("", "/admin/", false), decide("", "/admin/", true); n != ResumeLogin || e != ResumeChallenge {
			t.Errorf("admin app: %d %d", n, e)
		}
		// Another user's session in the browser, for any application.
		bob := f.signIn(t, "bob", "/profile/", "")
		if n, e := decide(bob, wikiReturn, false), decide(bob, wikiReturn, true); n != ResumeLogin || e != ResumeChallenge {
			t.Errorf("bob's session: %d %d", n, e)
		}
		// A session for the target's application, alice's own: the step-up.
		own := f.signIn(t, "alice", wikiReturn, "")
		if n := decide(own, wikiReturn, false); n != ResumeStepUp {
			t.Errorf("own session for the target: %d", n)
		}
		// max_age the remembered authentication exceeds: automatic no, Continue forced.
		*f.clock = f.clock.Add(2 * time.Hour)
		aged := wikiReturn + "&max_age=3600"
		if n, e := decide("", aged, false), decide("", aged, true); n != ResumeLogin || e != ResumeForced {
			t.Errorf("max_age: %d %d", n, e)
		}
		if n := decide("", wikiReturn+"&max_age=86400", false); n != ResumeChallenge {
			t.Errorf("within max_age: %d", n)
		}
		// My profile short of the server's setting: automatic no, Continue the password page.
		f.secondFactors(t, "totp")
		if n, e := decide("", "/profile/", false), decide("", "/profile/", true); n != ResumeLogin || e != ResumePassword {
			t.Errorf("profile floor: %d %d", n, e)
		}
		if n := decide("", wikiReturn, false); n != ResumeChallenge {
			t.Errorf("the floor is My profile's only: %d", n)
		}
		f.secondFactors(t)
		// Unverified email: not resumable.
		if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", false).Error; err != nil {
			t.Fatal(err)
		}
		if n, e := decide("", wikiReturn, false), decide("", wikiReturn, true); n != ResumeLogin || e != ResumePassword {
			t.Errorf("unverified: %d %d", n, e)
		}
		if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", true).Error; err != nil {
			t.Fatal(err)
		}
		// The count: /login and GET /login/resume read it, only the post counts.
		for range 3 * ResumeRate {
			decide("", wikiReturn, false)
		}
		if n := decide("", wikiReturn, false); n != ResumeChallenge {
			t.Fatalf("reads counted: %d", n)
		}
		for range ResumeRate {
			if _, err := f.s.Resume(ctx, req, "", "stale", "", wikiReturn); err != nil {
				t.Fatal(err)
			}
		}
		var th *ThrottledError
		if _, err := f.s.Resume(ctx, req, "", "stale", "", wikiReturn); !errors.As(err, &th) {
			t.Errorf("61st post: %v", err)
		}
		if c := f.counts(t); c["resume/throttled"] != 1 {
			t.Errorf("counts: %v", c)
		}
		if n, e := decide("", wikiReturn, false), decide("", wikiReturn, true); n != ResumeLogin || e != ResumeChallenge {
			t.Errorf("exhausted: %d %d", n, e)
		}
	})
}

// TestResumeChallengesCapped: five open challenges per row, the sixth replaces the oldest.
func TestResumeChallengesCapped(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		var first string
		for i := range maxOpenChallenges + 1 {
			*f.clock = f.clock.Add(time.Millisecond)
			d, err := f.s.StartResume(ctx, req, "", "/profile/", true)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				first = d.Challenge
			}
		}
		if n := f.count(t, &rememberChallenge{}); n != maxOpenChallenges {
			t.Errorf("%d open", n)
		}
		if r, _ := f.s.Resume(ctx, req, "", first, key.sign(t, first, *req.Remembered), "/profile/"); r.Next != ResumeStale {
			t.Errorf("the oldest still open: %+v", r)
		}
	})
}

// TestRememberEnds: a credential change keeps this browser's row only, the administrator's none;
// a disabled user's rows go and do not come back; passkey sign-in switched off ends passkey-alone
// rows; an expired user's rows are not valid and are purged; × ends the row and returns the
// browser's sessions of its user (tasks 2.14).
func TestRememberEnds(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		key := newBrowserKey(t)
		o, here := f.rememberMe(t, "alice", "/profile/", key, "")
		_, there := f.rememberMe(t, "alice", "/profile/", newBrowserKey(t), "")
		f.enrolTOTP(t, f.cur(t, o.Cookie))
		cur := f.cur(t, o.Cookie)
		cur = f.proved(cur)
		cur.Remembered = here.Remembered
		if err := f.s.RemoveTOTP(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if f.row(t, *here.Remembered) == nil || f.row(t, *there.Remembered) != nil {
			t.Errorf("credential change: here %v, there %v", f.row(t, *here.Remembered) != nil, f.row(t, *there.Remembered) != nil)
		}
		f.enrolTOTP(t, f.cur(t, o.Cookie))
		if err := f.s.RemoveSecondFactors(ctx, directory.System, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if f.count(t, &Remembered{}) != 0 {
			t.Error("the administrator's removal kept a row")
		}

		// Disabled: gone; enabled again: not back.
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		off := false
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		on := true
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &on}); err != nil {
			t.Fatal(err)
		}
		if v, _ := f.s.Remembered(ctx, req.Remembered); v != nil || f.count(t, &Remembered{}) != 0 {
			t.Error("disabled user's row survived")
		}

		// A passkey-alone row ends when passkeys may no longer sign in on their own.
		f.passkeySignIn(t, true)
		alone := Remembered{ID: uuid.Must(uuid.NewV7()), UserID: f.alice.ID, AMR: "hwk", Factors: directory.FactorPasskeyAlone,
			AuthTime: f.s.ts(), PublicKey: b64(t, key.spki(t)), CreatedAt: f.s.ts(), LastUsedAt: f.s.ts(), ExpiresAt: f.s.ts().Add(RememberTTL)}
		if err := f.gdb.Create(&alone).Error; err != nil {
			t.Fatal(err)
		}
		_, kept := f.rememberMe(t, "alice", "/profile/", key, "")
		f.passkeySignIn(t, false)
		if f.row(t, alone.ID) != nil || f.row(t, *kept.Remembered) == nil {
			t.Errorf("passkey sign-in off: alone %v, password kept %v", f.row(t, alone.ID) != nil, f.row(t, *kept.Remembered) != nil)
		}

		// ×: the row and alice's sessions in this browser.
		o, req = f.rememberMe(t, "alice", "/profile/", key, "")
		fg, err := f.s.Forget(ctx, req, o.Cookie, "page")
		if err != nil || fg.UserID != f.alice.ID || len(fg.Sessions) != 1 || f.row(t, *req.Remembered) != nil {
			t.Errorf("forget: %+v %v", fg, err)
		}
		if evs := f.action(t, "remember.forget"); len(evs) != 1 || !strings.Contains(evs[0].Detail, `"via":"page"`) {
			t.Errorf("forget events: %+v", evs)
		}
		// Another browser's from My profile; a foreign id ends nothing.
		_, other := f.rememberMe(t, "alice", "/profile/", key, "")
		if ended, err := f.s.ForgetByID(ctx, f.alice, uuid.New()); ended || err != nil {
			t.Errorf("foreign id: %v %v", ended, err)
		}
		if ended, err := f.s.ForgetByID(ctx, f.alice, *other.Remembered); !ended || err != nil || f.row(t, *other.Remembered) != nil {
			t.Errorf("another browser's: %v %v", ended, err)
		}

		// Expired user: not valid, purged.
		_, req = f.rememberMe(t, "alice", "/profile/", key, "")
		past := f.clock.Add(-time.Hour)
		if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("expires_at", past).Error; err != nil {
			t.Fatal(err)
		}
		if v, _ := f.s.Remembered(ctx, req.Remembered); v != nil {
			t.Error("expired user's row valid")
		}
		if _, err := f.s.PurgeExpired(ctx, *f.clock); err != nil {
			t.Fatal(err)
		}
		if f.row(t, *req.Remembered) != nil {
			t.Error("expired user's row not purged")
		}
	})
}

// TestRememberUpgrade: a step-up writes the gained kinds back into this browser's row of the same
// user without mail, leaving proved_at, auth_time and expires_at (tasks 2.14).
func TestRememberUpgrade(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		key := newBrowserKey(t)
		o, req := f.rememberMe(t, "alice", "/profile/", key, "")
		before := f.row(t, *req.Remembered)
		*f.clock = f.clock.Add(time.Minute)
		err := f.gdb.Transaction(func(tx *gorm.DB) error {
			return f.s.upgradeRemembered(tx, f.alice, req, methods{AMR: "otp mail mfa", Factors: "totp mail"})
		})
		if err != nil {
			t.Fatal(err)
		}
		after := f.row(t, *req.Remembered)
		if after.Factors != "password totp" || strings.Contains(after.AMR, "mail") || !strings.Contains(after.AMR, "otp") ||
			!after.AuthTime.Equal(before.AuthTime) || !after.ExpiresAt.Equal(before.ExpiresAt) || (after.ProvedAt == nil) != (before.ProvedAt == nil) {
			t.Errorf("upgrade: %+v -> %+v", before, after)
		}
		_ = o
		// Another user's row is left alone.
		bob := f.bob(t)
		err = f.gdb.Transaction(func(tx *gorm.DB) error {
			return f.s.upgradeRemembered(tx, bob, req, methods{AMR: "hwk", Factors: "passkey"})
		})
		if err != nil || f.row(t, *req.Remembered).Factors != "password totp" {
			t.Errorf("bob's upgrade touched alice's row: %v", err)
		}
	})
}

// TestResumeRechecks: the post re-checks what the page decided: an email no longer verified and My
// profile's floor raised lead to the password page, the row kept; the resumed session holds no
// recent proof, so a removal in My profile asks for one (review L1, L2).
func TestResumeRechecks(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.counting()
		f.secondFactors(t)
		key := newBrowserKey(t)
		o, req := f.rememberMe(t, "alice", "/profile/", key, "")
		f.enrolTOTP(t, f.cur(t, o.Cookie))
		id := *req.Remembered
		post := func() Resumed {
			t.Helper()
			d, err := f.s.StartResume(ctx, req, "", "/profile/", true)
			if err != nil || d.Next != ResumeChallenge {
				t.Fatalf("start: %+v %v", d, err)
			}
			r, err := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, id), "/profile/")
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		// Unverified between the page and the post.
		d, _ := f.s.StartResume(ctx, req, "", "/profile/", true)
		f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", false)
		if r, _ := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, id), "/profile/"); r.Next != ResumePassword || r.Clear || f.row(t, id) == nil {
			t.Errorf("unverified at the post: %+v", r)
		}
		f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", true)
		// The floor raised between the page and the post.
		d, _ = f.s.StartResume(ctx, req, "", "/profile/", true)
		f.secondFactors(t, "totp")
		if r, _ := f.s.Resume(ctx, req, "", d.Challenge, key.sign(t, d.Challenge, id), "/profile/"); r.Next != ResumePassword || f.row(t, id) == nil {
			t.Errorf("floor raised at the post: %+v", r)
		}
		f.secondFactors(t)
		// A row with a recent proof time: the resumed session has none.
		now := f.s.ts()
		f.gdb.Model(&Remembered{}).Where("id = ?", id).Update("proved_at", now)
		r := post()
		cur := f.cur(t, r.Cookie)
		if r.Next != ResumeDone || cur.Session.ProvedAt != nil || f.s.Proved(cur) {
			t.Fatalf("resumed: %+v %+v", r, cur.Session)
		}
		if err := f.s.RemoveTOTP(ctx, cur); !errors.Is(err, ErrProofRequired) {
			t.Errorf("removal after a resume: %v", err)
		}
		if c := f.counts(t); c["signin/success"] != 1 || c["resume/success"] != 1 {
			t.Errorf("counts: %v", c)
		}
	})
}

// TestRememberUpgradeThroughStepUp: a step-up in the remembered browser writes the gained kind into
// the row, the next resume brings it; a mail code is never written back.
func TestRememberUpgradeThroughStepUp(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		key := newBrowserKey(t)
		o, req := f.rememberMe(t, "alice", "/profile/", key, "")
		seed, _ := f.enrolTOTP(t, f.cur(t, o.Cookie))
		cur := f.cur(t, o.Cookie)
		*f.clock = f.clock.Add(time.Minute)
		if _, err := f.s.StepUp(ctx, cur, o.Cookie, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, req); err != nil {
			t.Fatal(err)
		}
		row := f.row(t, *req.Remembered)
		if row.Factors != "password totp" || !strings.Contains(row.AMR, "otp") {
			t.Fatalf("written back: %+v", row)
		}
		r, err := f.resumeOf(t, req, "", wikiReturn, key)
		if err != nil || r.Next != ResumeDone {
			t.Fatal(r, err)
		}
		if s := f.sessionOf(t, r.Cookie, f.s.mustApp(t, wikiReturn)); s == nil || s.Factors != "password totp" {
			t.Errorf("resumed session: %+v", s)
		}
		// Mail alone gained: nothing written.
		err = f.gdb.Transaction(func(tx *gorm.DB) error {
			return f.s.upgradeRemembered(tx, f.alice, req, methods{AMR: "mail mfa", Factors: "mail"})
		})
		if err != nil || f.row(t, *req.Remembered).Factors != "password totp" {
			t.Errorf("mail written back: %v %+v", err, f.row(t, *req.Remembered))
		}
		// A session with a mail code: remembered without it.
		var made Remembered
		err = f.gdb.Transaction(func(tx *gorm.DB) error {
			c, err := f.s.makeRemembered(tx, f.alice, Session{AMR: "pwd mail mfa", Factors: "password mail", AuthTime: f.s.ts()}, b64(t, key.spki(t)), testDevice, Requester{}, "profile")
			if err != nil || c == "" {
				return errors.New("no row")
			}
			return tx.Where("id = ?", *f.s.OpenRemembered(c)).Take(&made).Error
		})
		if err != nil || made.Factors != "password" || made.AMR != "pwd" {
			t.Errorf("mail fallback remembered: %+v %v", made, err)
		}
	})
}

// TestRememberSliding: every resume moves the end to 30 days later; there is no maximum age.
func TestRememberSliding(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.remembering(t)
		key := newBrowserKey(t)
		_, req := f.rememberMe(t, "alice", "/profile/", key, "")
		made := f.row(t, *req.Remembered)
		for range 4 {
			*f.clock = f.clock.Add(6 * 24 * time.Hour)
			r, err := f.resumeOf(t, req, "", wikiReturn, key)
			if err != nil || r.Next != ResumeDone {
				t.Fatalf("resume after %s: %+v %v", f.clock.Sub(made.CreatedAt), r, err)
			}
			f.gdb.Where("user_id = ?", f.alice.ID).Delete(&Session{})
		}
		row := f.row(t, *req.Remembered)
		if !row.ExpiresAt.Equal(f.s.ts().Add(RememberTTL)) || !row.AuthTime.Equal(made.AuthTime) {
			t.Errorf("slid: %+v", row)
		}
		// 30 days without use: gone.
		*f.clock = f.clock.Add(RememberTTL + time.Second)
		if v, _ := f.s.Remembered(ctx, req.Remembered); v != nil {
			t.Error("valid after 30 days unused")
		}
	})
}

// TestRememberPasskeySignIn: a passkey sign-in carries the choice of the first page.
func TestRememberPasskeySignIn(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.passkeySignIn(t, true)
		k, _, err := f.registerKind(t, f.current(t), true, true)
		if err != nil {
			t.Fatal(err)
		}
		po, err := f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		req := requester
		req.Choice = Choice{Remember: true, Key: newBrowserKey(t).spki(t)}
		out, err := f.s.PasskeyLogin(ctx, "", po.State, k.Assert(po.JSON, true), "/profile/", req, "")
		if err != nil || out.Cookie == "" || out.Remember == "" {
			t.Fatalf("passkey: %+v %v", out, err)
		}
		row := f.row(t, *f.s.OpenRemembered(out.Remember))
		if row == nil || !row.Factors.Has(directory.FactorPasskeyAlone) {
			t.Errorf("row: %+v", row)
		}
	})
}

// TestRememberAuditAddress: the events carry the client address the request's context gives, none
// where IDP_AUDIT_CLIENT_ADDRESS=none gives none.
func TestRememberAuditAddress(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		for _, addr := range []string{"203.0.113.7", ""} {
			c := clientaddr.With(ctx, addr)
			r := requester
			r.Choice = Choice{Remember: true, Key: newBrowserKey(t).spki(t)}
			if _, err := f.s.Login(c, "", "alice", "correct horse battery", "/profile/", r, ""); err != nil {
				t.Fatal(err)
			}
			evs := f.action(t, "remember.create")
			got := evs[len(evs)-1].ClientAddr
			if addr == "" && got != nil || addr != "" && (got == nil || *got != addr) {
				t.Errorf("address %q: %v", addr, got)
			}
		}
	})
}

// TestForgetDeletedUser: × for a user deleted meanwhile ends nothing more and fails nothing.
func TestForgetDeletedUser(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		_, req := f.rememberMe(t, "alice", "/profile/", newBrowserKey(t), "")
		if err := f.dir.DeleteUser(ctx, directory.System, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if fg, err := f.s.Forget(ctx, req, "", "page"); err != nil || len(fg.Sessions) != 0 {
			t.Errorf("forget: %+v %v", fg, err)
		}
	})
}
