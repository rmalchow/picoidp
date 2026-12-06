package access

// Oracle 1 of the equivalence test (object-query design.md Decision 20.3): the decision logic of
// access and directory as it stood before object-query, copied verbatim and kept here for good.
// Only the reads changed: each SQL read of the original is a read of the snapshot
// (snapshot_test.go), marked "read:" with the statement it replaces. Nothing here knows the
// schema. Do not "improve" this file: it is the rule as first implemented.

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// oldLocate is directory.Locate: any object but the reserved admin client.
func oldLocate(sn *snapshot, id uuid.UUID) (snapObject, bool) {
	if id == directory.AdminClientID {
		return snapObject{}, false
	}
	o, ok := sn.byID[id]
	return o, ok
}

// oldGroupsOf is directory.GroupsOfTx: the groups of userID whose membership has not expired at
// now, by name key.
func oldGroupsOf(sn *snapshot, userID uuid.UUID, now time.Time) []snapObject {
	now = now.UTC().Truncate(time.Microsecond)
	var gs []snapObject
	// read: user_groups JOIN memberships WHERE member_user_id = ? AND (expires_at IS NULL OR expires_at > ?)
	for _, m := range sn.memberships {
		if m.UserID != userID || (m.ExpiresAt != nil && !m.ExpiresAt.After(now)) {
			continue
		}
		if g, ok := sn.byID[m.GroupID]; ok && g.Kind == directory.KindGroup {
			gs = append(gs, g)
		}
	}
	slices.SortFunc(gs, func(a, b snapObject) int { return strings.Compare(a.NameKey, b.NameKey) })
	return gs
}

