package directory

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Reach is where a caller holds a permission, in the terms SQL can filter on (admin-ux design.md
// Decision 5): an object is in it when its path starts with one of Prefixes (the paths of folders
// carrying a recursive entry), its id is in IDs (targets of non-recursive entries), or it is a
// folder whose id is in Up (the folders above every target; read only). The empty Reach holds
// nothing.
type Reach struct {
	Prefixes []string
	IDs      []uuid.UUID
	Up       []uuid.UUID
}

// idChunk bounds the ids of one IN list.
const idChunk = 500

// kindSpec names a kind's table and its key columns ("" where the kind has none): name is what
// ranks 0 and 1 and the order compare, email rank 2, display rank 3, desc only matches.
type kindSpec struct {
	kind, table                string
	name, email, display, desc string
}

var specs = map[string]kindSpec{
	KindFolder: {KindFolder, "folders", "name_key", "", "", ""},
	KindUser:   {KindUser, "users", "username_key", "email_key", "display_name_key", ""},
	KindGroup:  {KindGroup, "user_groups", "name_key", "", "", "description_key"},
	KindClient: {KindClient, "clients", "slug", "", "name_key", ""},
}

// kinds is the order of a search's kinds, for ties.
var kinds = []string{KindFolder, KindUser, KindGroup, KindClient}

// inReach is the SQL condition "the row is in reach" for a row of spec whose columns are prefixed by
// col ("" or "users."), with its arguments. The empty Reach gives a condition no row meets.
func inReach(spec kindSpec, col string, reach Reach) (string, []any) {
	var parts []string
	var args []any
	if len(reach.Prefixes) > 0 {
		likes := make([]string, len(reach.Prefixes))
		for i, p := range reach.Prefixes {
			// Paths hold only hex, '-' and '/': the pattern needs no escaping.
			likes[i] = "path LIKE ?"
			args = append(args, p+"%")
		}
		if spec.kind == KindFolder {
			for i := range likes {
				likes[i] = col + likes[i]
			}
			parts = append(parts, strings.Join(likes, " OR "))
		} else {
			parts = append(parts, col+"folder_id IN (SELECT id FROM folders WHERE "+strings.Join(likes, " OR ")+")")
		}
	}
	ids := reach.IDs
	if spec.kind == KindFolder {
		ids = append(slices.Clone(ids), reach.Up...)
	}
	for chunk := range slices.Chunk(ids, idChunk) {
		parts = append(parts, col+"id IN ?")
		args = append(args, chunk)
	}
	if len(parts) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// escapeLike escapes a folded key for LIKE with '!' as the escape character.
func escapeLike(k string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(k)
}

// likePattern is a substring LIKE pattern for the folded q, with '!' as the escape character.
func likePattern(q string) string { return "%" + escapeLike(db.Key(q)) + "%" }

// prefixPattern is a prefix LIKE pattern for the folded q: emails match from their start only, so
// that a query does not find every address of a shared domain.
func prefixPattern(q string) string { return escapeLike(db.Key(q)) + "%" }

// rankSQL is the rank of a row of spec for the folded query k (Decision 5's table: 0 name equals
// k, 1 name starts with k, 2 email starts with k, 3 display name starts with k, 4 anything else),
// as SQL with its arguments. rankOf computes the same in Go.
func rankSQL(spec kindSpec, k string) (string, []any) {
	pre := escapeLike(k) + "%"
	sql := "CASE WHEN " + spec.name + " = ? THEN 0 WHEN " + spec.name + " LIKE ? ESCAPE '!' THEN 1"
	args := []any{k, pre}
	if spec.email != "" {
		sql += " WHEN " + spec.email + " LIKE ? ESCAPE '!' THEN 2"
		args = append(args, pre)
	}
	if spec.display != "" {
		sql += " WHEN " + spec.display + " LIKE ? ESCAPE '!' THEN 3"
		args = append(args, pre)
	}
	return sql + " ELSE 4 END", args
}

// keysOf returns the name, email and display-name keys of an item's row.
func keysOf(it Item) (name, email, display string) {
	switch r := it.Row.(type) {
	case Folder:
		return r.NameKey, "", ""
	case User:
		return r.UsernameKey, r.EmailKey, r.DisplayNameKey
	case Group:
		return r.NameKey, "", ""
	case Client:
		return r.Slug, "", r.NameKey
	}
	return "", "", ""
}

// rankOf is rankSQL in Go, for the cursor and for merging kinds; 0 when k is empty.
func rankOf(it Item, k string) int {
	if k == "" {
		return 0
	}
	name, email, display := keysOf(it)
	switch {
	case name == k:
		return 0
	case strings.HasPrefix(name, k):
		return 1
	case email != "" && strings.HasPrefix(email, k):
		return 2
	case display != "" && strings.HasPrefix(display, k):
		return 3
	}
	return 4
}

// FindQuery selects objects of one kind (Decision 5). Q is contained in the name, display-name or
// description key, or starts the email key. Only objects in Reach are found, unless Everywhere, which
// only trusted callers (the dev seed) set: no HTTP handler does. Under is a folder's path: only objects in it or below
// (folders: below it). Parent, when set, keeps only the direct children of that folder: folders
// whose parent it is, other kinds whose folder it is. Users are active ones unless Inactive; only
// those awaiting approval with Awaiting, whatever Inactive says. After is the last id of the
// previous page; Limit 0 counts only.
type FindQuery struct {
	Kind       string
	Q          string
	Reach      Reach
	Everywhere bool
	Under      string
	Parent     *uuid.UUID
	Inactive   bool
	Awaiting   bool
	After      *uuid.UUID
	Limit      int
}

// Page is one page of a listing: Next is the id to pass as After for the following page, nil
// on the last; Total counts every match.
type Page struct {
	Items []Item
	Next  *uuid.UUID
	Total int64
}

// ErrUnknownCursor is an After that names no row the same query without it would list.
var ErrUnknownCursor = errors.New("unknown cursor")

// filtered is the query of q's kind with every filter but the cursor.
func (s *Service) filtered(tx *gorm.DB, spec kindSpec, q FindQuery) *gorm.DB {
	f := tx.Table(spec.table)
	if !q.Everywhere {
		sql, args := inReach(spec, "", q.Reach)
		f = f.Where(sql, args...)
	}
	if q.Q != "" {
		p := likePattern(q.Q)
		var ors []string
		var args []any
		for _, c := range []string{spec.name, spec.email, spec.display, spec.desc} {
			if c != "" {
				ors = append(ors, c+" LIKE ? ESCAPE '!'")
				if c == spec.email {
					args = append(args, prefixPattern(q.Q))
				} else {
					args = append(args, p)
				}
			}
		}
		f = f.Where("("+strings.Join(ors, " OR ")+")", args...)
	}
	if q.Under != "" {
		if spec.kind == KindFolder {
			f = f.Where("path LIKE ? AND path <> ?", q.Under+"%", q.Under)
		} else {
			f = f.Where("folder_id IN (SELECT id FROM folders WHERE path LIKE ?)", q.Under+"%")
		}
	}
	if q.Parent != nil {
		if spec.kind == KindFolder {
			f = f.Where("parent_id = ?", *q.Parent)
		} else {
			f = f.Where("folder_id = ?", *q.Parent)
		}
	}
	switch spec.kind {
	case KindUser:
		switch {
		case q.Awaiting:
			f = f.Where("approved_at IS NULL")
		case !q.Inactive:
			f = f.Where("enabled = ? AND approved_at IS NOT NULL AND (expires_at IS NULL OR expires_at > ?)", true, s.ts())
		}
	case KindClient:
		f = f.Where("id <> ?", AdminClientID)
	}
	return f
}

// Find returns a page of the objects q selects, by rank (with a Q), then name key, then id.
func (s *Service) Find(ctx context.Context, q FindQuery) (Page, error) {
	tx := s.db.WithContext(ctx)
	spec, ok := specs[q.Kind]
	if !ok {
		return Page{}, &InvalidError{Field: "kind", Reason: "unknown kind"}
	}
	var page Page
	if err := s.filtered(tx, spec, q).Count(&page.Total).Error; err != nil {
		return Page{}, err
	}
	page.Items = []Item{}
	if q.Limit <= 0 {
		return page, nil
	}
	k := db.Key(q.Q)
	rank, rankArgs := "", []any(nil)
	if k != "" {
		rank, rankArgs = rankSQL(spec, k)
	}
	rows := s.filtered(tx, spec, q)
	if q.After != nil {
		cur, err := s.load(tx, spec, s.filtered(tx, spec, q).Where("id = ?", *q.After))
		if err != nil {
			return Page{}, err
		}
		if len(cur) == 0 {
			return Page{}, ErrUnknownCursor
		}
		key, _, _ := keysOf(cur[0])
		if rank == "" {
			rows = rows.Where("("+spec.name+" > ? OR ("+spec.name+" = ? AND id > ?))", key, key, cur[0].ID)
		} else {
			r := rankOf(cur[0], k)
			var args []any
			args = append(append(args, rankArgs...), r)
			args = append(append(args, rankArgs...), r, key)
			args = append(append(args, rankArgs...), r, key, cur[0].ID)
			rows = rows.Where("(("+rank+") > ? OR (("+rank+") = ? AND "+spec.name+" > ?) OR (("+rank+") = ? AND "+
				spec.name+" = ? AND id > ?))", args...)
		}
	}
	order := clause.OrderBy{Expression: clause.Expr{SQL: spec.name + ", id", WithoutParentheses: true}}
	if rank != "" {
		order = clause.OrderBy{Expression: clause.Expr{SQL: rank + ", " + spec.name + ", id", Vars: rankArgs, WithoutParentheses: true}}
	}
	items, err := s.load(tx, spec, rows.Clauses(order).Limit(q.Limit+1))
	if err != nil {
		return Page{}, err
	}
	if len(items) > q.Limit {
		items = items[:q.Limit]
		next := items[len(items)-1].ID
		page.Next = &next
	}
	page.Items = items
	return page, nil
}

// Search finds objects of every kind matching q.Q, at most q.Limit, merged by rank, name key and
// id; users of every state. Each kind is read with q's filters (Find's), so the reach and the
// ranking are Find's.
func (s *Service) Search(ctx context.Context, q FindQuery) ([]Item, error) {
	k := db.Key(q.Q)
	type ranked struct {
		Item
		rank int
		key  string
		kind int
	}
	var all []ranked
	for i, kind := range kinds {
		kq := q
		kq.Kind, kq.Inactive, kq.After = kind, true, nil
		page, err := s.Find(ctx, kq)
		if err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			key, _, _ := keysOf(it)
			all = append(all, ranked{it, rankOf(it, k), key, i})
		}
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.key, b.key), cmp.Compare(a.kind, b.kind))
	})
	out := make([]Item, 0, min(len(all), q.Limit))
	for _, r := range all {
		if len(out) == q.Limit {
			break
		}
		out = append(out, r.Item)
	}
	return out, nil
}

