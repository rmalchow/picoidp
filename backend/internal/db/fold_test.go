package db_test

// TestBaselineFold checks a minor release's fold (migrations/README.md): with IDP_FOLD_OLD naming a
// copy of the migration directories before the fold, it migrates one empty database with the old
// files up to the new baseline's version and one with the new baseline, on every dialect, and
// compares their columns, indexes, constraints and seeded rows. Without IDP_FOLD_OLD it skips.
import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func dirFS(t *testing.T, dir string, upto int) fstest.MapFS {
	fsys := fstest.MapFS{}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		var n int
		fmt.Sscanf(e.Name(), "%05d", &n)
		if n > upto {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		fsys[e.Name()] = &fstest.MapFile{Data: b}
	}
	return fsys
}

func dump(t *testing.T, gdb *gorm.DB) string {
	var q string
	switch gdb.Dialector.Name() {
	case "sqlite":
		var out []string
		rows, _ := gdb.Raw("SELECT m.name, p.name, p.type, p.\"notnull\", COALESCE(p.dflt_value,''), p.pk FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE m.type='table' AND m.name NOT LIKE 'goose%' AND m.name NOT LIKE 'sqlite%'").Rows()
		for rows.Next() {
			var a, b, c, d, e, f string
			rows.Scan(&a, &b, &c, &d, &e, &f)
			out = append(out, strings.Join([]string{"col", a, b, c, d, e, f}, "|"))
		}
		rows.Close()
		rows, _ = gdb.Raw("SELECT m.name, il.name, il.\"unique\", il.origin, (SELECT group_concat(ii.name) FROM pragma_index_info(il.name) ii) FROM sqlite_master m JOIN pragma_index_list(m.name) il WHERE m.type='table' AND m.name NOT LIKE 'goose%'").Rows()
		for rows.Next() {
			var a, b, c, d, e string
			rows.Scan(&a, &b, &c, &d, &e)
			if d != "c" { // automatic index names differ with the table's history
				b = "auto"
			}
			out = append(out, strings.Join([]string{"idx", a, b, c, d, e}, "|"))
		}
		rows.Close()
		rows, _ = gdb.Raw("SELECT m.name, f.\"table\", f.\"from\", f.\"to\", f.on_delete FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f WHERE m.type='table'").Rows()
		for rows.Next() {
			var a, b, c, d, e string
			rows.Scan(&a, &b, &c, &d, &e)
			out = append(out, strings.Join([]string{"fk", a, b, c, d, e}, "|"))
		}
		rows.Close()
		sort.Strings(out)
		return strings.Join(out, "\n")
	case "postgres":
		q = `SELECT 'col|'||table_name||'|'||column_name||'|'||data_type||'|'||COALESCE(character_maximum_length::text,'')||'|'||is_nullable||'|'||COALESCE(column_default,'') FROM information_schema.columns WHERE table_schema=current_schema() AND table_name NOT LIKE 'goose%'
UNION ALL SELECT 'idx|'||tablename||'|'||indexname||'|'||indexdef FROM pg_indexes WHERE schemaname=current_schema() AND tablename NOT LIKE 'goose%'
UNION ALL SELECT 'con|'||conrelid::regclass::text||'|'||conname||'|'||pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace=current_schema()::regnamespace AND conrelid::regclass::text NOT LIKE 'goose%'`
	case "mysql":
		q = `SELECT CONCAT_WS('|','col',table_name,column_name,column_type,is_nullable,COALESCE(column_default,'~'),collation_name) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name NOT LIKE 'goose%'
UNION ALL SELECT CONCAT_WS('|','idx',table_name,index_name,non_unique,GROUP_CONCAT(column_name ORDER BY seq_in_index)) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name NOT LIKE 'goose%' GROUP BY table_name,index_name,non_unique
UNION ALL SELECT CONCAT_WS('|','fk',r.table_name,r.constraint_name,r.referenced_table_name,r.delete_rule) FROM information_schema.referential_constraints r WHERE r.constraint_schema=DATABASE()
UNION ALL SELECT CONCAT_WS('|','chk',table_name,constraint_name,check_clause) FROM information_schema.check_constraints WHERE constraint_schema=DATABASE()
UNION ALL SELECT CONCAT_WS('|','tbl',table_name,engine,table_collation) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name NOT LIKE 'goose%'`
	}
	var out []string
	if err := gdb.Raw(q).Scan(&out).Error; err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func rowsOf(t *testing.T, gdb *gorm.DB) string {
	var out []string
	for _, tb := range []string{"directory_objects", "folders", "clients", "settings"} {
		var rows []map[string]any
		gdb.Table(tb).Find(&rows)
		for _, r := range rows {
			out = append(out, fmt.Sprintf("%s %v", tb, r))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func TestBaselineFold(t *testing.T) {
	old := os.Getenv("IDP_FOLD_OLD")
	if old == "" {
		t.Skip()
	}
	const baseline = 15 // the new baseline's version
	var dumps = map[string][2]string{}
	for i, which := range []string{"old", "new"} {
		dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
			d := gdb.Dialector.Name()
			var fsys fstest.MapFS
			if which == "old" {
				fsys = dirFS(t, filepath.Join(old, d), baseline)
			} else {
				fsys = dirFS(t, filepath.Join("../../migrations", d), baseline)
			}
			if err := db.MigrateWith(context.Background(), gdb, fsys, nil); err != nil {
				t.Fatal(err)
			}
			x := dumps[d]
			x[i] = dump(t, gdb) + "\n--rows--\n" + rowsOf(t, gdb)
			dumps[d] = x
			if which == "old" { // a database of the last release upgrades onto the new series
				if err := db.Migrate(context.Background(), gdb); err != nil {
					t.Errorf("upgrade from the old series: %v", err)
				}
			}
		})
	}
	for d, x := range dumps {
		if x[0] != x[1] {
			t.Errorf("%s: the baseline's schema differs from the old migrations':\n--- old\n%s\n--- new\n%s", d, x[0], x[1])
		}
	}
}
