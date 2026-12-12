package access

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The one access shape (object-query design.md Decision 11): every access question — a listing,
// its count, a per-object check, effective permissions, the granting rule — is an SQL condition
// over the row alias o (directory_objects) that Grants renders in Go from the caller's entries:
//
//   - a recursive entry on the folder at path X: o.path >= X AND o.path < PathEnd(X), "o is at or
//     below the folder" (every object stores its full path);
//   - a non-recursive entry on T: o.id IN (…T…);
//   - for read only, any entry on a target at path Y: o.id IN the folders strictly above Y (upward
//     read: every strict prefix of a path that is a path is a folder's);
//   - a recursive entry on the root: no condition at all (directory.Unrestricted);
//   - for read only, each group of the caller's current memberships: like a non-recursive read entry
//     on it, so o.id IN (…group…) and, upwards, the folders above it (member-reads-group).
//
// Held recursively keeps the ranges only. No entry: "1 = 0", fail closed.
//
// The invariant the condition relies on, enforced by Grant and grantAsSystem: inherit is set only
// on folder targets. A recursive entry on a leaf would render
// a range covering the leaf alone, which a non-recursive entry does too.

// grant is one entry of the caller's principals, with its target's kind and path; or, with member
// set, the read a current member holds on its group, which no entry gives.
type grant struct {
	target  uuid.UUID
	inherit bool
	perm    Permission
	path    string
	member  bool
}

// Grants are the entries of one caller's principal set, read in one statement; they render
// conditions without further queries.
type Grants struct {
	entries []grant
}

// readGrants reads the entries of the principals with their targets' paths, and adds the read on
// each group of the set's current memberships: membership and the read it gives come from the one
// principal set, so they change together (within the cache's 5 s).
func readGrants(tx *gorm.DB, set principalSet) (Grants, error) {
	var g Grants
	for _, m := range set.groups {
		g.entries = append(g.entries, grant{target: m.id, perm: Read, path: m.path, member: true})
	}
	principals := set.ids
	if len(principals) == 0 {
		return g, nil
	}
	var rows []struct {
		TargetID   uuid.UUID  `gorm:"column:target_id"`
		Inherit    bool       `gorm:"column:inherit"`
		Permission Permission `gorm:"column:permission"`
		Path       string     `gorm:"column:path"`
	}
	if err := tx.Table("acl_entries e").Select("e.target_id, e.inherit, e.permission, t.path").
		Joins("JOIN directory_objects t ON t.id = e.target_id").
		Where("e.principal_id IN ?", principals).Find(&rows).Error; err != nil {
		return g, err
	}
	for _, r := range rows {
		g.entries = append(g.entries, grant{target: r.TargetID, inherit: r.Inherit, perm: r.Permission, path: r.Path})
	}
	return g, nil
}

// Grants reads the user's grants, through the principal cache.
func (s *Service) Grants(ctx context.Context, userID uuid.UUID) (Grants, error) {
	principals, err := s.principals(ctx, userID)
	if err != nil {
		return Grants{}, err
	}
	return readGrants(s.db.WithContext(ctx), principals)
}

// Allowed is the condition "the caller holds p on o" (held recursively when recursive), for
// directory.ObjectQuery.Allowed.
func (s *Service) Allowed(ctx context.Context, userID uuid.UUID, p Permission, recursive bool) (*directory.Condition, error) {
	g, err := s.Grants(ctx, userID)
	if err != nil {
		return nil, err
	}
	return g.Condition(p, recursive), nil
}

// Condition renders "the caller holds p on o", held recursively when recursive.
func (g Grants) Condition(p Permission, recursive bool) *directory.Condition {
	return g.Scoped(p, recursive, "")
}

// Scoped is Condition for a listing confined to the folder at scope (parent= or under=; "" for
// none): ranges that neither contain nor lie inside the scope and ids outside it are dropped, and a
// range containing the scope makes the condition "every object". The rows the scope filter lets
// through are the same; the condition is shorter (Decision 11, fourth review M-U1).
func (g Grants) Scoped(p Permission, recursive bool, scope string) *directory.Condition {
	var ranges []string
	type id struct {
		id   uuid.UUID
		path string
	}
	var ids []id
	for _, e := range g.entries {
		if closure(e.perm).Has(p) {
			switch {
			case e.inherit:
				ranges = append(ranges, e.path)
			case !recursive:
				ids = append(ids, id{e.target, e.path})
			}
		}
		if p == Read && !recursive {
			segs, err := directory.PathIDs(e.path)
			if err != nil {
				continue // a corrupt path grants nothing
			}
			for i, a := range directory.Ancestors(e.path) {
				ids = append(ids, id{segs[i], a})
			}
		}
	}
	root := "/" + directory.RootID.String() + "/"
	if slices.Contains(ranges, root) {
		return directory.Unrestricted() // the root short-cut
	}
	// Ranges contained in another range, and ids inside a range, are redundant for this p.
	slices.Sort(ranges)
	ranges = slices.Compact(ranges)
	var kept []string
	for _, r := range ranges {
		if len(kept) == 0 || !strings.HasPrefix(r, kept[len(kept)-1]) {
			kept = append(kept, r)
		}
	}
	inRange := func(path string) bool {
		return slices.ContainsFunc(kept, func(r string) bool { return strings.HasPrefix(path, r) })
	}
	if scope != "" {
		if inRange(scope) {
			return &directory.Condition{SQL: "1 = 1"}
		}
		kept = slices.DeleteFunc(kept, func(r string) bool { return !strings.HasPrefix(r, scope) })
	}
	var parts []string
	var args []any
	for _, r := range kept {
		parts = append(parts, "o.path >= ? AND o.path < ?")
		args = append(args, r, directory.PathEnd(r))
	}
	seen := map[uuid.UUID]bool{}
	var list []uuid.UUID
	for _, i := range ids {
		if seen[i.id] || inRange(i.path) || (scope != "" && !strings.HasPrefix(i.path, scope)) {
			continue
		}
		seen[i.id] = true
		list = append(list, i.id)
	}
	if len(list) > 0 {
		parts = append(parts, "o.id IN ?")
		args = append(args, list)
	}
	if len(parts) == 0 {
		return &directory.Condition{SQL: "1 = 0"}
	}
	return &directory.Condition{SQL: "(" + strings.Join(parts, ") OR (") + ")", Args: args}
}

// and is "a and b".
func and(a, b *directory.Condition) *directory.Condition {
	switch {
	case a == directory.Unrestricted():
		return b
	case b == directory.Unrestricted():
		return a
	}
	return &directory.Condition{SQL: "(" + a.SQL + ") AND (" + b.SQL + ")", Args: append(slices.Clone(a.Args), b.Args...)}
}

// holds reports whether cond allows the object id: the check, "o.id = X AND <cond>" on the
// common table, the built-in admin client excluded.
func (s *Service) holds(tx *gorm.DB, cond *directory.Condition, id uuid.UUID) (bool, error) {
	q, err := directory.Query(tx, directory.ObjectQuery{IDs: []uuid.UUID{id}, Allowed: cond}, s.now())
	if err != nil {
		return false, err
	}
	var n int64
	err = q.Count(&n).Error
	return n > 0, err
}