// load runs q (on spec's table) into rows of spec's kind and returns them as items.
func (s *Service) load(tx *gorm.DB, spec kindSpec, q *gorm.DB) ([]Item, error) {
	var (
		fs []Folder
		us []User
		gs []Group
		cs []Client
	)
	var dst any
	switch spec.kind {
	case KindFolder:
		dst = &fs
	case KindUser:
		dst = &us
	case KindGroup:
		dst = &gs
	default:
		dst = &cs
	}
	if err := q.Find(dst).Error; err != nil {
		return nil, err
	}
	var folderIDs []uuid.UUID
	for _, u := range us {
		folderIDs = append(folderIDs, u.FolderID)
	}
	for _, g := range gs {
		folderIDs = append(folderIDs, g.FolderID)
	}
	for _, c := range cs {
		folderIDs = append(folderIDs, c.FolderID)
	}
	paths, err := folderPaths(tx, folderIDs)
	if err != nil {
		return nil, err
	}
	// items() puts kinds in a fixed order; a load is one kind, so the query's order stays.
	return items(fs, us, gs, cs, paths), nil
}

// folderPaths returns the path of each of the folders.
func folderPaths(tx *gorm.DB, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	paths := map[uuid.UUID]string{}
	for chunk := range slices.Chunk(ids, idChunk) {
		var fs []Folder
		if err := tx.Select("id", "path").Where("id IN ?", chunk).Find(&fs).Error; err != nil {
			return nil, err
		}
		for _, f := range fs {
			paths[f.ID] = f.Path
		}
	}
	return paths, nil
}

