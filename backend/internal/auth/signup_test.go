package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

const ninaPassword = "correct horse"

// signupFixture opens sign-up for the default into the folder signups.
type signupFixture struct {
	*fixture
	signups directory.Folder
	admin   directory.Actor
	next    int
}

// fresh is a client at an address not used before, so that address counts stay out of the way.
func (f *signupFixture) fresh() Requester {
	f.next++
	return Requester{Addr: netip.AddrFrom4([4]byte{192, 0, 2, byte(f.next)}), UserAgent: "test"}
}

func signupEach(t *testing.T, approval bool, fn func(t *testing.T, f *signupFixture)) {
	each(t, func(t *testing.T, f *fixture) {
		sf := &signupFixture{fixture: f, admin: directory.Actor{ID: f.alice.ID, Name: "alice"}}
		var err error
		if sf.signups, err = f.dir.CreateFolder(ctx, sf.admin, directory.RootID, "signups"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.UpdatePolicy(ctx, sf.admin, directory.PolicyPatch{
			AllowSignup: setBool(true), RequireApproval: setBool(approval), SignupFolderID: setID(&sf.signups.ID),
		}, nil); err != nil {
			t.Fatal(err)
		}
		fn(t, sf)
	})
}

func setBool(v bool) directory.Change[bool] { return directory.Change[bool]{Set: true, Value: &v} }
func setID(v *uuid.UUID) directory.Change[uuid.UUID] {
	return directory.Change[uuid.UUID]{Set: true, Value: v}
}

func ninaForm() SignUpForm {
	return SignUpForm{Username: "nina", Email: "nina@example.org", DisplayName: "Nina Ruiz", Return: "/profile/"}
}

func addrN(i int) Requester {
	return Requester{Addr: netip.AddrFrom4([4]byte{203, 0, 113, byte(i)}), UserAgent: "test"}
}

// signUp posts f and returns the token mailed.
func (f *signupFixture) signUp(t *testing.T, form SignUpForm) string {
	t.Helper()
	n := len(f.mail.sent)
	if err := f.s.RequestSignUp(ctx, form, f.fresh()); err != nil {
		t.Fatal(err)
	}
	if len(f.mail.sent) != n+1 {
		t.Fatal("no verification mail")
	}
	return f.mail.token(t)
}

func (f *signupFixture) complete(t *testing.T, token string) SignUpResult {
	t.Helper()
	res, err := f.s.CompleteSignUp(ctx, token, "")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSignUpRequest(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		// Form refusals.
		for name, tt := range map[string]struct {
			mod  func(*SignUpForm)
			want func(error) bool
		}{
			"username": {func(s *SignUpForm) { s.Username = "a@b" }, func(err error) bool {
				var ie *directory.InvalidError
				return errors.As(err, &ie) && ie.Field == "username"
			}},
			"taken": {func(s *SignUpForm) { s.Username = "ALICE" }, func(err error) bool {
				var ce *directory.ConflictError
				return errors.As(err, &ce) && ce.Field == "username"
			}},
		} {
			form := ninaForm()
			tt.mod(&form)
			form.Email = strings.ReplaceAll(name, " ", "-") + "@example.org"
			if err := f.s.RequestSignUp(ctx, form, addrN(1)); !tt.want(err) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if len(f.mail.sent) != 0 {
			t.Errorf("mail sent for a refused form")
		}

		// A known address gets the same answer and a mail.
		form := ninaForm()
		form.Email = "alice@example.org"
		if err := f.s.RequestSignUp(ctx, form, addrN(2)); err != nil || len(f.mail.sent) != 1 || f.mail.sent[0].To != "alice@example.org" {
			t.Errorf("known address: %v, %d mails", err, len(f.mail.sent))
		}
		// The verification mail echoes nothing typed.
		m := f.mail.sent[0]
		if m.Template != mail.SignupVerify || len(m.Data) != 2 || field(m, "Issuer") == "" || !strings.HasPrefix(field(m, "Link"), "https://www.idp.acmealias.org/signup/verify?token=") {
			t.Errorf("mail: %+v", m)
		}
		for _, v := range texts(m) {
			for _, typed := range []string{"nina", "Nina Ruiz", "alice@example.org"} {
				if strings.Contains(v, typed) {
					t.Errorf("mail data %q contains %q", v, typed)
				}
			}
		}
		// Nothing stored.
		if _, err := f.dir.UserByLogin(ctx, "nina"); !errors.Is(err, directory.ErrNotFound) {
			t.Errorf("user created at submit: %v", err)
		}

		// Closed: 403 path, nothing sent.
		if _, err := f.dir.UpdatePolicy(ctx, f.admin, directory.PolicyPatch{AllowSignup: setBool(false)}, nil); err != nil {
			t.Fatal(err)
		}
		if err := f.s.RequestSignUp(ctx, ninaForm(), addrN(3)); !errors.Is(err, ErrSignupClosed) || len(f.mail.sent) != 1 {
			t.Errorf("closed: %v", err)
		}
	})
}

func TestSignUpThrottle(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		// One email address: the sixth within a second is refused, without mail.
		for i := range 5 {
			if err := f.s.RequestSignUp(ctx, ninaForm(), addrN(10+i)); err != nil {
				t.Fatal(err)
			}
		}
		var th *ThrottledError
		if err := f.s.RequestSignUp(ctx, ninaForm(), addrN(20)); !errors.As(err, &th) || len(f.mail.sent) != 5 {
			t.Errorf("sixth: %v, %d mails", err, len(f.mail.sent))
		}
		// Ten sign-ups from one address do not touch that address's sign-in count.
		for i := range 10 {
			form := ninaForm()
			form.Email = fmt.Sprintf("n%d@example.org", i)
			_ = f.s.RequestSignUp(ctx, form, requester)
		}
		if _, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", requester, ""); err != nil {
			t.Errorf("sign-in after sign-ups: %v", err)
		}
	})
}

