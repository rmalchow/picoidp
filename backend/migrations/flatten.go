package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

// Go returns the Go migrations, which goose runs in one version sequence with the SQL files of
// FS (README.md, "Go migrations"). Version 10 flattens nested groups (openspec change
// flat-groups, design Decisions 2 to 4); 00011 then drops memberships.member_group_id.
//
// Frozen like an SQL file once shipped: own row structs, only Raw/Exec with explicit columns.
func Go(gdb *gorm.DB) []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(10, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
			// A session on goose's transaction, the way GORM's own Begin binds one: GORM's
			// placeholders and time binding per dialect.
			s := gdb.Session(&gorm.Session{NewDB: true, Context: ctx})
			s.Statement.ConnPool = tx
			return flatten(s, time.Now())
		}}, nil),
		goose.NewGoMigration(29, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
			s := gdb.Session(&gorm.Session{NewDB: true, Context: ctx})
			s.Statement.ConnPool = tx
			return openCodeWindows(s, time.Now())
		}}, nil),
	}
}

// The rows flatten reads, as the schema stood at version 9.
type (
	flatGroup struct {
		ID      uuid.UUID
		Name    string
		NameKey string
	}
	flatRow struct {
		ID            uuid.UUID
		GroupID       uuid.UUID
		MemberUserID  *uuid.UUID
		MemberGroupID *uuid.UUID
		ExpiresAt     *time.Time
		Note          string
	}
	flatUser struct {
		ID       uuid.UUID
		Username string
	}
	// flatLabel is the best path from the outer group found so far: its expiry (nil: never)
	// and the group it was reached from.
	flatLabel struct {
		exp  *time.Time
		pred uuid.UUID
	}
)

const (
	flatReason  = "groups no longer nest"
	flatNoteMax = 1024 // runes, as MariaDB's VARCHAR(1024) counts
)