// Items returns the objects with the given ids that exist, with their rows, by id. The reserved
// admin client is none of them.
func (s *Service) Items(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Item, error) {
	tx := s.db.WithContext(ctx)
	out := map[uuid.UUID]Item{}
	for chunk := range slices.Chunk(ids, idChunk) {
		for _, kind := range kinds {
			spec := specs[kind]
			q := tx.Table(spec.table).Where("id IN ?", chunk)
			if kind == KindClient {
				q = q.Where("id <> ?", AdminClientID)
			}
			its, err := s.load(tx, spec, q)
			if err != nil {
				return nil, err
			}
			for _, it := range its {
				out[it.ID] = it
			}
		}
	}
	return out, nil
}

// MemberQuery selects entries of a members or memberships listing (Decision 9). Q matches the
// name key of every entry, and the other search keys (email and display name, or description) of
// the entries in ReadReach only, so that the filter tells nothing about an unreadable entry
// beyond its name. Expiring keeps memberships with an expiry. After is the last entry's id of the
// previous page.
type MemberQuery struct {
	Q         string
	Expiring  bool
	ReadReach Reach
	After     *uuid.UUID
	Limit     int
}

// MemberEntry is one membership seen from one side: ID is the member (members) or the group
// (memberships).
type MemberEntry struct {
	ID        uuid.UUID
	ExpiresAt *time.Time
	Note      string
}

