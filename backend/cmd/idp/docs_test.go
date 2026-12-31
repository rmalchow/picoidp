package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocsUsageExitsTwo(t *testing.T) {
	for _, args := range [][]string{nil, {"export"}, {"export", "a", "b"}, {"import", "a"}, {"list"}} {
		var out bytes.Buffer
		if code := runDocs(args, &out); code != 2 {
			t.Errorf("args %q: exit %d, want 2", args, code)
		}
		if !strings.Contains(out.String(), "usage: idp docs export <dir>") {
			t.Errorf("args %q: no usage line: %q", args, out.String())
		}
	}
}

func TestDocsExportRefusesANonEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := runDocs([]string{"export", dir}, &out)
	if code == 0 {
		t.Fatal("exported into a folder that holds a file")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("a refused export left %d entries", len(entries))
	}
}
