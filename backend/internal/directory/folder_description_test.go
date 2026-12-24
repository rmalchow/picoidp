package directory

import (
	"strings"
	"testing"

	"gorm.io/gorm"
)

// A folder's description behaves as a group's: optional, at most maxText characters, stored with its
// key, changed by a patch that names it, and audited only when it changes.
func TestFolderDescription(t *testing.T) {
	each(t, func(t *testing.T, s *Service, _ *gorm.DB) {
		people := must[Folder](t)(s.CreateFolderWithDescription(ctx, carol, RootID, "people", "Everyone who signs in"))
		if people.Description != "Everyone who signs in" || people.DescriptionKey == "" {
			t.Fatalf("created description = %q key %q", people.Description, people.DescriptionKey)
		}
		plain := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "plain"))
		if plain.Description != "" {
			t.Fatalf("a folder created without one has description %q", plain.Description)
		}

		next := "Self-service sign-ups"
		got := must[Folder](t)(s.UpdateFolder(ctx, carol, people.ID, FolderPatch{Description: &next}))
		if got.Description != next || got.Name != "people" {
			t.Fatalf("patched folder = %+v", got)
		}
		again := must[Folder](t)(s.Folder(ctx, people.ID))
		if again.Description != next {
			t.Fatalf("stored description = %q", again.Description)
		}

		tooLong := strings.Repeat("x", maxText+1)
		_, err := s.UpdateFolder(ctx, carol, people.ID, FolderPatch{Description: &tooLong})
		if err == nil {
			t.Fatal("a description of 1025 characters was accepted")
		}
		still := must[Folder](t)(s.Folder(ctx, people.ID))
		if still.Description != next {
			t.Fatalf("refused change left description %q", still.Description)
		}

		root := must[Folder](t)(s.UpdateFolder(ctx, carol, RootID, FolderPatch{Description: &next}))
		if root.Description != next || root.Name != rootNameOf(t, s) {
			t.Fatalf("root after description = %+v", root)
		}
	})
}

// rootNameOf reads the root folder's name, so the root check does not hard-code it.
func rootNameOf(t *testing.T, s *Service) string {
	t.Helper()
	r := must[Folder](t)(s.Folder(ctx, RootID))
	return r.Name
}