// MemberList is a page of MemberEntry, as Page.
type MemberList struct {
	Items []MemberEntry
	Next  *uuid.UUID
	Total int64
}

// MemberPage returns the unexpired members of a group, by username key, then id.
func (s *Service) MemberPage(ctx context.Context, groupID uuid.UUID, q MemberQuery) (MemberList, error) {
	tx := s.db.WithContext(ctx)
	var g Group
	if err := take(tx, &g, groupID); err != nil {
		return MemberList{}, err
	}
	return s.relationPage(tx, specs[KindUser], "member_user_id", "group_id", groupID, q)
}

// MembershipPage returns the unexpired memberships of a user, by group name key, then id.
func (s *Service) MembershipPage(ctx context.Context, userID uuid.UUID, q MemberQuery) (MemberList, error) {
	tx := s.db.WithContext(ctx)
	var u User
	if err := take(tx, &u, userID); err != nil {
		return MemberList{}, err
	}
	return s.relationPage(tx, specs[KindGroup], "group_id", "member_user_id", userID, q)
}

// relationPage lists the rows of other's table joined to the memberships whose own column is id.
func (s *Service) relationPage(tx *gorm.DB, other kindSpec, join, own string, id uuid.UUID, q MemberQuery) (MemberList, error) {
	t := other.table + "."
	filtered := func() *gorm.DB {
		f := tx.Table("memberships").Joins("JOIN "+other.table+" ON "+t+"id = memberships."+join).
			Where("memberships."+own+" = ?", id).
			Where("(memberships.expires_at IS NULL OR memberships.expires_at > ?)", s.ts())
		if q.Expiring {
			f = f.Where("memberships.expires_at IS NOT NULL")
		}
		if q.Q != "" {
			p := likePattern(q.Q)
			var extra []string
			var extraArgs []any
			for _, c := range []string{other.email, other.display, other.desc} {
				if c != "" {
					extra = append(extra, t+c+" LIKE ? ESCAPE '!'")
					if c == other.email {
						extraArgs = append(extraArgs, prefixPattern(q.Q))
					} else {
						extraArgs = append(extraArgs, p)
					}
				}
			}
			in, inArgs := inReach(other, t, q.ReadReach)
			args := append([]any{p}, inArgs...)
			f = f.Where("("+t+other.name+" LIKE ? ESCAPE '!' OR ("+in+" AND ("+strings.Join(extra, " OR ")+")))",
				append(args, extraArgs...)...)
		}
		return f
	}
	type row struct {
		ID        uuid.UUID  `gorm:"column:id"`
		Skey      string     `gorm:"column:skey"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
		Note      string     `gorm:"column:note"`
	}
	sel := t + "id AS id, " + t + other.name + " AS skey, memberships.expires_at AS expires_at, memberships.note AS note"
	var out MemberList
	if err := filtered().Count(&out.Total).Error; err != nil {
		return MemberList{}, err
	}
	out.Items = []MemberEntry{}
	if q.Limit <= 0 {
		return out, nil
	}
	rows := filtered()
	if q.After != nil {
		var cur []row
		if err := filtered().Select(sel).Where(t+"id = ?", *q.After).Scan(&cur).Error; err != nil {
			return MemberList{}, err
		}
		if len(cur) == 0 {
			return MemberList{}, ErrUnknownCursor
		}
		c := cur[0]
		rows = rows.Where("("+t+other.name+" > ? OR ("+t+other.name+" = ? AND "+t+"id > ?))", c.Skey, c.Skey, c.ID)
	}
	var rs []row
	if err := rows.Select(sel).Order(t + other.name + ", " + t + "id").Limit(q.Limit + 1).Scan(&rs).Error; err != nil {
		return MemberList{}, err
	}
	if len(rs) > q.Limit {
		rs = rs[:q.Limit]
		next := rs[len(rs)-1].ID
		out.Next = &next
	}
	for _, r := range rs {
		out.Items = append(out.Items, MemberEntry{ID: r.ID, ExpiresAt: utcPtr(r.ExpiresAt), Note: r.Note})
	}
	return out, nil
}

// FillSearchKeys computes the search keys (migration 00012) of rows that have a value but an
// empty key: the rows written before the migration. Batches of 500; each row by a conditional
// update, so a value changed meanwhile (by a writer that set its own key) keeps that key. It
// returns the number of rows filled; a second run fills none.
func (s *Service) FillSearchKeys(ctx context.Context) (int64, error) {
	tx := s.db.WithContext(ctx)
	var n int64
	for _, c := range []struct{ table, value, key string }{
		{"users", "display_name", "display_name_key"},
		{"user_groups", "description", "description_key"},
		{"clients", "name", "name_key"},
	} {
		var after *uuid.UUID
		for {
			var rows []struct {
				ID uuid.UUID `gorm:"column:id"`
				V  string    `gorm:"column:v"`
			}
			q := tx.Table(c.table).Select("id, " + c.value + " AS v").Where(c.key + " = '' AND " + c.value + " <> ''")
			if c.table == "clients" {
				q = q.Where("id <> ?", AdminClientID) // the reserved row is no directory object
			}
			if after != nil {
				q = q.Where("id > ?", *after)
			}
			if err := q.Order("id").Limit(idChunk).Scan(&rows).Error; err != nil {
				return n, err
			}
			for _, r := range rows {
				done, err := fillKey(tx, c.table, c.value, c.key, r.ID, r.V)
				if err != nil {
					return n, err
				}
				n += done
			}
			if len(rows) < idChunk {
				break
			}
			after = &rows[len(rows)-1].ID
		}
	}
	return n, nil
}

// fillKey sets the key of row id to Key(v), only while its key is empty and its value still v.
func fillKey(tx *gorm.DB, table, value, key string, id uuid.UUID, v string) (int64, error) {
	res := tx.Table(table).Where("id = ? AND "+key+" = '' AND "+value+" = ?", id, v).Update(key, db.Key(v))
	return res.RowsAffected, res.Error
}
