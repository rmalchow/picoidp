package access

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// effectiveChunk bounds the paths sent in one Effective query.
const effectiveChunk = 500

// holds reports whether one of principals holds p on the object at path: through an entry on
// the path itself or a recursive one on an ancestor, and for read also through any entry on an
// object below it (read extends upwards, read-upwards design.md Decisions 2 and 3). With
// recursiveOnly, only recursive entries on the path or an ancestor count (held recursively,
// design.md Decision 7); upward read is never held recursively.
func holds(tx *gorm.DB, principals []uuid.UUID, p Permission, path string, recursiveOnly bool) (bool, error) {
	if len(principals) == 0 {
		return false, nil
	}
	q := tx.Model(&Entry{}).Where("principal_id IN ? AND permission IN ?", principals, implying(p))
	anc := directory.Ancestors(path)
	switch {
	case recursiveOnly:
		q = q.Where("inherit = ? AND target_path IN ?", true, append(anc, path))
	case p == Read && len(anc) == 0:
		q = q.Where("target_path LIKE ?", path+"%")
	case p == Read:
		// "starts with path" is the object itself or anything below it. Paths hold only lowercase
		// hex, '-' and '/', so the pattern needs no escaping, and a case-insensitive LIKE (SQLite)
		// matches nothing more; every path ends in '/', so /a/ never matches /ab/.
		q = q.Where("(target_path LIKE ? OR (inherit = ? AND target_path IN ?))", path+"%", true, anc)
	case len(anc) == 0:
		q = q.Where("target_path = ?", path)
	default:
		q = q.Where("(target_path = ? OR (inherit = ? AND target_path IN ?))", path, true, anc)
	}
	var n int64
	err := q.Limit(1).Count(&n).Error
	return n > 0, err
}

// Can reports whether the user holds p on the object targetID; read is also held on every folder
// above an object the user holds read on, no other permission is. A user or object that does not
// exist gives false without error.
func (s *Service) Can(ctx context.Context, userID uuid.UUID, p Permission, targetID uuid.UUID) (bool, error) {
	tx := s.db.WithContext(ctx)
	obj, err := directory.Locate(tx, targetID)
	if errors.Is(err, directory.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	principals, err := s.principals(ctx, userID)
	if err != nil {
		return false, err
	}
	return holds(tx, principals, p, obj.Path, false)
}

// selfFields reports whether p sets only the self-service profile fields. A field added to
// UserPatch is not self-editable unless it is cleared here too.
func selfFields(p directory.UserPatch) bool {
	p.DisplayName, p.GivenName, p.FamilyName = nil, nil, nil
	return p == directory.UserPatch{}
}

// CanUpdateUser reports whether actor may apply p to the user userID: always when actor is that
// user and p sets only self-service fields, otherwise exactly when actor holds write on the user,
// and, to change another user's email, credentials on it as well. directory.System is never the
// user and holds nothing.
func (s *Service) CanUpdateUser(ctx context.Context, actor directory.Actor, userID uuid.UUID, p directory.UserPatch) (bool, error) {
	if actor.ID == uuid.Nil {
		return false, nil
	}
	if actor.ID == userID && selfFields(p) {
		return true, nil
	}
	if p.Email != nil && actor.ID != userID {
		if ok, err := s.Can(ctx, actor.ID, Credentials, userID); err != nil || !ok {
			return false, err
		}
	}
	return s.Can(ctx, actor.ID, Write, userID)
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

// Effective returns, per path, every permission the user holds on the object at that path, by
// the rule of Can: read also on every folder above an object the user holds read on.
func (s *Service) Effective(ctx context.Context, userID uuid.UUID, paths []string) (map[string]Set, error) {
	out := make(map[string]Set, len(paths))
	for _, p := range paths {
		out[p] = 0
	}
	principals, err := s.principals(ctx, userID)
	if err != nil || len(principals) == 0 {
		return out, err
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
	// At each path: what any entry there gives, and what only recursive ones give.
	at, rec := map[string]Set{}, map[string]Set{}
	tx := s.db.WithContext(ctx)
	for chunk := range slices.Chunk(want, effectiveChunk) {
		var rows []Entry
		if err := tx.Select("target_path", "inherit", "permission").
			Where("principal_id IN ? AND target_path IN ?", principals, chunk).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			at[r.TargetPath] |= closure(r.Permission)
			if r.Inherit {
				rec[r.TargetPath] |= closure(r.Permission)
			}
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
		return out, nil
	}
	// Upward read: a path still unreadable is readable when it is a folder above the target of
	// any entry of the principals (every entry gives read). One query, only when needed.
	var targets []string
	if err := tx.Model(&Entry{}).Distinct("target_path").
		Where("principal_id IN ?", principals).Pluck("target_path", &targets).Error; err != nil {
		return nil, err
	}
	up := map[string]bool{}
	for _, t := range targets {
		for _, a := range directory.Ancestors(t) {
			up[a] = true
		}
	}
	for _, p := range lacking {
		if up[p] {
			out[p] |= closure(Read)
		}
	}
	return out, nil
}

// Entries returns the entries applying to targetID: those targeting it and the recursive ones
// targeting a folder above it, from the root down, then by permission.
func (s *Service) Entries(ctx context.Context, targetID uuid.UUID) ([]Applied, error) {
	tx := s.db.WithContext(ctx)
	obj, err := directory.Locate(tx, targetID)
	if err != nil {
		return nil, err
	}
	q := tx.Model(&Entry{})
	if anc := directory.Ancestors(obj.Path); len(anc) == 0 {
		q = q.Where("target_path = ?", obj.Path)
	} else {
		q = q.Where("(target_path = ? OR (inherit = ? AND target_path IN ?))", obj.Path, true, anc)
	}
	var rows []Entry
	if err := q.Find(&rows).Error; err != nil {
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
		out[i] = Applied{Entry: r, Inherited: r.TargetPath != obj.Path}
	}
	return out, nil
}
