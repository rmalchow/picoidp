package access

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// mayWrite reports whether principals hold acl and p on the object at path, recursively when
// recursive is set.
func mayWrite(tx *gorm.DB, principals []uuid.UUID, p Permission, path string, recursive bool) (bool, error) {
	for _, q := range []Permission{ACL, p} {
		if ok, err := holds(tx, principals, q, path, recursive); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// Grant gives principalID permission p on targetID, recursively when inherit is set (folders
// only). The actor needs acl and p on the target, held recursively when the entry is or was
// recursive, and read on the principal. A missing target or principal is ErrForbidden, like one
// the actor may not use. Granting an existing entry again changes only its inherit flag.
func (s *Service) Grant(ctx context.Context, actor directory.Actor, targetID, principalID uuid.UUID, p Permission, inherit bool) (Entry, error) {
	var e Entry
	if !p.Valid() {
		return e, &directory.InvalidError{Field: "permission", Reason: "unknown permission"}
	}
	if actor.ID == uuid.Nil {
		return e, ErrForbidden
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := directory.LockTree(tx); err != nil {
			return err
		}
		principals, err := expand(tx, actor.ID, s.now())
		if err != nil {
			return err
		}
		target, err := directory.Locate(tx, targetID)
		if errors.Is(err, directory.ErrNotFound) {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		if ok, err := mayWrite(tx, principals, p, target.Path, false); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		if inherit && target.Kind != directory.KindFolder {
			return &directory.InvalidError{Field: "inherit", Reason: "only a folder can be granted recursively"}
		}
		principal, err := directory.Locate(tx, principalID)
		if errors.Is(err, directory.ErrNotFound) {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		if principal.Kind != directory.KindUser && principal.Kind != directory.KindGroup && principal.Kind != directory.KindFolder {
			return &directory.InvalidError{Field: "principal", Reason: "must be a user, a group or a folder"}
		}
		if ok, err := holds(tx, principals, Read, principal.Path, false); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		existing, found, err := find(tx, targetID, principalID, p)
		if err != nil {
			return err
		}
		if inherit || (found && existing.Inherit) {
			if ok, err := mayWrite(tx, principals, p, target.Path, true); err != nil {
				return err
			} else if !ok {
				return ErrForbidden
			}
		}
		e, err = s.put(tx, actor, target, principal, p, inherit)
		return err
	})
	return e, err
}

// Revoke deletes the entry entryID. The actor needs acl and the entry's permission on its target,
// held recursively for a recursive entry. An unknown entry is directory.ErrNotFound.
func (s *Service) Revoke(ctx context.Context, actor directory.Actor, entryID uuid.UUID) error {
	if actor.ID == uuid.Nil {
		return ErrForbidden
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := directory.LockTree(tx); err != nil {
			return err
		}
		var e Entry
		if err := tx.Where("id = ?", entryID).Take(&e).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return directory.ErrNotFound
		} else if err != nil {
			return err
		}
		principals, err := expand(tx, actor.ID, s.now())
		if err != nil {
			return err
		}
		if ok, err := mayWrite(tx, principals, e.Permission, e.TargetPath, e.Inherit); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		if err := tx.Delete(&Entry{}, "id = ?", e.ID).Error; err != nil {
			return err
		}
		target, principal := named(tx, e.TargetID), named(tx, e.PrincipalID)
		principal.Kind = e.PrincipalKind
		return s.dir.Record(tx, actor, "acl.revoke", e.TargetID, target.Kind, &e.PrincipalID,
			detail(e, target, principal, e.Inherit))
	})
}

// find reads the entry of a (target, principal, permission) triple.
func find(tx *gorm.DB, targetID, principalID uuid.UUID, p Permission) (Entry, bool, error) {
	var e Entry
	err := tx.Where("target_id = ? AND principal_id = ? AND permission = ?", targetID, principalID, p).Take(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return e, false, nil
	}
	return e, err == nil, err
}

// named locates an object for an audit detail; a missing one keeps only its id.
func named(tx *gorm.DB, id uuid.UUID) directory.Object {
	o, err := directory.Locate(tx, id)
	if err != nil {
		return directory.Object{ID: id}
	}
	return o
}

func detail(e Entry, target, principal directory.Object, inherit any) map[string]any {
	return map[string]any{
		"entry": e.ID, "permission": e.Permission, "inherit": inherit,
		"principal": map[string]any{"id": principal.ID, "kind": principal.Kind, "name": principal.Name},
		"target":    map[string]any{"id": target.ID, "name": target.Name},
	}
}

// put is the insert-or-update of an entry, done as read-then-write under the tree lock: a new
// triple is inserted, an existing one with the other inherit flag updated, an identical one left
// alone without an event.
func (s *Service) put(tx *gorm.DB, actor directory.Actor, target, principal directory.Object, p Permission, inherit bool) (Entry, error) {
	e, found, err := find(tx, target.ID, principal.ID, p)
	if err != nil {
		return e, err
	}
	now := s.ts()
	var inh any = inherit
	switch {
	case found && e.Inherit == inherit:
		return e, nil
	case found:
		inh = [2]bool{e.Inherit, inherit}
		e.Inherit, e.UpdatedAt = inherit, now
		if err := tx.Model(&Entry{}).Where("id = ?", e.ID).
			Updates(map[string]any{"inherit": inherit, "updated_at": now}).Error; err != nil {
			return e, err
		}
	default:
		e = Entry{
			ID: uuid.Must(uuid.NewV7()), TargetID: target.ID, TargetPath: target.Path, Inherit: inherit,
			PrincipalID: principal.ID, PrincipalKind: principal.Kind, Permission: p, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&e).Error; err != nil {
			return e, err
		}
	}
	return e, s.dir.Record(tx, actor, "acl.grant", target.ID, target.Kind, &principal.ID, detail(e, target, principal, inh))
}

// moved is directory's ACL.Moved hook: entries targeting the moved object or anything below it
// get the new path prefix.
func (s *Service) moved(tx *gorm.DB, oldPath, newPath string) error {
	var rows []Entry
	if err := tx.Select("id", "target_path").Where("target_path LIKE ?", oldPath+"%").Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if err := tx.Model(&Entry{}).Where("id = ?", r.ID).
			Update("target_path", newPath+r.TargetPath[len(oldPath):]).Error; err != nil {
			return err
		}
	}
	return nil
}

