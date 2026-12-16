package directory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// idChunk bounds the ids of one IN list.
const idChunk = 500

// UserState narrows the user rows of a listing; other kinds pass (object-query design.md
// Decision 9).
type UserState int

const (
	UsersAll      UserState = iota // every user
	UsersActive                    // enabled, approved and not expired (User.Active)
	UsersAwaiting                  // awaiting approval
)

// Condition is an SQL boolean over the row alias "o" (directory_objects), with its arguments: the
// access condition package access renders (Decision 11). A Condition may use o.id, o.kind and
// o.path. Its SQL is always bracketed by the builder; empty SQL is "1 = 0", never "no condition".
type Condition struct {
	SQL  string
	Args []any
}

var unrestricted = &Condition{SQL: "1 = 1"}

// Unrestricted is the one Condition that applies no access condition: for trusted callers only
// (directory's own helpers, access's root short-cut, the dev seed). No HTTP handler names it.
func Unrestricted() *Condition { return unrestricted }

// ObjectQuery selects directory objects of every kind from the common table, one statement with
// no join (Decision 9). Every set field narrows; all combine. Kinds empty: every kind. Q is folded
// and contained in the name, display name or description key, or starts the email key. Under is a
// folder's path: objects below it. Parent: the folder's direct children. MemberOf: users currently
// in that group; Member: groups that user currently is in; NotMember: objects that are not a group
// that user currently is in; PrincipalOf: the objects that client
// lists. Users narrows user rows only. Allowed is required: the caller's access condition, or
// Unrestricted(). After is the last id of the previous page; Limit 0 counts only. The built-in
// admin client is never selected.
type ObjectQuery struct {
	Kinds       []string
	IDs         []uuid.UUID
	Q           string
	Under       string
	Parent      *uuid.UUID
	MemberOf    *uuid.UUID
	Member      *uuid.UUID
	NotMember   *uuid.UUID
	PrincipalOf *uuid.UUID
	Users       UserState
	Allowed     *Condition
	After       *uuid.UUID
	Limit       int
	// noTotal: the page alone, Total left 0 (Items, whose callers want the rows by id).
	noTotal bool
}