// flatten makes every user that a nested group brought into a group a direct member of it,
// expiring at the latest of the per-path earliest expiries, renews an own row that grants less,
// deletes every group-in-group row, and audits all of it as the system.
func flatten(tx *gorm.DB, now time.Time) error {
	now = now.UTC().Truncate(time.Microsecond)
	var groups []flatGroup
	if err := tx.Raw(`SELECT id, name, name_key FROM user_groups`).Scan(&groups).Error; err != nil {
		return err
	}
	var rows []flatRow
	if err := tx.Raw(`SELECT id, group_id, member_user_id, member_group_id, expires_at, note FROM memberships`).Scan(&rows).Error; err != nil {
		return err
	}
	group := map[uuid.UUID]flatGroup{}
	for _, g := range groups {
		group[g.ID] = g
	}
	live := func(r flatRow) bool { return r.ExpiresAt == nil || r.ExpiresAt.After(now) }
	nested := map[uuid.UUID][]flatRow{} // outer group → its unexpired group members
	users := map[uuid.UUID][]flatRow{}  // group → its unexpired user members
	own := map[[2]uuid.UUID]flatRow{}   // (group, user) → the row, expired or not
	var nesting []flatRow               // every group-in-group row, expired included
	for _, r := range rows {
		switch {
		case r.MemberGroupID != nil:
			nesting = append(nesting, r)
			if live(r) {
				nested[r.GroupID] = append(nested[r.GroupID], r)
			}
		case r.MemberUserID != nil:
			own[[2]uuid.UUID{r.GroupID, *r.MemberUserID}] = r
			if live(r) {
				users[r.GroupID] = append(users[r.GroupID], r)
			}
		}
	}
	if len(nesting) == 0 {
		return nil
	}

	type found struct {
		outer, user uuid.UUID
		exp         *time.Time
		note        string
	}
	var results []found
	for _, o := range groups { // by id; sorted below
		if len(nested[o.ID]) == 0 {
			continue
		}
		// The outer group sorts before any other predecessor, so a group reached directly
		// keeps the shorter note on a tie.
		key := func(id uuid.UUID) string {
			if id == o.ID {
				return ""
			}
			return "\x01" + group[id].NameKey
		}
		labels := map[uuid.UUID]flatLabel{}
		// onChain reports whether h lies on the predecessor chain of g (g included).
		onChain := func(h, g uuid.UUID) bool {
			for id := g; id != o.ID; id = labels[id].pred {
				if id == h {
					return true
				}
			}
			return false
		}
		offer := func(h, from uuid.UUID, exp *time.Time) bool {
			if h == o.ID {
				return false
			}
			cur, ok := labels[h]
			switch {
			case !ok, later(exp, cur.exp):
			case sameTime(exp, cur.exp) && key(from) < key(cur.pred) && !onChain(h, from):
			default:
				return false
			}
			labels[h] = flatLabel{exp, from}
			return true
		}
		for _, r := range nested[o.ID] {
			offer(*r.MemberGroupID, o.ID, r.ExpiresAt)
		}
		// Labels only grow over a finite set, so this ends, stored cycles included.
		for changed := true; changed; {
			changed = false
			for g, l := range labels {
				for _, r := range nested[g] {
					if offer(*r.MemberGroupID, g, earliest(l.exp, r.ExpiresAt)) {
						changed = true
					}
				}
			}
		}
		// The users of the labelled groups, best path each, ties by the inner group's name_key.
		best := map[uuid.UUID]flatLabel{}
		for g, l := range labels {
			for _, r := range users[g] {
				u, exp := *r.MemberUserID, earliest(l.exp, r.ExpiresAt)
				cur, ok := best[u]
				if !ok || later(exp, cur.exp) || (sameTime(exp, cur.exp) && group[g].NameKey < group[cur.pred].NameKey) {
					best[u] = flatLabel{exp, g}
				}
			}
		}
		for u, b := range best {
			var chain []string
			for id := b.pred; id != o.ID; id = labels[id].pred {
				chain = append(chain, group[id].Name)
			}
			slices.Reverse(chain)
			note := "flattened from nested group " + chain[0]
			if len(chain) > 1 {
				note = "flattened from nested groups " + strings.Join(chain, " > ")
			}
			results = append(results, found{o.ID, u, b.exp, cutRunes(note, flatNoteMax)})
		}
	}

	// Usernames for the audit detail.
	ids := map[uuid.UUID]bool{}
	for _, f := range results {
		ids[f.user] = true
	}
	username := map[uuid.UUID]string{}
	if len(ids) > 0 {
		var us []flatUser
		if err := tx.Raw(`SELECT id, username FROM users WHERE id IN ?`, slices.Collect(maps.Keys(ids))).Scan(&us).Error; err != nil {
			return err
		}
		for _, u := range us {
			username[u.ID] = u.Username
		}
	}
	slices.SortFunc(results, func(a, b found) int {
		if c := strings.Compare(group[a.outer].NameKey, group[b.outer].NameKey); c != 0 {
			return c
		}
		return strings.Compare(username[a.user], username[b.user])
	})

	audit := func(action string, o, related uuid.UUID, detail map[string]any) error {
		d, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_events (id, occurred_at, actor_id, actor_name, action, target_id, target_kind, related_id, detail)
			VALUES (?, ?, NULL, 'system', ?, ?, 'group', ?, ?)`,
			uuid.Must(uuid.NewV7()), now, action, o, related, string(d)).Error
	}
	detail := func(o uuid.UUID, member map[string]any, exp *time.Time, note string) map[string]any {
		return map[string]any{
			"group":      map[string]any{"id": o, "name": group[o].Name},
			"member":     member,
			"expires_at": exp, "note": note,
			"reason": flatReason,
		}
	}
	for _, f := range results {
		member := map[string]any{"id": f.user, "kind": "user", "name": username[f.user]}
		exp := utcPtr(f.exp)
		prev, ok := own[[2]uuid.UUID{f.outer, f.user}]
		switch {
		case !ok:
			if err := tx.Exec(`INSERT INTO memberships (id, group_id, member_user_id, expires_at, note, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid.Must(uuid.NewV7()), f.outer, f.user, exp, f.note, now, now).Error; err != nil {
				return err
			}
			if err := audit("membership.add", f.outer, f.user, detail(f.outer, member, exp, f.note)); err != nil {
				return err
			}
		case live(prev) && !later(f.exp, prev.ExpiresAt):
			// Already grants at least as long.
		default:
			if err := tx.Exec(`UPDATE memberships SET expires_at = ?, note = ?, updated_at = ? WHERE id = ?`,
				exp, f.note, now, prev.ID).Error; err != nil {
				return err
			}
			d := detail(f.outer, member, exp, f.note)
			d["previous"] = map[string]any{"expires_at": utcPtr(prev.ExpiresAt), "note": prev.Note}
			if err := audit("membership.update", f.outer, f.user, d); err != nil {
				return err
			}
		}
	}

	slices.SortFunc(nesting, func(a, b flatRow) int {
		if c := strings.Compare(group[a.GroupID].NameKey, group[b.GroupID].NameKey); c != 0 {
			return c
		}
		return strings.Compare(group[*a.MemberGroupID].NameKey, group[*b.MemberGroupID].NameKey)
	})
	for _, r := range nesting {
		if err := tx.Exec(`DELETE FROM memberships WHERE id = ?`, r.ID).Error; err != nil {
			return err
		}
		inner := *r.MemberGroupID
		member := map[string]any{"id": inner, "kind": "group", "name": group[inner].Name}
		if err := audit("membership.remove", r.GroupID, inner, detail(r.GroupID, member, utcPtr(r.ExpiresAt), r.Note)); err != nil {
			return err
		}
	}
	return nil
}

// later reports whether a ends after b; nil is never and later than any time.
func later(a, b *time.Time) bool {
	switch {
	case a == nil:
		return b != nil
	case b == nil:
		return false
	}
	return a.After(*b)
}

func sameTime(a, b *time.Time) bool { return !later(a, b) && !later(b, a) }

// earliest returns the earlier of a and b; nil is never.
func earliest(a, b *time.Time) *time.Time {
	if later(a, b) {
		return b
	}
	return a
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC().Truncate(time.Microsecond)
	return &u
}

// cutRunes cuts s to at most n runes, never inside one.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
