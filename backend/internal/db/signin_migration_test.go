package db_test

import (
	"context"
	"fmt"
	"io/fs"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/migrations"
)

// upTo is the dialect's migrations up to version n.
func upTo(t *testing.T, dialect string, n int) fstest.MapFS {
	t.Helper()
	fsys, err := migrations.FS(dialect)
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		v, err := strconv.Atoi(strings.SplitN(e.Name(), "_", 2)[0])
		if err != nil || v > n {
			continue
		}
		data, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: data}
	}
	return out
}

// carried is a settings row after migration 00003.
type carried struct {
	Required, Fallback, FirstFactor, UV *bool
	Methods                             *string
}

func bp(b bool) *bool     { return &b }
func sp(s string) *string { return &s }
func show(p any) string   { return fmt.Sprintf("%v", reflect.Indirect(reflect.ValueOf(p))) }
func (c carried) String() string {
	return fmt.Sprintf("required=%s methods=%s fallback=%s first=%s uv=%s",
		show(c.Required), show(c.Methods), show(c.Fallback), show(c.FirstFactor), show(c.UV))
}

// signInCases: second_factors as stored before the upgrade (nil: NULL), passkey_sign_in, and the
// row afterwards (design.md Decision 2).
var signInCases = []struct {
	stored *string
	alone  *bool
	want   carried
}{
	{nil, nil, carried{}},
	{sp(""), bp(false), carried{Required: bp(false), Methods: sp("totp,passkey"), Fallback: bp(false), FirstFactor: bp(false)}},
	{sp("totp"), bp(true), carried{Required: bp(true), Methods: sp("totp"), Fallback: bp(false), FirstFactor: bp(true)}},
	{sp("passkey"), nil, carried{Required: bp(true), Methods: sp("passkey"), Fallback: bp(false)}},
	{sp("totp,passkey"), nil, carried{Required: bp(true), Methods: sp("totp,passkey"), Fallback: bp(false)}},
	{sp("mail"), nil, carried{Required: bp(true), Methods: sp(""), Fallback: bp(true)}},
	{sp("totp,mail"), bp(true), carried{Required: bp(true), Methods: sp("totp"), Fallback: bp(true), FirstFactor: bp(true)}},
	{sp("passkey,mail"), nil, carried{Required: bp(true), Methods: sp("passkey"), Fallback: bp(true)}},
	{sp("totp,passkey,mail"), nil, carried{Required: bp(true), Methods: sp("totp,passkey"), Fallback: bp(true)}},
	{sp("sms,totp"), bp(false), carried{FirstFactor: bp(false)}}, // cannot occur: the strict built-in
}

func caseID(i int) string { return fmt.Sprintf("00000000-0000-0000-0000-0000000001%02d", i) }

// seedSettings writes one settings row per case into a database at migration 00002.
func seedSettings(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, c := range signInCases {
		if err := gdb.Exec(`INSERT INTO settings (id, wordmark, heading, message, accent, logo_type, logo_digest,
			background_type, background_digest, updated_at, second_factors, passkey_sign_in)
			VALUES (?, '', '', '', '', '', '', '', '', ?, ?, ?)`, caseID(i), now, c.stored, c.alone).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// readCarried reads every case's row after the migration.
func readCarried(t *testing.T, gdb *gorm.DB) []carried {
	t.Helper()
	out := make([]carried, len(signInCases))
	for i := range signInCases {
		var r struct {
			R  *bool   `gorm:"column:second_factor_required"`
			M  *string `gorm:"column:second_factor_methods"`
			F  *bool   `gorm:"column:mail_fallback"`
			P  *bool   `gorm:"column:passkey_first_factor"`
			UV *bool   `gorm:"column:second_factor_user_verification"`
			A1 *string `gorm:"column:admin_second_factor_methods"`
			A2 *bool   `gorm:"column:admin_require_user_verification"`
			A3 *bool   `gorm:"column:admin_refuse_passkey_alone"`
			A4 *bool   `gorm:"column:admin_refuse_mail_fallback"`
		}
		if err := gdb.Raw(`SELECT second_factor_required, second_factor_methods, mail_fallback, passkey_first_factor,
			second_factor_user_verification, admin_second_factor_methods, admin_require_user_verification,
			admin_refuse_passkey_alone, admin_refuse_mail_fallback FROM settings WHERE id = ?`, caseID(i)).Scan(&r).Error; err != nil {
			t.Fatal(err)
		}
		if r.A1 != nil || r.A2 != nil || r.A3 != nil || r.A4 != nil {
			t.Errorf("case %d: an admin_* column is set", i)
		}
		out[i] = carried{Required: r.R, Methods: r.M, Fallback: r.F, FirstFactor: r.P, UV: r.UV}
	}
	return out
}

func checkCarried(t *testing.T, got []carried) {
	t.Helper()
	for i, c := range signInCases {
		if got[i].String() != c.want.String() {
			t.Errorf("second_factors %s, passkey_sign_in %s:\n got %s\nwant %s", show(c.stored), show(c.alone), got[i], c.want)
		}
	}
}

// TestSignInSettingCarriedOver: 00003 translates each stored second_factors and passkey_sign_in
// (tasks 1.4), 00004 drops them, and every client gets the requirement's defaults.
func TestSignInSettingCarriedOver(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 2), nil); err != nil {
			t.Fatal(err)
		}
		seedSettings(t, gdb)
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		checkCarried(t, readCarried(t, gdb))
		for _, col := range []string{"second_factors", "passkey_sign_in"} {
			if gdb.Migrator().HasColumn("settings", col) {
				t.Errorf("settings.%s still exists", col)
			}
		}
		var c struct {
			R, UV, PA, MF bool
			M             string
		}
		if err := gdb.Raw(`SELECT require_second_factor AS r, require_user_verification AS uv, refuse_passkey_alone AS pa,
			refuse_mail_fallback AS mf, second_factor_methods AS m FROM clients WHERE id = ?`,
			"00000000-0000-0000-0000-000000000002").Scan(&c).Error; err != nil {
			t.Fatal(err)
		}
		if c.R || c.UV || c.PA || c.MF || c.M != "" {
			t.Errorf("the admin client's row has %+v, want the defaults", c)
		}
	})
}

// TestSignInMigrationRerun: on MariaDB (and PostgreSQL) a 00003 that runs again, as after a failure
// half way, then 00004, ends as a single clean run (tasks 1.5). SQLite runs each migration in a
// transaction and needs no rerun.
func TestSignInMigrationRerun(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		dialect := gdb.Dialector.Name()
		if dialect == "sqlite" {
			t.Skip("SQLite migrations are transactional")
		}
		ctx := context.Background()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 2), nil); err != nil {
			t.Fatal(err)
		}
		seedSettings(t, gdb)
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 3), nil); err != nil {
			t.Fatal(err)
		}
		// As if 00003 had not been recorded: goose runs it again.
		if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 3").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 3), nil); err != nil {
			t.Fatalf("00003 run again: %v", err)
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		checkCarried(t, readCarried(t, gdb))
	})
}
