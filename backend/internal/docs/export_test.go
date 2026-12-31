package docs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExportWritesTheSiteByteForByte(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "out")
	if err := Export(dst, site); err != nil {
		t.Fatal(err)
	}
	for name, f := range site {
		if f.Mode.IsDir() {
			continue
		}
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, f.Data) {
			t.Errorf("%s: bytes differ from the embedded file", name)
		}
	}
}

func TestExportUsesAnExistingEmptyFolder(t *testing.T) {
	dst := t.TempDir()
	if err := Export(dst, site); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "index.html")); err != nil {
		t.Fatal(err)
	}
}

func TestExportRefusesANonEmptyFolder(t *testing.T) {
	dst := t.TempDir()
	if err := os.WriteFile(filepath.Join(dst, "keep.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Export(dst, site); err == nil {
		t.Fatal("exported into a folder that holds a file")
	}
	if _, err := os.Stat(filepath.Join(dst, "index.html")); err == nil {
		t.Error("a refused export wrote files")
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "keep.txt")); string(data) != "mine" {
		t.Error("a refused export changed an existing file")
	}
}

func TestExportWithoutABuiltSite(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "out")
	if err := Export(dst, nil); err == nil {
		t.Fatal("exported a binary without a built site")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Error("a failed export created the folder")
	}
}
