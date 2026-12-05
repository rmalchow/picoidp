package access

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Roots returns the targets of the entries of the user's principals that do not lie below the
// target of such an entry that is recursive: where browsing starts. Sorted by path.
func (s *Service) Roots(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	principals, err := s.principals(ctx, userID)
	if err != nil || len(principals) == 0 {
		return nil, err
	}
	var rows []Entry
	if err := s.db.WithContext(ctx).Select("target_id", "target_path", "inherit").
		Where("principal_id IN ?", principals).Find(&rows).Error; err != nil {
		return nil, err
	}
	var recursive []string
	for _, r := range rows {
		if r.Inherit {
			recursive = append(recursive, r.TargetPath)
		}
	}
	slices.SortFunc(rows, func(a, b Entry) int { return strings.Compare(a.TargetPath, b.TargetPath) })
	var out []uuid.UUID
	for _, r := range rows {
		below := slices.ContainsFunc(recursive, func(p string) bool { return r.TargetPath != p && strings.HasPrefix(r.TargetPath, p) })
		if !below && !slices.Contains(out, r.TargetID) {
			out = append(out, r.TargetID)
		}
	}
	return out, nil
}

// CanRecursively reports whether the user holds p on targetID through a recursive entry on it or
// an ancestor. A missing object gives false.
func (s *Service) CanRecursively(ctx context.Context, userID uuid.UUID, p Permission, targetID uuid.UUID) (bool, error) {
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
	return holds(tx, principals, p, obj.Path, true)
}

// CanMove reports whether the user may move objectID into the folder destID: admin on the
// object, held recursively for a folder, and create on the destination. A missing object or
// destination gives false.
func (s *Service) CanMove(ctx context.Context, userID, objectID, destID uuid.UUID) (bool, error) {
	tx := s.db.WithContext(ctx)
	obj, err := directory.Locate(tx, objectID)
	if errors.Is(err, directory.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	dest, err := directory.Locate(tx, destID)
	if errors.Is(err, directory.ErrNotFound) || (err == nil && dest.Kind != directory.KindFolder) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	principals, err := s.principals(ctx, userID)
	if err != nil {
		return false, err
	}
	if ok, err := holds(tx, principals, Admin, obj.Path, obj.Kind == directory.KindFolder); err != nil || !ok {
		return false, err
	}
	return holds(tx, principals, Create, dest.Path, false)
}

// EntriesFor returns the entries applying to targetID that come from the user's principals: why
// the user holds what they hold there.
func (s *Service) EntriesFor(ctx context.Context, userID, targetID uuid.UUID) ([]Applied, error) {
	all, err := s.Entries(ctx, targetID)
	if err != nil {
		return nil, err
	}
	principals, err := s.principals(ctx, userID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(a Applied) bool { return !slices.Contains(principals, a.PrincipalID) }), nil
}

// Entry returns one ACL entry; directory.ErrNotFound when there is none.
func (s *Service) Entry(ctx context.Context, id uuid.UUID) (Entry, error) {
	var e Entry
	err := s.db.WithContext(ctx).Where("id = ?", id).Take(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return e, directory.ErrNotFound
	}
	return e, err
}

// Reach returns where the user holds p, for filtering in SQL (admin-ux design.md Decision 5):
// the paths of the recursive entries of the user's principals whose permission implies p, the
// targets of the non-recursive ones, and for read the folders above the target of every entry
// (read extends upwards; no other permission does). The same rule as Can and Effective.
func (s *Service) Reach(ctx context.Context, userID uuid.UUID, p Permission) (directory.Reach, error) {
	var reach directory.Reach
	principals, err := s.principals(ctx, userID)
	if err != nil || len(principals) == 0 {
		return reach, err
	}
	var rows []Entry
	if err := s.db.WithContext(ctx).Select("target_id", "target_path", "inherit", "permission").
		Where("principal_id IN ?", principals).Find(&rows).Error; err != nil {
		return reach, err
	}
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
				return directory.Reach{}, err
			}
			for _, id := range ids[:len(ids)-1] {
				if !seenUp[id] {
					seenUp[id] = true
					reach.Up = append(reach.Up, id)
				}
			}
		}
	}
	return reach, nil
}

// StandsFor returns the principals other than objectID whose entries apply through it
// (admin-ux design.md Decision 11): for a user its groups at now and the folders above it and
// above each of those groups (its principal set without itself, uncached); for a group or folder
// the folders above it. directory.ErrNotFound for anything else.
func (s *Service) StandsFor(ctx context.Context, objectID uuid.UUID) ([]uuid.UUID, error) {
	tx := s.db.WithContext(ctx)
	obj, err := directory.Locate(tx, objectID)
	if err != nil {
		return nil, err
	}
	switch obj.Kind {
	case directory.KindUser:
		ids, err := expand(tx, objectID, s.now())
		return slices.DeleteFunc(ids, func(id uuid.UUID) bool { return id == objectID }), err
	case directory.KindGroup, directory.KindFolder:
		ids, err := directory.PathIDs(obj.Path)
		if err != nil {
			return nil, err
		}
		return ids[:len(ids)-1], nil
	}
	return nil, directory.ErrNotFound
}

// EntriesOf returns the entries naming any of principalIDs, by target path, then permission.
func (s *Service) EntriesOf(ctx context.Context, principalIDs []uuid.UUID) ([]Entry, error) {
	var rows []Entry
	if len(principalIDs) == 0 {
		return rows, nil
	}
	if err := s.db.WithContext(ctx).Where("principal_id IN ?", principalIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b Entry) int {
		if c := strings.Compare(a.TargetPath, b.TargetPath); c != 0 {
			return c
		}
		if c := slices.Index(all, a.Permission) - slices.Index(all, b.Permission); c != 0 {
			return c
		}
		return strings.Compare(a.PrincipalID.String(), b.PrincipalID.String())
	})
	return rows, nil
}
