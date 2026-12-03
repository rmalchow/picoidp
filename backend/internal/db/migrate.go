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
// goose's Up would silently do nothing.
func Migrate(ctx context.Context, gdb *gorm.DB) error {
	fsys, err := migrations.FS(gdb.Dialector.Name())
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return migrate(ctx, gdb, fsys, migrations.Go(gdb))
}

// migrate is Migrate on a given set of migrations (the fixture tests' synthetic ones).
func migrate(ctx context.Context, gdb *gorm.DB, fsys fs.FS, goMigrations []*goose.Migration) error {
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