// Record is a directory object's list record, its common row: everything a listing searches,
// ranks and shows (Decision 1). Kind-only fields are zero for other kinds.
type Record struct {
	Object
	DisplayName   string // a user's display name, a client's name
	Description   string // a group's description
	Address       string // a user's email, a client's launch URL
	Enabled       bool
	ApprovedAt    *time.Time
	ExpiresAt     *time.Time
	EmailVerified bool
	Logo          string // a client's logo, as Client.Logo
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Active is User.Active on the record.
func (r Record) Active(now time.Time) bool {
	return User{Enabled: r.Enabled, ApprovedAt: r.ApprovedAt, ExpiresAt: r.ExpiresAt}.Active(now)
}

func (r objectRow) record() Record {
	return Record{
		Object: r.object(), DisplayName: str(r.DisplayName), Description: str(r.Description), Address: str(r.Address),
		Enabled: boolOf(r.Enabled), ApprovedAt: utcPtr(r.ApprovedAt), ExpiresAt: utcPtr(r.ExpiresAt),
		EmailVerified: boolOf(r.EmailVerified), Logo: str(r.Logo), CreatedAt: db.UTC(r.CreatedAt), UpdatedAt: db.UTC(r.UpdatedAt),
	}
}

// Item is an object's list record and, from Service.Item only, a user's or client's assembled
// object (whose kind row holds more than the record); listings leave both nil.
type Item struct {
	Record
	User   *User
	Client *Client
}

// Page is one page of a listing.
type Page = Rows[Item]

// ErrUnknownCursor is an After that names no row the same query without it would list.
var ErrUnknownCursor = errors.New("unknown cursor")

// errNoAccess is an ObjectQuery without Allowed: a programming error, not "find nothing".
var errNoAccess = errors.New("directory: ObjectQuery without Allowed")

// escapeLike escapes a folded key for LIKE with '!' as the escape character.
func escapeLike(k string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(k)
}

// qCondition is Q's condition on the common keys: contained in the name, display or description
// key, or starting the email key (address_key is NULL but for users). A NULL key matches no LIKE.
func qCondition(k string) (string, []any) {
	sub, pre := "%"+escapeLike(k)+"%", escapeLike(k)+"%"
	return "o.name_key LIKE ? ESCAPE '!' OR o.display_key LIKE ? ESCAPE '!' OR o.description_key LIKE ? ESCAPE '!' " +
		"OR o.address_key LIKE ? ESCAPE '!'", []any{sub, sub, sub, pre}
}

// rankSQL is the rank of a row for the folded query k: 0 name equals k, 1 name starts with k, 2
// email starts with k, 3 display name starts with k, 4 anything else (Decision 10).
func rankSQL(k string) (string, []any) {
	pre := escapeLike(k) + "%"
	return "CASE WHEN o.name_key = ? THEN 0 WHEN o.name_key LIKE ? ESCAPE '!' THEN 1 " +
		"WHEN o.address_key LIKE ? ESCAPE '!' THEN 2 WHEN o.display_key LIKE ? ESCAPE '!' THEN 3 ELSE 4 END", []any{k, pre, pre, pre}
}

// sqlParts is a conjunction under construction: every fragment bracketed, unconditionally
// (review C1: GORM brackets a Where only when it sees " OR " or " AND " with single spaces).
type sqlParts struct {
	parts []string
	args  []any
}

func (p *sqlParts) add(sql string, args ...any) {
	if strings.TrimSpace(sql) == "" {
		sql = "1 = 0"
	}
	p.parts = append(p.parts, "("+sql+")")
	p.args = append(p.args, args...)
}

func (p *sqlParts) sql() string { return strings.Join(p.parts, " AND ") }

// clone is a copy that adds without touching p.
func (p sqlParts) clone() sqlParts { return sqlParts{slices.Clone(p.parts), slices.Clone(p.args)} }

// where is q's conjunction without the cursor. With filter the kinds are a row filter
// ("o.kind + 0"), not an index range: see kindFilter.
func (q ObjectQuery) where(now time.Time, filter bool) (sqlParts, error) {
	var p sqlParts
	if q.Allowed == nil {
		return p, errNoAccess
	}
	if len(q.IDs) > idChunk {
		return p, &InvalidError{Field: "id", Code: "too_many", Reason: "too many"}
	}
	p.add("o.id <> ?", AdminClientID)
	if len(q.Kinds) > 0 && len(q.Kinds) < len(objectKinds) {
		ns, err := kindNumbers(q.Kinds)
		if err != nil {
			return p, err
		}
		if filter {
			p.add("o.kind + 0 IN ?", ns)
		} else {
			p.add("o.kind IN ?", ns)
		}
	}
	if q.IDs != nil {
		if len(q.IDs) == 0 {
			p.add("1 = 0")
		} else {
			p.add("o.id IN ?", q.IDs)
		}
	}
	if k := db.Key(q.Q); k != "" {
		sql, args := qCondition(k)
		p.add(sql, args...)
	}
	if q.Under != "" {
		ids, err := PathIDs(q.Under)
		if err != nil {
			return p, err
		}
		p.add("o.path >= ? AND o.path < ? AND o.id <> ?", q.Under, PathEnd(q.Under), ids[len(ids)-1])
	}
	if q.Parent != nil {
		p.add("o.parent_id = ?", *q.Parent)
	}
	cur, curArgs := CurrentMembership("m", now)
	if q.MemberOf != nil {
		p.add("o.id IN (SELECT m.member_user_id FROM memberships m WHERE m.group_id = ? AND "+cur+")", append([]any{*q.MemberOf}, curArgs...)...)
	}
	if q.Member != nil {
		p.add("o.id IN (SELECT m.group_id FROM memberships m WHERE m.member_user_id = ? AND "+cur+")", append([]any{*q.Member}, curArgs...)...)
	}
	if q.NotMember != nil {
		p.add("o.id NOT IN (SELECT m.group_id FROM memberships m WHERE m.member_user_id = ? AND "+cur+")", append([]any{*q.NotMember}, curArgs...)...)
	}
	if q.PrincipalOf != nil {
		p.add("o.id IN (SELECT cp.principal_id FROM client_principals cp WHERE cp.client_id = ?)", *q.PrincipalOf)
	}
	switch q.Users {
	case UsersActive:
		active, args := ActiveUser("o", now)
		p.add("o.kind <> ? OR "+active, append([]any{KindUserN}, args...)...)
	case UsersAwaiting:
		p.add("o.kind <> ? OR o.approved_at IS NULL", KindUserN)
	}
	if q.Allowed != unrestricted {
		p.add(q.Allowed.SQL, q.Allowed.Args...)
	}
	return p, nil
}

// Query is q's statement without the cursor, order and limit: the common table aliased o,
// filtered, for callers that select from it themselves (access's checks).
func Query(tx *gorm.DB, q ObjectQuery, now time.Time) (*gorm.DB, error) {
	p, err := q.where(now, false)
	if err != nil {
		return nil, err
	}
	return objects(tx).Where(p.sql(), p.args...), nil
}

// Readable returns which of ids the condition allows (a relation listing's unreadable rows).
func (s *Service) Readable(ctx context.Context, allowed *Condition, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	q, err := Query(s.db.WithContext(ctx), ObjectQuery{IDs: ids, Allowed: allowed}, s.now())
	if err != nil {
		return nil, err
	}
	var got []uuid.UUID
	if err := q.Pluck("o.id", &got).Error; err != nil {
		return nil, err
	}
	for _, id := range got {
		out[id] = true
	}
	return out, nil
}

// Find returns a page of the objects q selects: without Q by kind (folders, users, groups,
// clients), name key and id; with Q by rank, name key, kind and id (Decision 10). One count.
func (s *Service) Find(ctx context.Context, q ObjectQuery) (Page, error) {
	return find(s.db.WithContext(ctx), q, s.now())
}

// sortable is the size of a result the page statement may sort rather than read in order.
const sortable = 1000

// kindFilter decides how the kinds are rendered (o.kind IN ?, an index range on (kind, name_key,
// id), or o.kind + 0 IN ?, a row filter). The index serves the page's order, so the planner
// likes it, and without statistics SQLite takes "kind = 1" for a handful of rows: a caller who
// reads few users then walks every user. The kind is therefore a row filter when q is set (no
// index serves LIKE '%k%'; MariaDB would otherwise fetch nearly every row through the index, 3×
// slower than a scan), for the count of a restricted listing (the order does not matter), and
// for its page when the count says the result is small enough to sort (total ≤ sortable,
// total < 0 for the count itself). A wide listing keeps the index: reading users in order and
// stopping after a page beats sorting most of them.
func kindFilter(q ObjectQuery, total int64) bool {
	return db.Key(q.Q) != "" || (q.Allowed != unrestricted && total <= sortable)
}

func find(tx *gorm.DB, q ObjectQuery, now time.Time) (Page, error) {
	if k := db.Key(q.Q); k != "" && q.Limit > 0 {
		return findRanked(tx, q, now, k)
	}
	c, err := q.where(now, kindFilter(q, -1))
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: []Item{}}
	total := int64(len(q.IDs)) // without the count, at most the ids asked for
	if !q.noTotal {
		if err := objects(tx).Where(c.sql(), c.args...).Count(&page.Total).Error; err != nil {
			return Page{}, err
		}
		total = page.Total
	}
	if q.Limit <= 0 || total == 0 {
		return page, nil
	}
	p, err := q.where(now, kindFilter(q, total))
	if err != nil {
		return Page{}, err
	}
	rows := p.clone()
	if q.After != nil {
		var cur []struct {
			Kind    int    `gorm:"column:kind"`
			NameKey string `gorm:"column:name_key"`
		}
		c := p.clone()
		c.add("o.id = ?", *q.After)
		if err := objects(tx).Select("o.kind, o.name_key").Where(c.sql(), c.args...).Find(&cur).Error; err != nil {
			return Page{}, err
		}
		if len(cur) == 0 {
			return Page{}, ErrUnknownCursor
		}
		kc, nc, id := cur[0].Kind, cur[0].NameKey, *q.After
		rows.add("o.kind > ? OR (o.kind = ? AND (o.name_key > ? OR (o.name_key = ? AND o.id > ?)))", kc, kc, nc, nc, id)
	}
	var rs []objectRow
	if err := objects(tx).Where(rows.sql(), rows.args...).Select("o.*").Order("o.kind, o.name_key, o.id").
		Limit(q.Limit + 1).Find(&rs).Error; err != nil {
		return Page{}, err
	}
	fill(&page, rs, q.Limit)
	return page, nil
}

