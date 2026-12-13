package auth

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

var ctx = context.Background()

var testKeys = kek.New(bytes.Repeat([]byte("k"), 32))

// recorder is a Mailer that runs jobs at once and keeps the messages.
type recorder struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (r *recorder) Go(job func(ctx context.Context)) { job(context.Background()) }
func (r *recorder) Send(_ context.Context, m mail.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return nil
}

// token returns the token of the last link sent.
func (r *recorder) token(t *testing.T) string {
	t.Helper()
	if len(r.sent) == 0 {
		t.Fatal("no mail sent")
	}
	u, err := url.Parse(field(r.sent[len(r.sent)-1], "Link"))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token")
}

type fixture struct {
	s     *Service
	dir   *directory.Service
	gdb   *gorm.DB
	mail  *recorder
	log   *bytes.Buffer
	clock *time.Time
	alice directory.User
}

var requester = Requester{Addr: netip.MustParseAddr("198.51.100.9"), UserAgent: "Mozilla/5.0 (X11; Linux)", Device: testDevice}

func each(t *testing.T, fn func(t *testing.T, f *fixture)) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := &fixture{gdb: gdb, mail: &recorder{}, log: &bytes.Buffer{}}
		log := slog.New(slog.NewTextHandler(f.log, nil))
		f.dir = directory.New(gdb, log)
		clock := time.Now().UTC()
		f.clock = &clock
		f.s = New(gdb, f.dir, NewHasher(pepperA, nil), f.mail,
			Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
		f.s.now = func() time.Time { return *f.clock }
		plainHooks(f.s)
		var err error
		f.alice, err = f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "alice", Email: "Alice@Example.org", DisplayName: "Alice", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		// Verified, as a user who has signed in before: the tests of the verification step
		// (verify_test.go) start from an unverified user of their own.
		if err := gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", true).Error; err != nil {
			t.Fatal(err)
		}
		f.alice.EmailVerified = true
		f.setPassword(t, f.s.hasher, "correct horse battery")
		fn(t, f)
	})
}

func (f *fixture) setPassword(t *testing.T, h *Hasher, pw string) {
	t.Helper()
	hash, err := h.Hash(ctx, pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.gdb.Model(&credential{}).Where("id = ?", f.alice.ID).Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) login(t *testing.T, pw string) string {
	t.Helper()
	o, err := f.s.Login(ctx, "", "alice@example.org", pw, "/profile/", requester, "")
	if err != nil || o.Cookie == "" {
		t.Fatal(o, err)
	}
	return o.Cookie
}

func (f *fixture) valid(t *testing.T, cookie string) bool {
	t.Helper()
	cur, err := f.s.Session(ctx, cookie, AppProfile)
	if err != nil {
		t.Fatal(err)
	}
	return cur != nil
}

func (f *fixture) count(t *testing.T, model any) int64 {
	t.Helper()
	var n int64
	if err := f.gdb.Model(model).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) events(t *testing.T, via string) int {
	t.Helper()
	return f.eventsFor(t, f.alice.ID, via)
}

// eventsFor counts the user.password.set events of user id with via.
func (f *fixture) eventsFor(t *testing.T, id uuid.UUID, via string) int {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Where("action = ? AND target_id = ?", "user.password.set", id).Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Detail == `{"via":"`+via+`"}` {
			n++
		}
	}
	return n
}

func TestLogin(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		cur, err := f.s.Session(ctx, cookie, AppProfile)
		if err != nil || cur == nil || cur.User.ID != f.alice.ID || cur.Session.AMR != "pwd" || cur.Session.IP != "198.51.100.9" {
			t.Fatalf("session: %+v %v", cur, err)
		}
		if cur.Session.TokenHash == cookie || strings.Contains(cur.Session.TokenHash, cookie) {
			t.Error("the stored hash is the cookie")
		}
		// Signing in again rotates: the old session is gone.
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", requester, cookie)
		again := o.Cookie
		if err != nil || again == cookie || f.valid(t, cookie) || !f.valid(t, again) {
			t.Errorf("rotation: %v", err)
		}

		_, wrong := f.s.Login(ctx, "", "alice", "wrong horse battery", "/", requester, "")
		disabled := false
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &disabled}); err != nil {
			t.Fatal(err)
		}
		_, inactive := f.s.Login(ctx, "", "alice", "correct horse battery", "/", requester, "")
		_, unknown := f.s.Login(ctx, "", "bob", "correct horse battery", "/", requester, "")
		for _, err := range []error{wrong, inactive, unknown} {
			if !errors.Is(err, ErrBadCredentials) {
				t.Errorf("got %v, want ErrBadCredentials", err)
			}
		}
	})
}

func TestIdleSession(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		*f.clock = f.clock.Add(9 * time.Hour)
		if f.valid(t, cookie) {
			t.Error("idle session still valid")
		}
		if n := f.count(t, &Session{}); n != 0 {
			t.Errorf("%d sessions left", n)
		}
	})
}

func TestDisableEndsSessions(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		for _, enabled := range []bool{false, true} {
			if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &enabled}); err != nil {
				t.Fatal(err)
			}
		}
		if f.valid(t, cookie) {
			t.Error("session valid again after re-enabling")
		}
	})
}

func TestRehash(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.setPassword(t, NewHasher(pepperB, nil), "correct horse battery")
		f.s.hasher = NewHasher(pepperA, pepperB)
		f.login(t, "correct horse battery")
		h, err := storedHash(f.gdb, f.alice.ID)
		if err != nil || !strings.Contains(h, "pid="+pepperID(pepperA)+"$") {
			t.Errorf("hash after sign-in %q %v", h, err)
		}
		if f.events(t, "rehash") != 1 {
			t.Error("no rehash event")
		}
	})
}

func TestPurge(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.login(t, "correct horse battery")
		if n, err := f.s.PurgeExpired(ctx, f.clock.Add(time.Hour)); err != nil || n != 0 {
			t.Errorf("purged a live session: %d %v", n, err)
		}
		if n, err := f.s.PurgeExpired(ctx, f.clock.Add(200*time.Hour)); err != nil || n != 1 {
			t.Errorf("purge: %d %v", n, err)
		}
	})
}
