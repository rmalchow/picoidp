package access

import (
	"slices"
	"testing"
)

func TestImplications(t *testing.T) {
	if got := closure(Delete).List(); !slices.Equal(got, []Permission{Read, Write, Delete}) {
		t.Errorf("closure(delete) = %v", got)
	}
	if got := implying(Credentials); !slices.Equal(got, []Permission{Credentials, Admin}) {
		t.Errorf("implying(credentials) = %v", got)
	}
	if got := closure(Admin).List(); !slices.Equal(got, all) {
		t.Errorf("closure(admin) = %v", got)
	}
	if closure(Delete).Has(Members) {
		t.Error("delete implies members")
	}
	if _, err := Parse("owner"); err == nil {
		t.Error("unknown permission parsed")
	}
}

// implying(p) is every permission whose closure holds p: the oracles' reading of the entries.
func implying(p Permission) []Permission {
	var out []Permission
	for _, q := range all {
		if closure(q).Has(p) {
			out = append(out, q)
		}
	}
	return out
}
