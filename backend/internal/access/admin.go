package access

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Roots returns the targets of the entries of the user's principals that do not lie below the
// target of such an entry that is recursive: where browsing starts. Sorted by path. The read a
// member holds on its groups is no entry and makes no root (member-reads-group design.md Decision 4).
func (s *Service) Roots(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	g, err := s.Grants(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows := slices.DeleteFunc(slices.Clone(g.entries), func(r grant) bool { return r.member })
	var recursive []string
	for _, r := range rows {
		if r.inherit {
			recursive = append(recursive, r.path)
		}
	}
	slices.SortFunc(rows, func(a, b grant) int { return strings.Compare(a.path, b.path) })
	var out []uuid.UUID
	for _, r := range rows {
		below := slices.ContainsFunc(recursive, func(p string) bool { return r.path != p && strings.HasPrefix(r.path, p) })
		if !below && !slices.Contains(out, r.target) {
			out = append(out, r.target)
		}
	}
	return out, nil
}

// CanRecursively reports whether the user holds p on targetID through a recursive entry on it or
// an ancestor. A missing object gives false.
func (s *Service) CanRecursively(ctx context.Context, userID uuid.UUID, p Permission, targetID uuid.UUID) (bool, error) {
	g, err := s.Grants(ctx, userID)
	if err != nil {
		return false, err
	}
	return s.holds(s.db.WithContext(ctx), g.Condition(p, true), targetID)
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
	g, err := s.Grants(ctx, userID)
	if err != nil {
		return false, err
	}
	if ok, err := s.holds(tx, g.Condition(Admin, obj.Kind == directory.KindFolder), objectID); err != nil || !ok {
		return false, err
	}
	return s.holds(tx, g.Condition(Create, false), destID)
}

// EntriesFor returns the entries applying to targetID that come from the user's principals: why
// the user holds what they hold there.
func (s *Service) EntriesFor(ctx context.Context, userID, targetID uuid.UUID) ([]Applied, error) {
	all, err := s.Entries(ctx, targetID)
	if err != nil {
		return nil, err
	}
	set, err := s.principals(ctx, userID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(a Applied) bool { return !slices.Contains(set.ids, a.PrincipalID) }), nil
}

// ReadsAsMember reports whether the user holds read on objectID as a current member of that group
// (member-reads-group): from the same cached principal set as every decision, so it agrees with Can.
func (s *Service) ReadsAsMember(ctx context.Context, userID, objectID uuid.UUID) (bool, error) {
	set, err := s.principals(ctx, userID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(set.groups, func(m memberOf) bool { return m.id == objectID }), nil
}

// Entry returns one ACL entry; directory.ErrNotFound when there is none.
func (s *Service) Entry(ctx context.Context, id uuid.UUID) (Entry, error) {
	es, err := readEntries(s.db.WithContext(ctx), "e.id = ?", id)
	if err != nil {
		return Entry{}, err
	}
	if len(es) == 0 {
		return Entry{}, directory.ErrNotFound
	}
	return es[0], nil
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
		set, err := expand(tx, objectID, s.now())
		return slices.DeleteFunc(set.ids, func(id uuid.UUID) bool { return id == objectID }), err
	case directory.KindGroup, directory.KindFolder:
		return directory.FolderIDs(obj.Path)
	}
	return nil, directory.ErrNotFound
}

// EntriesOf returns the entries naming any of principalIDs, by target path, then permission.
func (s *Service) EntriesOf(ctx context.Context, principalIDs []uuid.UUID) ([]Entry, error) {
	if len(principalIDs) == 0 {
		return []Entry{}, nil
	}
	rows, err := readEntries(s.db.WithContext(ctx), "e.principal_id IN ?", principalIDs)
	if err != nil {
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
