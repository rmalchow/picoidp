package db

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/migrations"
)

// Migrate brings the schema of gdb to the newest migration: the SQL files of its dialect
// (migrations.FS); there are no Go migrations at present (migrations/README.md). On PostgreSQL and MariaDB it holds
// goose's migration lock, so concurrent starts against one database apply each migration once;
// SQLite is one file on one host. It refuses a database whose schema is newer than the binary:
// goose's Up would silently do nothing, and a database older than the baseline's schema, which it
// leaves untouched (oldSeries).
func Migrate(ctx context.Context, gdb *gorm.DB) error {
	fsys, err := migrations.FS(gdb.Dialector.Name())
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return migrate(ctx, gdb, fsys, nil)
}

// migrate is Migrate on a given set of migrations (the fixture tests' synthetic ones).
func migrate(ctx context.Context, gdb *gorm.DB, fsys fs.FS, goMigrations []*goose.Migration) error {
	if err := oldSeries(ctx, gdb); err != nil {
		return err
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	var dialect goose.Dialect
	opts := []goose.ProviderOption{goose.WithGoMigrations(goMigrations...)}
	switch name := gdb.Dialector.Name(); name {
	case "sqlite":
		dialect = goose.DialectSQLite3
	case "postgres":
		dialect = goose.DialectPostgres
		l, err := lock.NewPostgresSessionLocker()
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		opts = append(opts, goose.WithSessionLocker(l))
	case "mysql":
		dialect = goose.DialectMySQL
		l, err := lock.NewMySQLTableLocker()
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		opts = append(opts, goose.WithLocker(l))
	default:
		return fmt.Errorf("migrate: unknown dialect %q", name)
	}
	p, err := goose.NewProvider(dialect, sqlDB, fsys, opts...)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	current, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	sources := p.ListSources()
	if known := sources[len(sources)-1].Version; current > known {
		return fmt.Errorf("migrate: database schema is at version %d, this binary knows up to %d", current, known)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// The baseline: each minor release N.M.0 folds the previous minor's migrations into one baseline
// per dialect, carrying the version of the last one folded (migrations/README.md). A database is
// upgraded from that schema only.
const (
	baselineVersion = 14    // 00014_baseline.sql: the schema of 0.7.0, the last 0.7.x released
	baselineRelease = "0.7" // the minor release whose final schema the baseline holds
)

// oldSeries refuses, before goose runs and so before any DDL (MariaDB commits each at once), a
// database that is not at the baseline's schema or later: applied versions in goose_db_version
// but none reaching baselineVersion. A database of the series before 0.3.0 (no directory_objects,
// that series' marker) cannot be upgraded at all; one of 0.3.0 up to the last 0.7.x minus its
// last migrations is upgraded by the newest 0.7.x first.
func oldSeries(ctx context.Context, gdb *gorm.DB) error {
	m := gdb.WithContext(ctx).Migrator()
	if !m.HasTable("goose_db_version") {
		return nil
	}
	var newest *int64
	if err := gdb.WithContext(ctx).Table("goose_db_version").Where("version_id >= ? AND is_applied = ?", 1, true).
		Select("MAX(version_id)").Scan(&newest).Error; err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	switch {
	case newest == nil:
		return nil
	case !m.HasTable("directory_objects"):
		return fmt.Errorf("database was created by PicoIDP 0.2.x or earlier (schema version %d): this version "+
			"starts a new schema and cannot upgrade it; recreate the database empty and start again "+
			"(development: development/dev reset)", *newest)
	case *newest < baselineVersion:
		return fmt.Errorf("database schema is at version %d, older than the last %s.x (version %d): "+
			"upgrade to the newest %s.x first, start it once, then start this version", *newest,
			baselineRelease, baselineVersion, baselineRelease)
	}
	return nil
}
