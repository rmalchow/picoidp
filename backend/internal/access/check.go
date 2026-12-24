package access

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// effectiveChunk bounds the ids of one Effective statement; maxParams the parameters of any.
const (
	effectiveChunk = 500
	maxParams      = 30000
)

// Can reports whether the user holds p on the object targetID: "o.id = X AND <cond>" (object-query
// design.md Decision 11). A user or object that does not exist gives false without error.
func (s *Service) Can(ctx context.Context, userID uuid.UUID, p Permission, targetID uuid.UUID) (bool, error) {
	g, err := s.Grants(ctx, userID)
	if err != nil {
		return false, err
	}
	return s.holds(s.db.WithContext(ctx), g.Condition(p, false), targetID)
}

// selfFields reports whether p sets only the self-service profile fields. A field added to
// UserPatch is not self-editable unless it is cleared here too.
func selfFields(p directory.UserPatch) bool {
	p.DisplayName, p.GivenName, p.FamilyName = nil, nil, nil
	return p == directory.UserPatch{}
}

// CanUpdateUser reports whether actor may apply p to the user userID: always when actor is that
// user and p sets only self-service fields, otherwise exactly when actor holds write on the user,
// and, to change another user's email, credentials on it as well, and, to change its username,
// admin on it (the user's own included). directory.System is never the user and holds nothing.
func (s *Service) CanUpdateUser(ctx context.Context, actor directory.Actor, userID uuid.UUID, p directory.UserPatch) (bool, error) {
	if actor.ID == uuid.Nil {
		return false, nil
	}
	if actor.ID == userID && selfFields(p) {
		return true, nil
	}
	g, err := s.Grants(ctx, actor.ID)
	if err != nil {
		return false, err
	}
	tx := s.db.WithContext(ctx)
	if p.Email != nil && actor.ID != userID {
		if ok, err := s.holds(tx, g.Condition(Credentials, false), userID); err != nil || !ok {
			return false, err
		}
	}
	if p.Username != nil {
		if ok, err := s.holds(tx, g.Condition(Admin, false), userID); err != nil || !ok {
			return false, err
		}
	}
	return s.holds(tx, g.Condition(Write, false), userID)
}

// CanChangeAvatar reports whether actor may set or remove the avatar of the user userID: always
// their own, otherwise exactly with write on the user.
func (s *Service) CanChangeAvatar(ctx context.Context, actor directory.Actor, userID uuid.UUID) (bool, error) {
	if actor.ID == uuid.Nil {
		return false, nil
	}
	if actor.ID == userID {
		return true, nil
	}
	return s.Can(ctx, actor.ID, Write, userID)
}

// Effective returns, per path, every permission the user holds on the object at that path (the
// path's last id), by the rule of Can: one statement per chunk of ids, the set as one column.
func (s *Service) Effective(ctx context.Context, userID uuid.UUID, paths []string) (map[string]Set, error) {
	out := make(map[string]Set, len(paths))
	byID := map[uuid.UUID][]string{}
	var ids []uuid.UUID
	for _, p := range paths {
		out[p] = 0
		pids, err := directory.PathIDs(p)
		if err != nil {
			return nil, err
		}
		id := pids[len(pids)-1]
		if _, ok := byID[id]; !ok {
			ids = append(ids, id)
		}
		byID[id] = append(byID[id], p)
	}
	if len(ids) == 0 {
		return out, nil
	}
	g, err := s.Grants(ctx, userID)
	if err != nil || len(g.entries) == 0 {
		return out, err
	}
	// The set as one integer: the sum of the bits of the permissions whose condition holds.
	var terms []string
	var args []any
	for _, p := range all {
		c := g.Condition(p, false)
		if c == directory.Unrestricted() {
			terms = append(terms, fmt.Sprint(bits[p]))
			continue
		}
		terms = append(terms, fmt.Sprintf("CASE WHEN (%s) THEN %d ELSE 0 END", c.SQL, bits[p]))
		args = append(args, c.Args...)
	}
	chunk := min(effectiveChunk, max(1, maxParams-len(args)))
	tx := s.db.WithContext(ctx)
	for part := range slices.Chunk(ids, chunk) {
		var rows []struct {
			ID  uuid.UUID `gorm:"column:id"`
			Set Set       `gorm:"column:p_set"`
		}
		if err := tx.Table("directory_objects o").Select("o.id, "+strings.Join(terms, " + ")+" AS p_set", args...).
			Where("o.id IN ? AND o.id <> ?", part, directory.AdminClientID).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			for _, path := range byID[r.ID] {
				out[path] = r.Set
			}
		}
	}
	return out, nil
}

// Entries returns the entries applying to targetID: those targeting it and the recursive ones
// targeting a folder above it, from the root down, then by permission. A lookup of known ids
// (Decision 11j): the ancestors are the folder segments of the object's path.
func (s *Service) Entries(ctx context.Context, targetID uuid.UUID) ([]Applied, error) {
	tx := s.db.WithContext(ctx)
	obj, err := directory.Locate(tx, targetID)
	if err != nil {
		return nil, err
	}
	return entriesOn(tx, obj)
}

func entriesOn(tx *gorm.DB, obj directory.Object) ([]Applied, error) {
	anc, err := directory.FolderIDs(obj.Path)
	if err != nil {
		return nil, err
	}
	cond, args := "e.target_id = ?", []any{obj.ID}
	if len(anc) > 0 {
		cond, args = "(e.target_id = ? OR (e.inherit = ? AND e.target_id IN ?))", []any{obj.ID, true, anc}
	}
	rows, err := readEntries(tx, cond, args...)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b Entry) int {
		if d := len(a.TargetPath) - len(b.TargetPath); d != 0 {
			return d
		}
		return slices.Index(all, a.Permission) - slices.Index(all, b.Permission)
	})
	out := make([]Applied, len(rows))
	for i, r := range rows {
		out[i] = Applied{Entry: r, Inherited: r.TargetID != obj.ID}
	}
	return out, nil
}
