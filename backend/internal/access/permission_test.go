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

func TestPrefixes(t *testing.T) {
	if got := prefixes("/R/S/E/A/"); !slices.Equal(got, []string{"/R/", "/R/S/", "/R/S/E/"}) {
		t.Errorf("prefixes = %v", got)
	}
	if got := prefixes("/R/"); len(got) != 0 {
		t.Errorf("prefixes of the root = %v", got)
	}
}
