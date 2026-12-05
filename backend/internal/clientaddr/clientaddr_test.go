package clientaddr

import (
	"context"
	"net/netip"
	"testing"
)

func TestFormat(t *testing.T) {
	// The forms of sign-in-statistics design.md Decision 1.
	cases := []struct {
		mode Mode
		in   string
		want string
	}{
		{Full, "203.0.113.7", "203.0.113.7"},
		{Full, "2001:db8:1:2::7", "2001:db8:1:2::7"},
		{Full, "::ffff:203.0.113.7", "203.0.113.7"},
		{Full, "fe80::1%eth0", "fe80::1"},
		{Truncated, "203.0.113.7", "203.0.113.0/24"},
		{Truncated, "2001:db8:1:2::7", "2001:db8:1::/48"},
		{Truncated, "::ffff:203.0.113.7", "203.0.113.0/24"},
		{None, "203.0.113.7", ""},
		{None, "2001:db8:1:2::7", ""},
	}
	for _, c := range cases {
		if got := c.mode.Format(netip.MustParseAddr(c.in)); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.mode, c.in, got, c.want)
		}
	}
	if got := Full.Format(netip.Addr{}); got != "" {
		t.Errorf("invalid address recorded as %q", got)
	}
}

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"": Full, "full": Full, "truncated": Truncated, "none": None} {
		if got, err := ParseMode(in); err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"hashed", "FULL", " none"} {
		if _, err := ParseMode(in); err == nil {
			t.Errorf("ParseMode(%q) accepted", in)
		}
	}
}

func TestContext(t *testing.T) {
	ctx := context.Background()
	if From(ctx) != "" {
		t.Error("empty context carries an address")
	}
	if From(With(ctx, "")) != "" {
		t.Error("empty form stored")
	}
	if got := From(With(ctx, "203.0.113.0/24")); got != "203.0.113.0/24" {
		t.Errorf("From = %q", got)
	}
}
