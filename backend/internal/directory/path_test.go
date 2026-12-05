package directory

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestAncestors(t *testing.T) {
	if got := Ancestors("/R/S/E/A/"); !slices.Equal(got, []string{"/R/", "/R/S/", "/R/S/E/"}) {
		t.Errorf("Ancestors = %v", got)
	}
	if got := Ancestors("/R/"); len(got) != 0 {
		t.Errorf("Ancestors of the root = %v", got)
	}
}

// A corrupt segment is an error, not skipped: callers take ids[:len(ids)-1].
func TestPathIDs(t *testing.T) {
	r, s := uuid.New(), uuid.New()
	if got, err := PathIDs(LeafPath(LeafPath("/", r), s)); err != nil || !slices.Equal(got, []uuid.UUID{r, s}) {
		t.Errorf("PathIDs = %v, %v", got, err)
	}
	for _, bad := range []string{"", "/", "/" + r.String() + "/x/"} {
		if got, err := PathIDs(bad); err == nil {
			t.Errorf("PathIDs(%q) = %v, want an error", bad, got)
		}
	}
}
