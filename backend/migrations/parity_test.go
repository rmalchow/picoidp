package migrations

import (
	"io/fs"
	"maps"
	"slices"
	"testing"
	"testing/fstest"
)

// mismatches lists every migration file name that is missing from at least one dialect
// directory of fsys, as "<dialect>/<name> missing".
func mismatches(fsys fs.FS) ([]string, error) {
	present := map[string]map[string]bool{}
	names := map[string]bool{}
	for _, d := range Dialects {
		present[d] = map[string]bool{}
		entries, err := fs.ReadDir(fsys, d)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			present[d][e.Name()] = true
			names[e.Name()] = true
		}
	}
	var out []string
	for _, n := range slices.Sorted(maps.Keys(names)) {
		for _, d := range Dialects {
			if !present[d][n] {
				out = append(out, d+"/"+n+" missing")
			}
		}
	}
	return out, nil
}

// TestParity fails when a migration was added to one dialect and forgotten in another.
func TestParity(t *testing.T) {
	missing, err := mismatches(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range missing {
		t.Error(m)
	}
}

func TestParityDetectsMissingFile(t *testing.T) {
	fixture := fstest.MapFS{
		"sqlite/00001_init.sql":        {},
		"postgres/00001_init.sql":      {},
		"postgres/00002_directory.sql": {},
		"mysql/00001_init.sql":         {},
		"mysql/00002_directory.sql":    {},
	}
	missing, err := mismatches(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"sqlite/00002_directory.sql missing"}; !slices.Equal(missing, want) {
		t.Fatalf("got %v, want %v", missing, want)
	}
}

func TestFS(t *testing.T) {
	for _, d := range Dialects {
		fsys, err := FS(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fs.Stat(fsys, "00001_baseline.sql"); err != nil {
			t.Errorf("%s: %v", d, err)
		}
	}
	if _, err := FS("oracle"); err == nil {
		t.Error("unknown dialect accepted")
	}
}