// oldExpand is expand (principals.go).
func oldExpand(sn *snapshot, userID uuid.UUID, now time.Time) []uuid.UUID {
	// read: SELECT id, folder_id FROM users WHERE id = ?
	u, ok := sn.byID[userID]
	if !ok || u.Kind != directory.KindUser {
		return nil
	}
	groups := oldGroupsOf(sn, userID, now)
	ids := []uuid.UUID{userID}
	folderIDs := []uuid.UUID{u.Parent}
	for _, g := range groups {
		ids = append(ids, g.ID)
		folderIDs = append(folderIDs, g.Parent)
	}
	// read: SELECT path FROM folders WHERE id IN ?
	var paths []string
	for _, f := range sn.objects {
		if f.Kind == directory.KindFolder && slices.Contains(folderIDs, f.ID) {
			paths = append(paths, f.Path)
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for _, p := range paths {
		pids, err := directory.PathIDs(p)
		if err != nil {
			panic(err)
		}
		for _, id := range pids {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// entriesOf is the read "acl_entries WHERE principal_id IN ?" of several functions below.
func entriesOf(sn *snapshot, principals []uuid.UUID) []snapEntry {
	var out []snapEntry
	for _, e := range sn.entries {
		if slices.Contains(principals, e.PrincipalID) {
			out = append(out, e)
		}
	}
	return out
}

// oldRoots is Service.Roots on the principal set principals.
func oldRoots(sn *snapshot, principals []uuid.UUID) []uuid.UUID {
	if len(principals) == 0 {
		return nil
	}
	rows := entriesOf(sn, principals)
	var recursive []string
	for _, r := range rows {
		if r.Inherit {
			recursive = append(recursive, r.TargetPath)
		}
	}
	slices.SortFunc(rows, func(a, b snapEntry) int { return strings.Compare(a.TargetPath, b.TargetPath) })
	var out []uuid.UUID
	for _, r := range rows {
		below := slices.ContainsFunc(recursive, func(p string) bool { return r.TargetPath != p && strings.HasPrefix(r.TargetPath, p) })
		if !below && !slices.Contains(out, r.TargetID) {
			out = append(out, r.TargetID)
		}
	}
	return out
}

// oldHolds is holds (check.go).
func oldHolds(sn *snapshot, principals []uuid.UUID, p Permission, path string, recursiveOnly bool) bool {
	if len(principals) == 0 {
		return false
	}
	anc := directory.Ancestors(path)
	// read: acl_entries WHERE principal_id IN ? AND permission IN implying(p) AND <the case below>
	for _, e := range entriesOf(sn, principals) {
		if !slices.Contains(implying(p), e.Permission) {
			continue
		}
		var match bool
		switch {
		case recursiveOnly:
			match = e.Inherit && (e.TargetPath == path || slices.Contains(anc, e.TargetPath))
		case p == Read && len(anc) == 0:
			match = strings.HasPrefix(e.TargetPath, path)
		case p == Read:
			match = strings.HasPrefix(e.TargetPath, path) || (e.Inherit && slices.Contains(anc, e.TargetPath))
		case len(anc) == 0:
			match = e.TargetPath == path
		default:
			match = e.TargetPath == path || (e.Inherit && slices.Contains(anc, e.TargetPath))
		}
		if match {
			return true
		}
	}
	return false
}

// oldCan is Service.Can on the principal set principals.
func oldCan(sn *snapshot, principals []uuid.UUID, p Permission, targetID uuid.UUID) bool {
	obj, ok := oldLocate(sn, targetID)
	if !ok {
		return false
	}
	return oldHolds(sn, principals, p, obj.Path, false)
}

// oldCanRecursively is Service.CanRecursively.
func oldCanRecursively(sn *snapshot, principals []uuid.UUID, p Permission, targetID uuid.UUID) bool {
	obj, ok := oldLocate(sn, targetID)
	if !ok {
		return false
	}
	return oldHolds(sn, principals, p, obj.Path, true)
}

// oldEffective is Service.Effective.
func oldEffective(sn *snapshot, principals []uuid.UUID, paths []string) map[string]Set {
	out := make(map[string]Set, len(paths))
	for _, p := range paths {
		out[p] = 0
	}
	if len(principals) == 0 {
		return out
	}
	seen := map[string]bool{}
	var want []string
	for _, p := range paths {
		for _, q := range append(directory.Ancestors(p), p) {
			if !seen[q] {
				seen[q] = true
				want = append(want, q)
			}
		}
	}
	at, rec := map[string]Set{}, map[string]Set{}
	// read: acl_entries WHERE principal_id IN ? AND target_path IN ? (chunked)
	for _, r := range entriesOf(sn, principals) {
		if !seen[r.TargetPath] {
			continue
		}
		at[r.TargetPath] |= closure(r.Permission)
		if r.Inherit {
			rec[r.TargetPath] |= closure(r.Permission)
		}
	}
	var lacking []string
	for _, p := range paths {
		set := at[p]
		for _, a := range directory.Ancestors(p) {
			set |= rec[a]
		}
		out[p] = set
		if !set.Has(Read) {
			lacking = append(lacking, p)
		}
	}
	if len(lacking) == 0 {
		return out
	}
	// read: SELECT DISTINCT target_path FROM acl_entries WHERE principal_id IN ?
	up := map[string]bool{}
	for _, e := range entriesOf(sn, principals) {
		for _, a := range directory.Ancestors(e.TargetPath) {
			up[a] = true
		}
	}
	for _, p := range lacking {
		if up[p] {
			out[p] |= closure(Read)
		}
	}
	return out
}

// oldMayWrite is mayWrite (grant.go).
func oldMayWrite(sn *snapshot, principals []uuid.UUID, p Permission, path string, recursive bool) bool {
	for _, q := range []Permission{ACL, p} {
		if !oldHolds(sn, principals, q, path, recursive) {
			return false
		}
	}
	return true
}

// oldCanMove is Service.CanMove.
func oldCanMove(sn *snapshot, principals []uuid.UUID, objectID, destID uuid.UUID) bool {
	obj, ok := oldLocate(sn, objectID)
	if !ok {
		return false
	}
	dest, ok := oldLocate(sn, destID)
	if !ok || dest.Kind != directory.KindFolder {
		return false
	}
	if !oldHolds(sn, principals, Admin, obj.Path, obj.Kind == directory.KindFolder) {
		return false
	}
	return oldHolds(sn, principals, Create, dest.Path, false)
}

// oldApplied is an applied entry as the comparison sees it.
type oldApplied struct {
	Entry     snapEntry
	Inherited bool
}

// oldEntries is Service.Entries; ok false when the object does not exist.
func oldEntries(sn *snapshot, targetID uuid.UUID) ([]oldApplied, bool) {
	obj, ok := oldLocate(sn, targetID)
	if !ok {
		return nil, false
	}
	anc := directory.Ancestors(obj.Path)
	var rows []snapEntry
	// read: acl_entries WHERE target_path = ? OR (inherit AND target_path IN ancestors)
	for _, e := range sn.entries {
		if e.TargetPath == obj.Path || (len(anc) > 0 && e.Inherit && slices.Contains(anc, e.TargetPath)) {
			rows = append(rows, e)
		}
	}
	slices.SortFunc(rows, func(a, b snapEntry) int {
		if d := len(a.TargetPath) - len(b.TargetPath); d != 0 {
			return d
		}
		return slices.Index(all, a.Permission) - slices.Index(all, b.Permission)
	})
	out := make([]oldApplied, len(rows))
	for i, r := range rows {
		out[i] = oldApplied{Entry: r, Inherited: r.TargetPath != obj.Path}
	}
	return out, true
}

// oldActive is directory.User.Active.
func oldActive(u snapObject, now time.Time) bool {
	return u.Enabled && u.ApprovedAt != nil && (u.ExpiresAt == nil || u.ExpiresAt.After(now))
}

// oldHolders is Service.Holders.
func oldHolders(sn *snapshot, p Permission, objectID uuid.UUID, now time.Time) ([]uuid.UUID, bool) {
	entries, ok := oldEntries(sn, objectID)
	if !ok {
		return nil, false
	}
	ts := now.UTC().Truncate(time.Microsecond)
	// members: memberships WHERE group_id IN (groups) AND (expires_at IS NULL OR expires_at > ?)
	members := func(group func(snapObject) bool) []uuid.UUID {
		var out []uuid.UUID
		for _, m := range sn.memberships {
			g, ok := sn.byID[m.GroupID]
			if ok && g.Kind == directory.KindGroup && group(g) && (m.ExpiresAt == nil || m.ExpiresAt.After(ts)) {
				out = append(out, m.UserID)
			}
		}
		return out
	}
	seen := map[uuid.UUID]bool{}
	var candidates []uuid.UUID
	add := func(ids []uuid.UUID) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				candidates = append(candidates, id)
			}
		}
	}
	for _, ap := range entries {
		e := ap.Entry
		if !closure(e.Permission).Has(p) {
			continue
		}
		var ids []uuid.UUID
		switch e.PrincipalKind {
		case directory.KindUser:
			ids = []uuid.UUID{e.PrincipalID}
		case directory.KindGroup:
			ids = members(func(g snapObject) bool { return g.ID == e.PrincipalID })
		case directory.KindFolder:
			f, ok := sn.byID[e.PrincipalID]
			if !ok || f.Kind != directory.KindFolder {
				continue
			}
			below := func(folderID uuid.UUID) bool {
				x, ok := sn.byID[folderID]
				return ok && x.Kind == directory.KindFolder && strings.HasPrefix(x.Path, f.Path)
			}
			for _, o := range sn.objects {
				if o.Kind == directory.KindUser && below(o.Parent) {
					ids = append(ids, o.ID)
				}
			}
			ids = append(ids, members(func(g snapObject) bool { return below(g.Parent) })...)
		}
		add(ids)
	}
	out := []uuid.UUID{}
	for _, id := range candidates {
		if u, ok := sn.byID[id]; ok && u.Kind == directory.KindUser && oldActive(u, now) {
			out = append(out, id)
		}
	}
	return out, true
}

// oldReachT is directory.Reach.
type oldReachT struct {
	Prefixes []string
	IDs      []uuid.UUID
	Up       []uuid.UUID
}

// oldReach is Service.Reach on the principal set principals.
func oldReach(sn *snapshot, principals []uuid.UUID, p Permission) oldReachT {
	var reach oldReachT
	if len(principals) == 0 {
		return reach
	}
	rows := entriesOf(sn, principals)
	seenPath, seenID, seenUp := map[string]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, r := range rows {
		if closure(r.Permission).Has(p) {
			switch {
			case r.Inherit && !seenPath[r.TargetPath]:
				seenPath[r.TargetPath] = true
				reach.Prefixes = append(reach.Prefixes, r.TargetPath)
			case !r.Inherit && !seenID[r.TargetID]:
				seenID[r.TargetID] = true
				reach.IDs = append(reach.IDs, r.TargetID)
			}
		}
		if p == Read {
			ids, err := directory.PathIDs(r.TargetPath)
			if err != nil {
				panic(err)
			}
			for _, id := range ids[:len(ids)-1] {
				if !seenUp[id] {
					seenUp[id] = true
					reach.Up = append(reach.Up, id)
				}
			}
		}
	}
	return reach
}

// oldInReach is directory.inReach, evaluated on one row o: a folder by its own path, any other
// kind by its folder's path ("folder_id IN (SELECT id FROM folders WHERE path LIKE …)").
func oldInReach(sn *snapshot, o snapObject, reach oldReachT) bool {
	path := o.Path
	if o.Kind != directory.KindFolder {
		f, ok := sn.byID[o.Parent]
		if !ok {
			return false
		}
		path = f.Path
	}
	for _, p := range reach.Prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	if slices.Contains(reach.IDs, o.ID) {
		return true
	}
	return o.Kind == directory.KindFolder && slices.Contains(reach.Up, o.ID)
}

// listQuery is a listing of the comparison: Find's filters (FindQuery, Service.filtered) plus the
// IDs filter object-query adds. Empty Kinds is every kind; Under and Parent name folders.
type listQuery struct {
	Kinds    []string
	IDs      []uuid.UUID
	Q        string
	Under    *uuid.UUID
	Parent   *uuid.UUID
	Inactive bool
	Awaiting bool
}

func (q listQuery) kinds() []string {
	if len(q.Kinds) == 0 {
		return allKinds
	}
	return q.Kinds
}

// oldFiltered is Service.filtered on one row o (its kind's spec), with the IDs filter added.
func oldFiltered(sn *snapshot, o snapObject, reach oldReachT, q listQuery, now time.Time) bool {
	if !slices.Contains(q.kinds(), o.Kind) || !oldInReach(sn, o, reach) {
		return false
	}
	if q.IDs != nil && !slices.Contains(q.IDs, o.ID) {
		return false
	}
	if q.Q != "" {
		k := db.Key(q.Q)
		match := strings.Contains(o.NameKey, k) || (o.EmailKey != "" && strings.HasPrefix(o.EmailKey, k)) ||
			(o.DisplayKey != "" && strings.Contains(o.DisplayKey, k)) || (o.DescKey != "" && strings.Contains(o.DescKey, k))
		if !match {
			return false
		}
	}
	folderPath := func(id uuid.UUID) string { return sn.byID[id].Path }
	if q.Under != nil {
		under := folderPath(*q.Under)
		if o.Kind == directory.KindFolder {
			if !strings.HasPrefix(o.Path, under) || o.Path == under {
				return false
			}
		} else if !strings.HasPrefix(folderPath(o.Parent), under) {
			return false
		}
	}
	if q.Parent != nil && o.Parent != *q.Parent {
		return false
	}
	if o.Kind == directory.KindUser {
		switch {
		case q.Awaiting:
			return o.ApprovedAt == nil
		case !q.Inactive:
			return oldActive(o, now)
		}
	}
	return true
}

// oldList is the union over q's kinds of Find with oldReach's reach, as a set of ids.
func oldList(sn *snapshot, principals []uuid.UUID, p Permission, q listQuery, now time.Time) []uuid.UUID {
	reach := oldReach(sn, principals, p)
	var out []uuid.UUID
	for _, o := range sn.objects {
		if oldFiltered(sn, o, reach, q, now) {
			out = append(out, o.ID)
		}
	}
	return out
}
