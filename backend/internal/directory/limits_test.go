package directory

import (
	"strings"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"
)

// countStatements counts every query GORM issues on gdb from now on.
func countStatements(t *testing.T, gdb *gorm.DB) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	name := "test:count_" + strings.ReplaceAll(t.Name(), "/", "_")
	if err := gdb.Callback().Query().Before("gorm:query").Register(name, func(*gorm.DB) { n.Add(1) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gdb.Callback().Query().Remove(name) })
	return &n
}

// The choke points of request-limits design Decision 5: a value no user or client can have is
// not found without a statement.
func TestLookupLimits(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		// A 254-character address, the longest a user can have, still matches.
		local, domain := strings.Repeat("a", 64), strings.Repeat("b", 63)+"."+strings.Repeat("c", 63)+"."+strings.Repeat("d", 57)+".org"
		long := UserInput{Username: "long", Email: local + "@" + domain, Enabled: true}
		if n := len(long.Email); n != MaxLogin {
			t.Fatalf("address is %d characters", n)
		}
		u := must[User](t)(s.CreateUser(ctx, carol, RootID, long))
		if got := must[User](t)(s.UserByLogin(ctx, strings.ToUpper(long.Email))); got.ID != u.ID {
			t.Errorf("254-character address found %v", got.ID)
		}
		if _, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: strings.Repeat("x", MaxSlug), Name: "X",
			GrantTypes: []string{GrantClientCredentials}, Confidential: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ClientBySlug(ctx, strings.Repeat("x", MaxSlug)); err != nil {
			t.Errorf("64-character slug: %v", err)
		}

		n := countStatements(t, gdb)
		// Invalid UTF-8 and NUL, which PostgreSQL refuses as a parameter, are not found alike.
		odd := []string{"long\x00", "lo\xffng", long.Email + "\x00"}
		for _, login := range append([]string{"", "a" + long.Email, strings.Repeat("é", MaxLogin+1)}, odd...) {
			_, err := s.UserByLogin(ctx, login)
			wantErr(t, err, ErrNotFound)
		}
		for _, slug := range append([]string{"", strings.Repeat("x", MaxSlug+1)}, odd...) {
			_, err := s.ClientBySlug(ctx, slug)
			wantErr(t, err, ErrNotFound)
		}
		if got := n.Load(); got != 0 {
			t.Errorf("%d statements for values no user or client can have", got)
		}

		// A page's theme lookup by client_id: an over-long one is the default's alone, and is
		// not sent to the database.
		var sent atomic.Bool
		name := "test:vars_" + strings.ReplaceAll(t.Name(), "/", "_")
		if err := gdb.Callback().Query().After("gorm:query").Register(name, func(d *gorm.DB) {
			for _, v := range d.Statement.Vars {
				if str, ok := v.(string); ok && len(str) > MaxSlug {
					sent.Store(true)
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = gdb.Callback().Query().Remove(name) })
		wantDef, wantOwn := must2(t)(s.PageSettings(ctx, ""))
		for _, slug := range append([]string{strings.Repeat("x", 10_000)}, odd...) {
			def, own, err := s.PageSettings(ctx, slug)
			if err != nil || def.ID != wantDef.ID || own.ID != wantOwn.ID || own.Theme != wantOwn.Theme {
				t.Errorf("PageSettings(%.20q): %+v, %v; want the default's alone", slug, own, err)
			}
		}
		if sent.Load() {
			t.Error("over-long client_id sent to the database")
		}
	})
}
