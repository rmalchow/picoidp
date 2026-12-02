package dbtest_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// The conventions of backend/migrations/README.md, one table per dialect.
var ddl = map[string][]string{
	"postgres": {
		`CREATE TABLE harness_rows (
			id UUID PRIMARY KEY, name_key TEXT NOT NULL UNIQUE, label TEXT NOT NULL UNIQUE,
			flag BOOLEAN NOT NULL, at TIMESTAMPTZ NOT NULL, used_at TIMESTAMPTZ)`,
		`CREATE TABLE harness_children (id UUID PRIMARY KEY, row_id UUID NOT NULL REFERENCES harness_rows (id))`,
	},
	"mysql": {
		`CREATE TABLE harness_rows (
			id CHAR(36) PRIMARY KEY, name_key VARCHAR(255) NOT NULL UNIQUE, label VARCHAR(255) NOT NULL UNIQUE,
			flag BOOLEAN NOT NULL, at DATETIME(6) NOT NULL, used_at DATETIME(6) NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`,
		`CREATE TABLE harness_children (
			id CHAR(36) PRIMARY KEY, row_id CHAR(36) NOT NULL, FOREIGN KEY (row_id) REFERENCES harness_rows (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`,
	},
	"sqlite": {
		`CREATE TABLE harness_rows (
			id TEXT PRIMARY KEY, name_key TEXT NOT NULL UNIQUE, label TEXT NOT NULL UNIQUE,
			flag INTEGER NOT NULL, at DATETIME NOT NULL, used_at DATETIME)`,
		`CREATE TABLE harness_children (id TEXT PRIMARY KEY, row_id TEXT NOT NULL REFERENCES harness_rows (id))`,
	},
}

type harnessRow struct {
	ID      uuid.UUID
	NameKey string
	Label   string
	Flag    bool
	At      time.Time
	UsedAt  *time.Time
}

type harnessChild struct {
	ID    uuid.UUID
	RowID uuid.UUID
}

// ts is the timestamp convention: UTC, microseconds.
func ts(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func TestConventions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		for _, stmt := range ddl[gdb.Dialector.Name()] {
			if err := gdb.Exec(stmt).Error; err != nil {
				t.Fatal(err)
			}
		}
		insert := func(name, label string, at time.Time) (harnessRow, error) {
			r := harnessRow{ID: uuid.Must(uuid.NewV7()), NameKey: db.Key(name), Label: label, Flag: true, At: ts(at)}
			return r, gdb.Create(&r).Error
		}

		// 12:00:00.123456789 at +01:00 is 11:00Z, earlier than 11:30Z.
		berlin := time.FixedZone("CET", 3600)
		early, err := insert("Straße", "abc", time.Date(2026, 12, 2, 12, 0, 0, 123456789, berlin))
		if err != nil {
			t.Fatal(err)
		}
		late, err := insert("other", "abc ", time.Date(2026, 12, 2, 11, 30, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("'abc' and 'abc ' collide: %v", err)
		}

		t.Run("round trip", func(t *testing.T) {
			var got harnessRow
			if err := gdb.First(&got, "id = ?", early.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.ID != early.ID || !got.Flag || got.NameKey != "strasse" || got.Label != "abc" || got.UsedAt != nil {
				t.Errorf("got %+v", got)
			}
			if !got.At.Equal(early.At) {
				t.Errorf("at: got %v, want %v", got.At, early.At)
			}
		})

		t.Run("range query across zones", func(t *testing.T) {
			var ids []uuid.UUID
			cutoff := ts(time.Date(2026, 12, 2, 12, 15, 0, 0, berlin)) // 11:15Z
			if err := gdb.Model(&harnessRow{}).Where("at < ?", cutoff).Pluck("id", &ids).Error; err != nil {
				t.Fatal(err)
			}
			if len(ids) != 1 || ids[0] != early.ID {
				t.Errorf("got %v, want only %v", ids, early.ID)
			}
			var ordered []uuid.UUID
			if err := gdb.Model(&harnessRow{}).Order("at").Pluck("id", &ordered).Error; err != nil {
				t.Fatal(err)
			}
			if len(ordered) != 2 || ordered[0] != early.ID || ordered[1] != late.ID {
				t.Errorf("ordered %v", ordered)
			}
		})

		t.Run("key unique", func(t *testing.T) {
			if _, err := insert("STRASSE", "x", time.Now()); err == nil {
				t.Error("db.Key(STRASSE) did not collide with db.Key(Straße)")
			}
		})

		t.Run("foreign keys enforced", func(t *testing.T) {
			if err := gdb.Create(&harnessChild{ID: uuid.New(), RowID: uuid.New()}).Error; err == nil {
				t.Error("child of a missing row accepted")
			}
			if err := gdb.Create(&harnessChild{ID: uuid.New(), RowID: early.ID}).Error; err != nil {
				t.Error(err)
			}
		})

		t.Run("consume once", func(t *testing.T) {
			const consumers = 2
			var (
				wg      sync.WaitGroup
				mu      sync.Mutex
				winners int
				start   = make(chan struct{})
			)
			for range consumers {
				wg.Go(func() {
					<-start
					res := gdb.Exec("UPDATE harness_rows SET used_at = ? WHERE id = ? AND used_at IS NULL", ts(time.Now()), late.ID)
					if res.Error != nil {
						t.Error(res.Error)
						return
					}
					mu.Lock()
					defer mu.Unlock()
					if res.RowsAffected == 1 {
						winners++
					}
				})
			}
			close(start)
			wg.Wait()
			if winners != 1 {
				t.Errorf("%d consumers saw RowsAffected == 1, want exactly 1", winners)
			}
		})
	})
}