// findRanked is find with q: every row of the kinds is tested anyway (no index serves
// LIKE '%k%'), so the page and the count come from one pass, the count as a window over the
// filtered rows and the cursor applied outside it. Only a page past the last row (empty, with a
// cursor) counts again.
func findRanked(tx *gorm.DB, q ObjectQuery, now time.Time, k string) (Page, error) {
	p, err := q.where(now, true)
	if err != nil {
		return Page{}, err
	}
	rank, rankArgs := rankSQL(k)
	var after sqlParts
	if q.After != nil {
		var cur []struct {
			Kind    int    `gorm:"column:kind"`
			NameKey string `gorm:"column:name_key"`
			QRank   int    `gorm:"column:q_rank"`
		}
		c := p.clone()
		c.add("o.id = ?", *q.After)
		if err := objects(tx).Select("o.kind, o.name_key, "+rank+" AS q_rank", rankArgs...).Where(c.sql(), c.args...).
			Find(&cur).Error; err != nil {
			return Page{}, err
		}
		if len(cur) == 0 {
			return Page{}, ErrUnknownCursor
		}
		r, kc, nc, id := cur[0].QRank, cur[0].Kind, cur[0].NameKey, *q.After
		after.add("o.q_rank > ? OR (o.q_rank = ? AND (o.name_key > ? OR (o.name_key = ? AND "+
			"(o.kind > ? OR (o.kind = ? AND o.id > ?)))))", r, r, nc, nc, kc, kc, id)
	}
	// The window runs over the narrow columns only; the page's rows are read after the limit.
	inner := objects(tx).Select("o.id, o.kind, o.name_key, "+rank+" AS q_rank, COUNT(*) OVER () AS q_total", rankArgs...).
		Where(p.sql(), p.args...)
	limited := tx.Table("(?) o", inner)
	if len(after.parts) > 0 {
		limited = limited.Where(after.sql(), after.args...)
	}
	limited = limited.Order("o.q_rank, o.name_key, o.kind, o.id").Limit(q.Limit + 1)
	var rs []struct {
		Obj    objectRow `gorm:"embedded"`
		QTotal int64     `gorm:"column:q_total"`
	}
	if err := tx.Table("(?) x", limited).Joins("JOIN directory_objects o ON o.id = x.id").Select("o.*, x.q_total").
		Order("x.q_rank, x.name_key, x.kind, x.id").Find(&rs).Error; err != nil {
		return Page{}, err
	}
	page := Page{Items: []Item{}}
	if len(rs) == 0 {
		if q.After == nil {
			return page, nil
		}
		err := objects(tx).Where(p.sql(), p.args...).Count(&page.Total).Error
		return page, err
	}
	page.Total = rs[0].QTotal
	objs := make([]objectRow, len(rs))
	for i, r := range rs {
		objs[i] = r.Obj
	}
	fill(&page, objs, q.Limit)
	return page, nil
}

