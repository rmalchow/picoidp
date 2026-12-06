// Package migrations embeds the goose SQL migrations, one directory per database dialect, and
// holds the rare Go migrations (Go, README.md).
// The three directories hold the same file names (parity_test.go enforces it); the
// conventions every migration follows are in README.md.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

//go:embed sqlite/*.sql postgres/*.sql mysql/*.sql
var all embed.FS

// Dialects are the directory names, equal to the GORM dialector names.
var Dialects = []string{"sqlite", "postgres", "mysql"}

// FS returns the migrations of one dialect ("sqlite", "postgres" or "mysql").
func FS(dialect string) (fs.FS, error) {
	for _, d := range Dialects {
		if d == dialect {
			return fs.Sub(all, d)
		}
	}
	return nil, fmt.Errorf("migrations: unknown dialect %q", dialect)
}

// Go returns the Go migrations, which goose runs in one version sequence with the SQL files of
// FS (README.md, "Go migrations"). None since the series restarted with the 0.3.0 baseline; gdb
// is what a future one binds goose's transaction to.
func Go(gdb *gorm.DB) []*goose.Migration { return nil }
