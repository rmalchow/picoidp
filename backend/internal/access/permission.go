package access

import (
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Permission is one of the eight rights an ACL entry grants.
type Permission string

const (
	Read        Permission = "read"
	Write       Permission = "write"
	Members     Permission = "members"
	Create      Permission = "create"
	Delete      Permission = "delete"
	Credentials Permission = "credentials"
	ACL         Permission = "acl"
	Admin       Permission = "admin"
)

// all lists the permissions in their canonical order (Set.List, sorting).
var all = []Permission{Read, Write, Members, Create, Delete, Credentials, ACL, Admin}

// implies is the one declaration of the implications. Everything else is derived from it.
var implies = map[Permission][]Permission{
	Write: {Read}, Members: {Read}, Create: {Read}, Credentials: {Read}, ACL: {Read},
	Delete: {Write},
	Admin:  {Read, Write, Members, Create, Delete, Credentials, ACL},
}

var (
	bits     = map[Permission]Set{} // the bit of each permission
	closures = map[Permission]Set{} // closure(p): everything holding p gives, p included
)

func init() {
	for i, p := range all {
		bits[p] = 1 << i
	}
	for _, p := range all {
		var s Set
		var walk func(Permission)
		walk = func(q Permission) {
			if s.Has(q) {
				return
			}
			s |= bits[q]
			for _, r := range implies[q] {
				walk(r)
			}
		}
		walk(p)
		closures[p] = s
	}
}

func closure(p Permission) Set { return closures[p] }

// Valid reports whether p is one of the eight permissions.
func (p Permission) Valid() bool { _, ok := bits[p]; return ok }

// Parse returns the permission named s, refusing unknown names.
func Parse(s string) (Permission, error) {
	p := Permission(s)
	if !p.Valid() {
		return "", &directory.InvalidError{Field: "permission", Code: "unknown_permission", Reason: "unknown permission"}
	}
	return p, nil
}

// Set is a set of permissions, a bit mask in the order of all.
type Set uint8

// Has reports whether s contains p.
func (s Set) Has(p Permission) bool { return s&bits[p] != 0 }

// List returns the permissions in s in canonical order.
func (s Set) List() []Permission {
	l := []Permission{}
	for _, p := range all {
		if s.Has(p) {
			l = append(l, p)
		}
	}
	return l
}
