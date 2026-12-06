package access

// Oracle 2 of the equivalence test (object-query design.md Decision 20.4): the access rule written
// directly as an SQL EXISTS predicate per row, slow and plain, sharing nothing with the access
// condition of condition.go but the principal set (the new expand). It answers every question of
// the comparison on the database.

import (
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// prefix is the SQL "the path b starts with the path a".
func prefix(a, b string) string { return "SUBSTR(" + b + ", 1, LENGTH(" + a + ")) = " + a }

// existsSQL is "principals hold p on the row o": an entry of theirs implying p applies to o
// (its target is o, or a folder above o and the entry is recursive), held recursively when
// recursive (only recursive entries on o or above); for read, also any entry on a target strictly
// below the folder o (upward read).
func existsSQL(principals []uuid.UUID, p Permission, recursive bool) (string, []any) {
	if len(principals) == 0 {
		return "1 = 0", nil
	}
	applies := "e.target_id = o.id OR (e.inherit AND " + prefix("t.path", "o.path") + ")"
	if recursive {
		applies = "e.inherit AND " + prefix("t.path", "o.path")
	}
	sql := "EXISTS (SELECT 1 FROM acl_entries e JOIN directory_objects t ON t.id = e.target_id " +
		"WHERE e.principal_id IN ? AND e.permission IN ? AND (" + applies + "))"
	args := []any{principals, implying(p)}
	if p == Read && !recursive {
		sql += " OR EXISTS (SELECT 1 FROM acl_entries e JOIN directory_objects t ON t.id = e.target_id " +
			"WHERE e.principal_id IN ? AND o.kind = 0 AND LENGTH(t.path) > LENGTH(o.path) AND " + prefix("o.path", "t.path") + ")"
		args = append(args, principals)
	}
	return sql, args
}

// existsOracle answers with existsSQL on the new expand's principal sets (prod's).
type existsOracle struct {
	fx   *equivFixture
	prod *production
}

func (x *existsOracle) name() string { return "EXISTS" }

func (x *existsOracle) fail(what string, err error) { x.fx.errorf("EXISTS %s: %v", what, err) }

func (x *existsOracle) expand(user uuid.UUID) []uuid.UUID { return x.prod.expand(user) }

// roots: the targets of the user's entries that lie strictly below no recursive entry's target
// of theirs, by path.
func (x *existsOracle) roots(user uuid.UUID) []uuid.UUID {
	ps := x.expand(user)
	if len(ps) == 0 {
		return nil
	}
	var rows []struct {
		ID   uuid.UUID `gorm:"column:id"`
		Path string    `gorm:"column:path"`
	}
	if err := x.fx.gdb.Raw(`SELECT DISTINCT t.id, t.path FROM acl_entries e JOIN directory_objects t ON t.id = e.target_id
		WHERE e.principal_id IN ? AND NOT EXISTS (SELECT 1 FROM acl_entries e2 JOIN directory_objects t2 ON t2.id = e2.target_id
			WHERE e2.principal_id IN ? AND e2.inherit AND t2.path <> t.path AND `+prefix("t2.path", "t.path")+`)`, ps, ps).
		Scan(&rows).Error; err != nil {
		x.fail("roots", err)
		return nil
	}
	slices.SortFunc(rows, func(a, b struct {
		ID   uuid.UUID `gorm:"column:id"`
		Path string    `gorm:"column:path"`
	}) int {
		return strings.Compare(a.Path, b.Path)
	})
	var out []uuid.UUID
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

// holds reports whether the object id satisfies existsSQL (the admin client is no object).
func (x *existsOracle) holds(user uuid.UUID, p Permission, recursive bool, id uuid.UUID) bool {
	if id == directory.AdminClientID {
		return false
	}
	sql, args := existsSQL(x.expand(user), p, recursive)
	var n int64
	if err := x.fx.gdb.Table("directory_objects o").Where("o.id = ?", id).Where("("+sql+")", args...).Count(&n).Error; err != nil {
		x.fail("holds", err)
	}
	return n > 0
}

func (x *existsOracle) can(user uuid.UUID, p Permission, id uuid.UUID) bool {
	return x.holds(user, p, false, id)
}

func (x *existsOracle) canRecursively(user uuid.UUID, p Permission, id uuid.UUID) bool {
	return x.holds(user, p, true, id)
}

// effective is one statement: a column per permission for every path.
func (x *existsOracle) effective(user uuid.UUID, paths []string) map[string]Set {
	ps := x.expand(user)
	cols := []string{"o.path"}
	var args []any
	for _, p := range all {
		sql, a := existsSQL(ps, p, false)
		cols = append(cols, "CASE WHEN "+sql+" THEN 1 ELSE 0 END AS p_"+string(p))
		args = append(args, a...)
	}
	rows, err := x.fx.gdb.Table("directory_objects o").Select(strings.Join(cols, ", "), args...).
		Where("o.path IN ? AND o.id <> ?", paths, directory.AdminClientID).Rows()
	if err != nil {
		x.fail("effective", err)
		return nil
	}
	defer rows.Close()
	out := map[string]Set{}
	for _, p := range paths {
		out[p] = 0
	}
	for rows.Next() {
		var path string
		flags := make([]int, len(all))
		dest := []any{&path}
		for i := range flags {
			dest = append(dest, &flags[i])
		}
		if err := rows.Scan(dest...); err != nil {
			x.fail("effective scan", err)
			return nil
		}
		var set Set
		for i, p := range all {
			if flags[i] == 1 {
				set |= bits[p]
			}
		}
		out[path] = set
	}
	return out
}

func (x *existsOracle) mayWrite(user uuid.UUID, p Permission, target uuid.UUID, recursive bool) bool {
	return x.holds(user, ACL, recursive, target) && x.holds(user, p, recursive, target)
}

func (x *existsOracle) readPrincipal(user, principal uuid.UUID) bool {
	return x.holds(user, Read, false, principal)
}

func (x *existsOracle) kind(id uuid.UUID) string {
	o, err := directory.Locate(x.fx.gdb, id)
	if err != nil {
		return ""
	}
	return o.Kind
}

func (x *existsOracle) canMove(user, object, dest uuid.UUID) bool {
	k := x.kind(object)
	if k == "" || x.kind(dest) != directory.KindFolder {
		return false
	}
	return x.holds(user, Admin, k == directory.KindFolder, object) && x.holds(user, Create, false, dest)
}

// entries: every entry whose target is the object or a folder above it with inherit set.
func (x *existsOracle) entries(id uuid.UUID) []appliedKey {
	var rows []struct {
		ID        uuid.UUID `gorm:"column:id"`
		Inherited bool      `gorm:"column:inherited"`
	}
	if err := x.fx.gdb.Table("acl_entries e").
		Select("e.id, CASE WHEN e.target_id = o.id THEN 0 ELSE 1 END AS inherited").
		Joins("JOIN directory_objects t ON t.id = e.target_id").
		Joins("JOIN directory_objects o ON o.id = ?", id).
		Where("o.id <> ? AND (e.target_id = o.id OR (e.inherit AND "+prefix("t.path", "o.path")+"))", directory.AdminClientID).
		Scan(&rows).Error; err != nil {
		x.fail("entries", err)
	}
	out := []appliedKey{}
	for _, r := range rows {
		out = append(out, appliedKey{r.ID, r.Inherited})
	}
	return out
}

// holders: the active users u with an entry implying p applying to the object, whose principal
// is u, a group u is currently in, or a folder at or above u or above such a group.
func (x *existsOracle) holders(p Permission, id uuid.UUID) []uuid.UUID {
	now := x.fx.now.UTC()
	groups := "SELECT m.group_id FROM memberships m WHERE m.member_user_id = u.id AND (m.expires_at IS NULL OR m.expires_at > ?)"
	var out []uuid.UUID
	err := x.fx.gdb.Table("directory_objects u").
		Where("u.kind = 1 AND u.enabled = ? AND u.approved_at IS NOT NULL AND (u.expires_at IS NULL OR u.expires_at > ?)", true, now).
		Where(`EXISTS (SELECT 1 FROM acl_entries e
			JOIN directory_objects t ON t.id = e.target_id
			JOIN directory_objects o ON o.id = ?
			JOIN directory_objects pr ON pr.id = e.principal_id
			WHERE e.permission IN ? AND o.id <> ?
			  AND (e.target_id = o.id OR (e.inherit AND `+prefix("t.path", "o.path")+`))
			  AND (pr.id = u.id
			    OR pr.id IN (`+groups+`)
			    OR (pr.kind = 0 AND (`+prefix("pr.path", "u.path")+`
			      OR EXISTS (SELECT 1 FROM directory_objects g WHERE g.id IN (`+groups+`) AND `+prefix("pr.path", "g.path")+`)))))`,
			id, implying(p), directory.AdminClientID, now, now).
		Pluck("u.id", &out).Error
	if err != nil {
		x.fail("holders", err)
	}
	return out
}

func (x *existsOracle) list(user uuid.UUID, p Permission, q listQuery) []uuid.UUID {
	sql, args := existsSQL(x.expand(user), p, false)
	return findIDs(x.fx, "EXISTS", objectQuery(q, &directory.Condition{SQL: sql, Args: args}, x.prod.path))
}
