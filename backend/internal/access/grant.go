package access

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// mayWrite reports whether g holds acl and p on targetID, recursively when recursive is set: two
// conditions AND-ed in one statement.
func (s *Service) mayWrite(tx *gorm.DB, g Grants, p Permission, targetID uuid.UUID, recursive bool) (bool, error) {
	return s.holds(tx, and(g.Condition(ACL, recursive), g.Condition(p, recursive)), targetID)
}

// txGrants reads the actor's grants inside tx, the principal set uncached: the granting rule
// decides on what its own transaction sees.
func (s *Service) txGrants(tx *gorm.DB, userID uuid.UUID) (Grants, error) {
	principals, err := expand(tx, userID, s.now())
	if err != nil {
		return Grants{}, err
	}
	return readGrants(tx, principals)
}

// Grant gives principalID permission p on targetID, recursively when inherit is set (folders
// only). The actor needs acl and p on the target, held recursively when the entry is or was
// recursive, and read on the principal. A missing target or principal is ErrForbidden, like one
// the actor may not use. Granting an existing entry again changes only its inherit flag.
func (s *Service) Grant(ctx context.Context, actor directory.Actor, targetID, principalID uuid.UUID, p Permission, inherit bool) (Entry, error) {
	var e Entry
	if _, err := Parse(string(p)); err != nil {
		return e, err
	}
	if actor.ID == uuid.Nil {
		return e, ErrForbidden
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := directory.LockTree(tx); err != nil {
			return err
		}
		g, err := s.txGrants(tx, actor.ID)
		if err != nil {
			return err
		}
		// 403 before 422, so that the kind of a target the actor may not use is not revealed; a
		// missing target is not held.
		if ok, err := s.mayWrite(tx, g, p, targetID, false); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		target, principal, err := entryObjects(tx, targetID, principalID, inherit)
		if errors.Is(err, directory.ErrNotFound) {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		if ok, err := s.holds(tx, g.Condition(Read, false), principalID); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		existing, found, err := find(tx, targetID, principalID, p)
		if err != nil {
			return err
		}
		if inherit || (found && existing.Inherit) {
			if ok, err := s.mayWrite(tx, g, p, targetID, true); err != nil {
				return err
			} else if !ok {
				return ErrForbidden
			}
		}
		e, err = s.put(tx, actor, target, principal, p, inherit, existing, found)
		return err
	})
	return e, err
}

// entryObjects locates an entry's target and principal and applies the shape rules of an entry:
// inherit only on a folder; a user, a group or a folder as principal.
func entryObjects(tx *gorm.DB, targetID, principalID uuid.UUID, inherit bool) (target, principal directory.Object, err error) {
	if target, err = directory.Locate(tx, targetID); err != nil {
		return
	}
	if inherit && target.Kind != directory.KindFolder {
		err = &directory.InvalidError{Field: "inherit", Code: "recursive_folder", Reason: "only a folder can be granted recursively"}
		return
	}
	if principal, err = directory.Locate(tx, principalID); err != nil {
		return
	}
	if principal.Kind == directory.KindClient {
		err = &directory.InvalidError{Field: "principal", Code: "principal_kind", Reason: "must be a user, a group or a folder"}
	}
	return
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
		es, err := readEntries(tx, "e.id = ?", entryID)
		if err != nil {
			return err
		}
		if len(es) == 0 {
			return directory.ErrNotFound
		}
		e := es[0]
		g, err := s.txGrants(tx, actor.ID)
		if err != nil {
			return err
		}
		if ok, err := s.mayWrite(tx, g, e.Permission, e.TargetID, e.Inherit); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		if err := tx.Delete(&Entry{}, "id = ?", e.ID).Error; err != nil {
			return err
		}
		target, principal := named(tx, e.TargetID), named(tx, e.PrincipalID)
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

// put is the insert-or-update of an entry, done as read-then-write under the tree lock (e and
// found: the triple's entry as find read it): a new triple is inserted, an existing one with the
// other inherit flag updated, an identical one left alone without an event.
func (s *Service) put(tx *gorm.DB, actor directory.Actor, target, principal directory.Object, p Permission, inherit bool, e Entry, found bool) (Entry, error) {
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
			ID: uuid.Must(uuid.NewV7()), TargetID: target.ID, Inherit: inherit,
			PrincipalID: principal.ID, Permission: p, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&e).Error; err != nil {
			return e, err
		}
		e.TargetPath, e.PrincipalKind = target.Path, principal.Kind
	}
	return e, s.dir.Record(tx, actor, "acl.grant", target.ID, target.Kind, &principal.ID, detail(e, target, principal, inh))
}

// deleting is directory's ACL.Deleting hook: the number of entries naming id as target or
// principal, which the delete then cascades (object-query design.md Decision 5).
func (s *Service) deleting(tx *gorm.DB, id uuid.UUID) (int64, error) {
	var n int64
	err := tx.Model(&Entry{}).Where("target_id = ? OR principal_id = ?", id, id).Count(&n).Error
	return n, err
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
	if _, err := Parse(string(p)); err != nil {
		return Entry{}, err
	}
	target, principal, err := entryObjects(tx, targetID, principalID, inherit)
	if err != nil {
		return Entry{}, err
	}
	e, found, err := find(tx, targetID, principalID, p)
	if err != nil {
		return e, err
	}
	return s.put(tx, directory.System, target, principal, p, inherit, e, found)
}

// bootstrapped is directory's ACL.Bootstrapped hook: the admins group gets admin on the root,
// recursively, recorded as the system. The bootstrap holds the tree lock.
func (s *Service) bootstrapped(tx *gorm.DB, groupID uuid.UUID) error {
	_, err := s.grantAsSystem(tx, directory.RootID, groupID, Admin, true)
	return err
}
