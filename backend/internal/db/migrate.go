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
// (migrations.FS) and the Go migrations (migrations.Go), in one version sequence. It resolves
// both itself, so no caller can leave the Go steps out. On PostgreSQL and MariaDB it holds
// goose's migration lock, so concurrent starts against one database apply each migration once;
// SQLite is one file on one host. It refuses a database whose schema is newer than the binary:
// goose's Up would silently do nothing, and a database of the old migration series (0.2.x), which
// it leaves untouched (oldSeries).
func Migrate(ctx context.Context, gdb *gorm.DB) error {
	fsys, err := migrations.FS(gdb.Dialector.Name())
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return migrate(ctx, gdb, fsys, migrations.Go(gdb))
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

// oldSeries refuses a database of the migration series before the 0.3.0 baseline: applied
// versions in goose_db_version but no directory_objects, the table the baseline creates and the
// marker of this series (object-query design.md Decision 8). goose would read its version 29 as
// "newer than the binary", and one that applied only the old no-op 00001 as baselined.
func oldSeries(ctx context.Context, gdb *gorm.DB) error {
	m := gdb.WithContext(ctx).Migrator()
	if !m.HasTable("goose_db_version") || m.HasTable("directory_objects") {
		return nil
	}
	var newest *int64
	if err := gdb.WithContext(ctx).Table("goose_db_version").Where("version_id >= ? AND is_applied = ?", 1, true).
		Select("MAX(version_id)").Scan(&newest).Error; err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if newest == nil {
		return nil
	}
	return fmt.Errorf("database was created by PicoIDP 0.2.x or earlier (schema version %d): this version "+
		"starts a new schema and cannot upgrade it; recreate the database empty and start again "+
		"(development: development/dev reset)", *newest)
}