func TestSignUpMailCap(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		post := func(i int) {
			t.Helper()
			form := ninaForm()
			form.Email = fmt.Sprintf("v%d@example.org", i)
			if err := f.s.RequestSignUp(ctx, form, addrN(i)); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 32 {
			post(i)
		}
		if len(f.mail.sent) != 30 || f.pendingCount(t) != 30 {
			t.Errorf("%d mails and %d pending sign-ups, want 30 each", len(f.mail.sent), f.pendingCount(t))
		}
		logged := f.log.String()
		if strings.Count(logged, "signup mail cap reached") != 1 || strings.Contains(logged, "v30@") || strings.Contains(logged, "v31@") {
			t.Errorf("cap warning:\n%s", logged)
		}
		*f.clock = f.clock.Add(time.Minute)
		post(40)
		if len(f.mail.sent) != 31 {
			t.Error("next minute sends nothing")
		}
	})
}

// pending inserts a pending sign-up directly and returns its token.
func (f *signupFixture) pending(t *testing.T, row pendingSignup, expires time.Time) string {
	t.Helper()
	token, th := newToken()
	row.ID, row.TokenHash, row.CreatedAt, row.ExpiresAt = uuid.Must(uuid.NewV7()), th, db.UTC(expires.Add(-SignupTTL)), db.UTC(expires)
	if err := f.gdb.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *signupFixture) pendingCount(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.gdb.Model(&pendingSignup{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSignUpToken(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		token := f.signUp(t, ninaForm())
		if len(token) != signupTokenLen || !strings.Contains(field(f.mail.sent[len(f.mail.sent)-1], "Link"), "/signup/verify?token="+token) {
			t.Errorf("link: %q", field(f.mail.sent[len(f.mail.sent)-1], "Link"))
		}
		var rows []pendingSignup
		f.gdb.Find(&rows)
		if len(rows) != 1 {
			t.Fatalf("%d pending rows", len(rows))
		}
		st := rows[0]
		raw, _ := json.Marshal(st)
		if strings.Contains(string(raw), token) {
			t.Errorf("token stored: %s", raw)
		}
		if st.ID.Version() != 7 || st.Username != "nina" || st.DisplayName != "Nina Ruiz" || st.ReturnTarget != "/profile/" ||
			st.TokenHash != kek.Hash(token) || !st.ExpiresAt.Equal(st.CreatedAt.Add(SignupTTL)) {
			t.Errorf("row: %+v", st)
		}
		// Expired: the same token 24 hours on.
		*f.clock = f.clock.Add(SignupTTL)
		if r := f.complete(t, token); r.Status != SignUpInvalid {
			t.Errorf("expired: %+v", r)
		}
		if r, _ := f.s.OpenSignUp(ctx, token); r.Status != SignUpInvalid {
			t.Errorf("expired GET: %+v", r)
		}
		// Wrong length: invalid without a query.
		for _, bad := range []string{"", token[:42], token + "x"} {
			if r, err := f.s.OpenSignUp(ctx, bad); err != nil || r.Status != SignUpInvalid {
				t.Errorf("%q: %+v %v", bad, r, err)
			}
		}

		// A long return target is kept whole.
		long := ninaForm()
		long.Return = "/oauth2/authorize?client_id=crm&state=" + strings.Repeat("x", 2000-38)
		token = f.signUp(t, long)
		if r, err := f.s.OpenSignUp(ctx, token); err != nil || r.Return != long.Return || len(token) != signupTokenLen {
			t.Errorf("long return: %d characters, return kept %v, %v", len(token), r.Return == long.Return, err)
		}

		// A database failure is an error, not an invalid link.
		failing := func(db *gorm.DB) {
			if db.Statement.Table == "pending_signups" {
				_ = db.AddError(errors.New("database unavailable"))
			}
		}
		if err := f.gdb.Callback().Query().Before("gorm:query").Register("test:fail_pending", failing); err != nil {
			t.Fatal(err)
		}
		_, err := f.s.OpenSignUp(ctx, token)
		_ = f.gdb.Callback().Query().Remove("test:fail_pending")
		if err == nil {
			t.Error("database failure answered as a link status")
		}
		if strings.Contains(f.log.String(), token) {
			t.Error("token logged")
		}
	})
}

func TestSignUpComplete(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		token := f.signUp(t, ninaForm())
		// GET creates nothing.
		if r, err := f.s.OpenSignUp(ctx, token); err != nil || r.Status != SignUpReady || r.Username != "nina" || r.Email != "nina@example.org" {
			t.Errorf("open: %+v %v", r, err)
		}
		if _, err := f.dir.UserByLogin(ctx, "nina"); !errors.Is(err, directory.ErrNotFound) {
			t.Error("created by opening the link")
		}

		// Created, without a password; the flow continues at "Choose a password".
		prev := f.login(t, "correct horse battery")
		res, err := f.s.CompleteSignUp(ctx, token, "de")
		if err != nil || res.Status != SignUpCreated || res.Flow == "" || res.Return != "/profile/" {
			t.Fatalf("complete: %+v %v", res, err)
		}
		nina, err := f.dir.UserByLogin(ctx, "nina")
		// The account takes the confirming page's language (signup › Sign-up language).
		if err != nil || nina.FolderID != f.signups.ID || !nina.EmailVerified || !nina.Active(f.s.now()) || nina.Locale != "de" {
			t.Fatalf("nina: %+v %v", nina, err)
		}
		if h, _ := storedHash(f.gdb, nina.ID); h != "" {
			t.Error("a password before the flow chose one")
		}
		if p, err := f.s.NewPasswordPage(ctx, res.Flow); err != nil || p.Name != "nina" || p.Return != "/profile/" {
			t.Errorf("new-password page: %+v %v", p, err)
		}
		// Her password, then the session (the setting needs nothing here), the previous session ended;
		// no confirm code: the link proved the address.
		n := len(f.mail.sent)
		out, ret, err := f.s.SetNewPassword(ctx, res.Flow, ninaPassword, requester, prev)
		if err != nil || out.Cookie == "" || ret != "/profile/" {
			t.Fatalf("new password: %+v %q %v", out, ret, err)
		}
		for _, m := range f.mail.sent[n:] {
			if m.Template == mail.Code {
				t.Error("a confirm code after the sign-up link")
			}
		}
		if f.valid(t, prev) {
			t.Error("previous session kept")
		}
		cur, _ := f.s.Session(ctx, out.Cookie, AppProfile)
		if cur == nil || cur.User.ID != nina.ID || cur.Session.AMR != "pwd" || cur.Session.Factors != "password" {
			t.Errorf("session: %+v", cur)
		}
		var evs []directory.AuditEvent
		f.gdb.Where("target_id = ? AND action IN ?", nina.ID, []string{"user.create", "user.password.set"}).Find(&evs)
		if len(evs) != 2 || evs[0].ActorName != "nina" || evs[1].ActorName != "nina" || !slices.ContainsFunc(evs, func(e directory.AuditEvent) bool {
			return e.Action == "user.password.set" && e.Detail == `{"via":"signup"}`
		}) {
			t.Errorf("events: %+v", evs)
		}
		if o, err := f.s.Login(ctx, "", "nina", ninaPassword, "/profile/", requester, ""); err != nil || o.Cookie == "" {
			t.Errorf("sign-in: %+v %v", o, err)
		}
		// Replays: again, and after deletion.
		if r := f.complete(t, token); r.Status != SignUpExists {
			t.Errorf("again: %+v", r)
		}
		if err := f.dir.DeleteUser(ctx, f.admin, cur.User.ID); err != nil {
			t.Fatal(err)
		}
		if r := f.complete(t, token); r.Status != SignUpExists {
			t.Errorf("after rejection: %+v", r)
		}
		if strings.Contains(f.log.String(), token) {
			t.Error("token logged")
		}
	})
}