// fill puts rs, fetched with one row more than limit, into p's items and its next cursor.
func fill(p *Page, rs []objectRow, limit int) {
	if len(rs) > limit {
		rs = rs[:limit]
		next := rs[len(rs)-1].ID
		p.Next = &next
	}
	for _, r := range rs {
		p.Items = append(p.Items, Item{Record: r.record()})
	}
}

// Items returns the list records of the objects among ids that exist, by id, one read per 500
// ids. The reserved admin client is none of them.
func (s *Service) Items(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Item, error) {
	tx := s.db.WithContext(ctx)
	out := map[uuid.UUID]Item{}
	for chunk := range slices.Chunk(ids, idChunk) {
		page, err := find(tx, ObjectQuery{IDs: chunk, Allowed: Unrestricted(), Limit: len(chunk), noTotal: true}, s.now())
		if err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			out[it.ID] = it
		}
	}
	return out, nil
}

// MappingQuery selects rows of a relation (Decision 17): the memberships of Group or of User, or
// a client's principals. Q keeps rows whose related object matches it as the search matches and
// that Read (the caller's read condition, required with Q) allows; Expiring keeps memberships with
// an expiry; Kinds keeps principals of those kinds. Newest first; After is the cursor (a
// membership id, a principal id); Limit 0 counts only.
type MappingQuery struct {
	Group, User *uuid.UUID
	Q           string
	Read        *Condition
	Expiring    bool
	Kinds       []string
	After       *uuid.UUID
	Limit       int
}

// Rows is one page of a listing: Next is the id to pass as After for the following page, nil on
// the last; Total counts every match.
type Rows[T any] struct {
	Items []T
	Next  *uuid.UUID
	Total int64
}