// deleted is directory's ACL.Deleted hook: the entries naming id as target or principal go.
func (s *Service) deleted(tx *gorm.DB, id uuid.UUID) (int64, error) {
	res := tx.Where("target_id = ? OR principal_id = ?", id, id).Delete(&Entry{})
	return res.RowsAffected, res.Error
}

// GrantAsSystem gives principalID permission p on targetID as directory.System, without the
// granting rule: for trusted setup code (the bootstrap, the dev seed), never for a request. Like
// Grant it is an insert-or-update that records nothing for an identical entry.
func (s *Service) GrantAsSystem(ctx context.Context, targetID, principalID uuid.UUID, p Permission, inherit bool) (Entry, error) {
	var e Entry
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := directory.LockTree(tx); err != nil {
			return err
		}
		var err error
		e, err = s.grantAsSystem(tx, targetID, principalID, p, inherit)
		return err
	})
	return e, err
}

// grantAsSystem is GrantAsSystem inside tx, which holds the tree lock.
func (s *Service) grantAsSystem(tx *gorm.DB, targetID, principalID uuid.UUID, p Permission, inherit bool) (Entry, error) {
	if !p.Valid() {
		return Entry{}, &directory.InvalidError{Field: "permission", Reason: "unknown permission"}
	}
	target, err := directory.Locate(tx, targetID)
	if err != nil {
		return Entry{}, err
	}
	if inherit && target.Kind != directory.KindFolder {
		return Entry{}, &directory.InvalidError{Field: "inherit", Reason: "only a folder can be granted recursively"}
	}
	principal, err := directory.Locate(tx, principalID)
	if err != nil {
		return Entry{}, err
	}
	if principal.Kind != directory.KindUser && principal.Kind != directory.KindGroup && principal.Kind != directory.KindFolder {
		return Entry{}, &directory.InvalidError{Field: "principal", Reason: "must be a user, a group or a folder"}
	}
	return s.put(tx, directory.System, target, principal, p, inherit)
}

// bootstrapped is directory's ACL.Bootstrapped hook: the admins group gets admin on the root,
// recursively, recorded as the system. The bootstrap holds the tree lock.
func (s *Service) bootstrapped(tx *gorm.DB, groupID uuid.UUID) error {
	_, err := s.grantAsSystem(tx, directory.RootID, groupID, Admin, true)
	return err
}
