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