// ClientPrincipalRow is one row of a client's principals, the principal's kind from its common row.
type ClientPrincipalRow struct {
	ClientID      uuid.UUID `gorm:"column:client_id"`
	PrincipalID   uuid.UUID `gorm:"column:principal_id"`
	PrincipalKind string    `gorm:"-"`
	Kind          int       `gorm:"column:kind"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

// related adds Q's join of the related object's common row (alias o, joined on col) and its
// conditions, and the kinds of that object.
func (q MappingQuery) related(f *gorm.DB, p *sqlParts, col string) (*gorm.DB, error) {
	k := db.Key(q.Q)
	if k != "" && q.Read == nil {
		return nil, errNoAccess
	}
	if k == "" && len(q.Kinds) == 0 {
		return f, nil
	}
	if len(q.Kinds) > 0 {
		ns, err := kindNumbers(q.Kinds)
		if err != nil {
			return nil, err
		}
		p.add("o.kind IN ?", ns)
	}
	if k != "" {
		sql, args := qCondition(k)
		p.add(sql, args...)
		if q.Read != unrestricted {
			p.add(q.Read.SQL, q.Read.Args...)
		}
	}
	return f.Joins("JOIN directory_objects o ON o.id = " + col), nil
}

// newestFirst pages base, filtered by p, newest first by (created, key) (Decision 17): the count,
// the cursor row under the same filter (ErrUnknownCursor when none), limit+1 rows from it. sel
// selects a row; at gives a row's created and key.
func newestFirst[T any](base *gorm.DB, p sqlParts, sel, created, key string, after *uuid.UUID, limit int,
	at func(T) (time.Time, uuid.UUID)) (Rows[T], error) {
	out := Rows[T]{Items: []T{}}
	if err := base.Session(&gorm.Session{}).Where(p.sql(), p.args...).Count(&out.Total).Error; err != nil {
		return out, err
	}
	if limit <= 0 || out.Total == 0 {
		return out, nil
	}
	if after != nil {
		var c []T
		cp := p.clone()
		cp.add(key+" = ?", *after)
		if err := base.Session(&gorm.Session{}).Select(sel).Where(cp.sql(), cp.args...).Find(&c).Error; err != nil {
			return out, err
		}
		if len(c) == 0 {
			return out, ErrUnknownCursor
		}
		t, id := at(c[0])
		p.add(created+" < ? OR ("+created+" = ? AND "+key+" < ?)", t, t, id)
	}
	var rs []T
	if err := base.Select(sel).Where(p.sql(), p.args...).Order(created + " DESC, " + key + " DESC").
		Limit(limit + 1).Find(&rs).Error; err != nil {
		return out, err
	}
	if len(rs) > limit {
		rs = rs[:limit]
		_, next := at(rs[len(rs)-1])
		out.Next = &next
	}
	out.Items = rs
	return out, nil
}

// MembershipRows returns a page of the current memberships of q.Group (members) or of q.User
// (memberships), newest first by (created_at, id).
func (s *Service) MembershipRows(ctx context.Context, q MappingQuery) (Rows[Membership], error) {
	var p sqlParts
	other := "m.group_id"
	switch {
	case q.Group != nil:
		p.add("m.group_id = ?", *q.Group)
		other = "m.member_user_id"
	case q.User != nil:
		p.add("m.member_user_id = ?", *q.User)
	default:
		return Rows[Membership]{}, errors.New("directory: MembershipRows without an anchor")
	}
	cur, curArgs := CurrentMembership("m", s.now())
	p.add(cur, curArgs...)
	if q.Expiring {
		p.add("m.expires_at IS NOT NULL")
	}
	base, err := q.related(s.db.WithContext(ctx).Table("memberships m"), &p, other)
	if err != nil {
		return Rows[Membership]{}, err
	}
	out, err := newestFirst(base, p, "m.*", "m.created_at", "m.id", q.After, q.Limit,
		func(m Membership) (time.Time, uuid.UUID) { return m.CreatedAt, m.ID })
	for i, m := range out.Items {
		out.Items[i].ExpiresAt, out.Items[i].CreatedAt, out.Items[i].UpdatedAt = utcPtr(m.ExpiresAt), db.UTC(m.CreatedAt), db.UTC(m.UpdatedAt)
	}
	return out, err
}

// ClientPrincipalRows returns a page of a client's principals, newest first by (created_at,
// principal_id).
func (s *Service) ClientPrincipalRows(ctx context.Context, clientID uuid.UUID, q MappingQuery) (Rows[ClientPrincipalRow], error) {
	var p sqlParts
	p.add("cp.client_id = ?", clientID)
	base, err := q.related(s.db.WithContext(ctx).Table("client_principals cp"), &p, "cp.principal_id")
	if err != nil {
		return Rows[ClientPrincipalRow]{}, err
	}
	if len(q.Kinds) == 0 && db.Key(q.Q) == "" {
		base = base.Joins("JOIN directory_objects o ON o.id = cp.principal_id") // for the kind
	}
	out, err := newestFirst(base, p, "cp.client_id, cp.principal_id, o.kind, cp.created_at", "cp.created_at",
		"cp.principal_id", q.After, q.Limit,
		func(r ClientPrincipalRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.PrincipalID })
	for i, r := range out.Items {
		out.Items[i].PrincipalKind, out.Items[i].CreatedAt = KindName(r.Kind), db.UTC(r.CreatedAt)
	}
	return out, err
}
