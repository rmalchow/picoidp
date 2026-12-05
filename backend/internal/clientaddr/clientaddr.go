// Package clientaddr holds the client address of a request in the form it is recorded in the
// access log and the audit trail (IDP_AUDIT_CLIENT_ADDRESS; sign-in-statistics design.md
// Decision 1). It is a leaf: server writes the value into the request context, directory reads it
// when it records an event.
package clientaddr

import (
	"context"
	"fmt"
	"net/netip"
)

// Mode is how a client address is recorded.
type Mode string

const (
	Full      Mode = "full"      // the address
	Truncated Mode = "truncated" // its IPv4 /24 or IPv6 /48 prefix
	None      Mode = "none"      // nothing
)

// ParseMode accepts full, truncated and none; "" is full, the default.
func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case "", Full:
		return Full, nil
	case Truncated, None:
		return Mode(s), nil
	}
	return "", fmt.Errorf("must be full, truncated or none, not %q", s)
}

// Format returns the recorded form of a: "" for None or an invalid address. An IPv4-mapped IPv6
// address is recorded as IPv4, and a zone is dropped.
func (m Mode) Format(a netip.Addr) string {
	if m == None || !a.IsValid() {
		return ""
	}
	a = a.Unmap().WithZone("")
	if m == Truncated {
		bits := 48
		if a.Is4() {
			bits = 24
		}
		p, _ := a.Prefix(bits)
		return p.String()
	}
	return a.String()
}

type key struct{}

// With returns ctx carrying the recorded form rec; an empty rec carries nothing.
func With(ctx context.Context, rec string) context.Context {
	if rec == "" {
		return ctx
	}
	return context.WithValue(ctx, key{}, rec)
}

// From returns the recorded form ctx carries, "" if none.
func From(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(key{}).(string)
	return s
}