func TestSignUpReplays(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		// Two links for the same person: the second finds the account (#4).
		first, second := f.signUp(t, ninaForm()), f.signUp(t, ninaForm())
		if r := f.complete(t, first); r.Status != SignUpCreated {
			t.Fatalf("first: %+v", r)
		}
		if r := f.complete(t, second); r.Status != SignUpExists {
			t.Errorf("second link: %+v", r)
		}
		// Username taken by someone else meanwhile.
		form := ninaForm()
		form.Username, form.Email = "omar", "omar@example.org"
		omar := f.signUp(t, form)
		if _, err := f.dir.CreateUser(ctx, f.admin, directory.RootID, directory.UserInput{Username: "omar", Email: "other@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		for _, r := range []SignUpResult{must(f.s.OpenSignUp(ctx, omar)), f.complete(t, omar)} {
			if r.Status != SignUpTaken || r.Field != "username" || r.Email != "omar@example.org" {
				t.Errorf("taken username: %+v", r)
			}
		}
		// Email taken by an administrator's user meanwhile.
		form.Username, form.Email = "pat", "pat@example.org"
		pat := f.signUp(t, form)
		if _, err := f.dir.CreateUser(ctx, f.admin, directory.RootID, directory.UserInput{Username: "patricia", Email: "PAT@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		if r := f.complete(t, pat); r.Status != SignUpTaken || r.Field != "email" {
			t.Errorf("taken email: %+v", r)
		}
		// Switched off, folder deleted.
		form.Username, form.Email = "quinn", "quinn@example.org"
		quinn := f.signUp(t, form)
		if _, err := f.dir.UpdatePolicy(ctx, f.admin, directory.PolicyPatch{AllowSignup: setBool(false)}, nil); err != nil {
			t.Fatal(err)
		}
		if r := f.complete(t, quinn); r.Status != SignUpClosed {
			t.Errorf("switched off: %+v", r)
		}
		if _, err := f.dir.UpdatePolicy(ctx, f.admin, directory.PolicyPatch{AllowSignup: setBool(true)}, nil); err != nil {
			t.Fatal(err)
		}
		other, _ := f.dir.CreateFolder(ctx, f.admin, directory.RootID, "other")
		if _, err := f.dir.UpdatePolicy(ctx, f.admin, directory.PolicyPatch{SignupFolderID: setID(&other.ID)}, nil); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.DeleteFolder(ctx, f.admin, other.ID); err != nil {
			t.Fatal(err)
		}
		if r := f.complete(t, quinn); r.Status != SignUpClosed {
			t.Errorf("folder deleted: %+v", r)
		}
		// Altered by one character; 25 hours later.
		if _, err := f.dir.UpdatePolicy(ctx, f.admin, directory.PolicyPatch{SignupFolderID: setID(&f.signups.ID)}, nil); err != nil {
			t.Fatal(err)
		}
		alt := []byte(quinn)
		alt[len(alt)/2] ^= 1
		if r := f.complete(t, string(alt)); r.Status != SignUpInvalid {
			t.Errorf("altered: %+v", r)
		}
		// A token no pending sign-up has.
		if r := f.complete(t, strings.Repeat("A", signupTokenLen)); r.Status != SignUpInvalid {
			t.Errorf("unknown token: %+v", r)
		}
		// The quinn link works again once open (expiry: TestSignUpToken).
		if r := f.complete(t, quinn); r.Status != SignUpCreated {
			t.Errorf("reopened: %+v", r)
		}
	})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestSignUpApproval(t *testing.T) {
	signupEach(t, true, func(t *testing.T, f *signupFixture) {
		acl := access.New(f.gdb, f.dir)
		f.s.Approvers = func(c2 context.Context, id uuid.UUID) ([]uuid.UUID, error) { return acl.Holders(c2, access.Write, id) }
		uma, _ := f.dir.CreateUser(ctx, f.admin, directory.RootID, directory.UserInput{Username: "uma", Email: "uma@example.org", DisplayName: "Uma Lindqvist", Enabled: true})
		pat, _ := f.dir.CreateUser(ctx, f.admin, directory.RootID, directory.UserInput{Username: "pat", Email: "pat@example.org", Enabled: true})
		if _, err := acl.GrantAsSystem(ctx, f.signups.ID, uma.ID, access.Write, true); err != nil {
			t.Fatal(err)
		}
		if _, err := acl.GrantAsSystem(ctx, f.signups.ID, pat.ID, access.Write, false); err != nil {
			t.Fatal(err)
		}
		token := f.signUp(t, ninaForm())
		before := len(f.mail.sent)
		res := f.complete(t, token)
		if res.Status != SignUpAwaiting || res.Flow != "" {
			t.Fatalf("awaiting: %+v", res)
		}
		if n := f.count(t, &Session{}); n != 0 {
			t.Errorf("%d sessions", n)
		}
		nina, _ := f.dir.UserByLogin(ctx, "nina")
		approvals := f.mail.sent[before:]
		if len(approvals) != 1 || approvals[0].To != "uma@example.org" || approvals[0].Template != mail.SignupApproval {
			t.Fatalf("approval mails: %+v", approvals)
		}
		d := approvals[0].Data
		if d["Name"] != "Uma Lindqvist" || d["NewName"] != "Nina Ruiz" || d["Folder"] != "/signups" ||
			d["Link"] != "https://www.idp.acmealias.org/admin/objects/"+nina.ID.String()+"/attributes" ||
			d["ListLink"] != "https://www.idp.acmealias.org/admin/approvals" {
			t.Errorf("approval data: %+v", d)
		}
		// Sign-in while awaiting: no password yet, and no sign-in code until approved.
		if o, err := f.s.StartSignIn(ctx, "nina", "", addrN(97)); err != nil || o.Next != NextPassword || len(f.mail.sent) != before+1 {
			t.Errorf("awaiting sign-in: %+v %v", o, err)
		}
		if _, err := f.s.Login(ctx, "", "nina", "wrong horse", "/profile/", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("awaiting, a password: %v", err)
		}
		// Forgot password: nothing for an awaiting user.
		n := len(f.mail.sent)
		if out, err := f.s.StartSignIn(ctx, "nina", "", addrN(99)); err == nil {
			_, _ = f.s.Forgot(ctx, out.Flow, "", addrN(99))
		}
		if len(f.mail.sent) != n {
			t.Error("reset mail to an awaiting user")
		}
		// A session inserted by hand is deleted on use, and purged.
		cookie, th := newToken()
		now := f.s.ts()
		if err := f.gdb.Create(&Session{ID: uuid.Must(uuid.NewV7()), TokenHash: th, App: AppProfile, UserID: nina.ID, AuthTime: now, AMR: "pwd", Factors: "password",
			LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
		if f.valid(t, cookie) || f.count(t, &Session{}) != 0 {
			t.Error("awaiting user's session kept")
		}
		f.gdb.Create(&Session{ID: uuid.Must(uuid.NewV7()), TokenHash: th, App: AppProfile, UserID: nina.ID, AuthTime: now, AMR: "pwd", Factors: "password", LastSeenAt: now, ExpiresAt: now.Add(time.Hour)})
		if _, err := f.s.PurgeExpired(ctx, f.s.now()); err != nil || f.count(t, &Session{}) != 0 {
			t.Errorf("purge kept the awaiting user's session: %v", err)
		}

		// A second awaiting user within the hour: uma not mailed again.
		form := ninaForm()
		form.Username, form.Email = "omar", "omar@example.org"
		n = len(f.mail.sent)
		if r := f.complete(t, f.signUp(t, form)); r.Status != SignUpAwaiting {
			t.Fatal(r)
		}
		if len(f.mail.sent) != n+1 {
			t.Errorf("uma mailed again: %+v", f.mail.sent[n:])
		}

		// Disabled and awaiting: the generic answer.
		disabled := false
		if _, err := f.dir.UpdateUser(ctx, f.admin, nina.ID, directory.UserPatch{Enabled: &disabled}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Login(ctx, "", "nina", ninaPassword, "/profile/", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("disabled awaiting: %v", err)
		}
		// SendApproved: not to a disabled user, to an active one.
		approved, _ := f.dir.ApproveUser(ctx, f.admin, nina.ID)
		n = len(f.mail.sent)
		f.s.SendApproved(approved)
		if len(f.mail.sent) != n {
			t.Error("approved mail to a disabled user")
		}
		omar, _ := f.dir.UserByLogin(ctx, "omar")
		omar, _ = f.dir.ApproveUser(ctx, f.admin, omar.ID)
		f.s.SendApproved(omar)
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.SignupApproved || f.mail.sent[n].To != "omar@example.org" ||
			field(f.mail.sent[n], "Link") != "https://www.idp.acmealias.org/login" {
			t.Errorf("approved mail: %+v", f.mail.sent[n:])
		}
		// Approved: his first sign-in is a sign-in code, then a password.
		if o, err := f.s.StartSignIn(ctx, "omar", "/profile/", addrN(98)); err != nil || o.Next != NextCode {
			t.Errorf("approved user's sign-in: %+v %v", o, err)
		}

		// Nobody holds write: a warning naming the user.
		if err := f.gdb.Where("principal_id = ?", uma.ID).Delete(&access.Entry{}).Error; err != nil {
			t.Fatal(err)
		}
		form.Username, form.Email = "rita", "rita@example.org"
		if r := f.complete(t, f.signUp(t, form)); r.Status != SignUpAwaiting {
			t.Fatal(r)
		}
		rita, _ := f.dir.UserByLogin(ctx, "rita")
		if !strings.Contains(f.log.String(), "signup awaits approval, no approver") || !strings.Contains(f.log.String(), rita.ID.String()) {
			t.Errorf("no warning:\n%s", f.log.String())
		}
		if strings.Contains(f.log.String(), token) {
			t.Error("token logged")
		}
	})
}

func TestSignUpPurge(t *testing.T) {
	signupEach(t, false, func(t *testing.T, f *signupFixture) {
		now := f.s.now()
		f.pending(t, pendingSignup{Username: "old", Email: "old@example.org", DisplayName: "old"}, now.Add(-time.Minute))
		f.pending(t, pendingSignup{Username: "new", Email: "new@example.org", DisplayName: "new"}, now.Add(time.Hour))
		if n, err := f.s.PurgeExpired(ctx, now); err != nil || n != 1 {
			t.Errorf("purge: %d %v", n, err)
		}
		var rows []pendingSignup
		f.gdb.Find(&rows)
		if len(rows) != 1 || rows[0].Username != "new" {
			t.Errorf("left: %+v", rows)
		}
	})
}
