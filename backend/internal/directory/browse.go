package directory

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Locate finds any object by id; ErrNotFound if it is none (the reserved admin client included).
func (s *Service) Locate(ctx context.Context, id uuid.UUID) (Object, error) {
	return Locate(s.db.WithContext(ctx), id)
}

// Paths returns the paths of the objects ids names, by id, in one read per 500 ids; an id naming no
// object, and the admin client (as Locate), is left out.
func (s *Service) Paths(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	tx := s.db.WithContext(ctx)
	for chunk := range slices.Chunk(ids, idChunk) {
		var rows []objectRow
		if err := tx.Select("id", "path").Where("id IN ?", chunk).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ID != AdminClientID {
				out[r.ID] = r.Path
			}
		}
	}
	return out, nil
}

// Item returns one object: its list record and, for a user or client, its assembled object, the
// common row and its kind row.
func (s *Service) Item(ctx context.Context, id uuid.UUID) (Item, error) {
	tx := s.db.WithContext(ctx)
	if id == AdminClientID {
		return Item{}, ErrNotFound
	}
	var r objectRow
	if err := tx.Where("id = ?", id).Take(&r).Error; err != nil {
		return Item{}, mapErr(err, ErrNotFound)
	}
	it := Item{Record: r.record()}
	var err error
	switch r.Kind {
	case KindUserN:
		var k userRow
		err = tx.Where("id = ?", id).Take(&k).Error
		it.User = ptr(r.user(k))
	case KindClientN:
		var k clientRow
		err = tx.Where("id = ?", id).Take(&k).Error
		it.Client = ptr(r.client(k))
	}
	return it, mapErr(err, ErrNotFound)
}

// ErrUnknownEvent is an audit cursor that names no event.
var ErrUnknownEvent = errors.New("unknown event")

// AuditActions is every action an audit event is recorded with: the enum the audit listing's action
// filter accepts and the admin app offers. A new recorded action is added here; audit_test.go checks
// the list against the calls that record events.
var AuditActions = []string{
	"acl.grant", "acl.revoke",
	"client.create", "client.delete", "client.move", "client.principals", "client.secret.rotate", "client.update",
	"consent.grant", "consent.revoke",
	"device.approve",
	"directory.bootstrap",
	"folder.create", "folder.delete", "folder.move", "folder.update",
	"group.create", "group.delete", "group.move", "group.update",
	"membership.add", "membership.expire", "membership.remove", "membership.request",
	"membership.request.approve", "membership.request.decline", "membership.request.withdraw", "membership.update",
	"policy.update",
	"remember.create", "remember.forget", "remember.mismatch", "remember.resume",
	"signin.code.send", "signin.failure", "signin.success", "signin.throttled",
	"theme.update",
	"user.approve", "user.avatar.remove", "user.avatar.set", "user.create", "user.delete",
	"user.device_sign_ins.revoke", "user.email.verified",
	"user.mfa.passkey.add", "user.mfa.passkey.remove", "user.mfa.passkey.rename", "user.mfa.recovery.issue",
	"user.mfa.totp.add", "user.mfa.totp.remove",
	"user.move", "user.password.remove", "user.password.reset.request", "user.password.set",
	"user.sign_in.revoke", "user.signin.mail", "user.update",
}

// ValidAuditAction reports whether action is one of AuditActions.
func ValidAuditAction(action string) bool { return slices.Contains(AuditActions, action) }

// AuditQuery selects audit events: Object's (all when nil), by Actor (all when nil) and Action (all
// when empty), strictly older than the event Before, occurred at or after Since and before Until
// (each when set), at most Limit.
type AuditQuery struct {
	Object, Actor, Before *uuid.UUID
	Action                string
	Since, Until          *time.Time
	Limit                 int
}

// Audit returns the events q selects, newest first by (occurred_at, id): those targeting or related
// to q.Object; ErrUnknownEvent if q.Before names none.
func (s *Service) Audit(ctx context.Context, aq AuditQuery) ([]AuditEvent, error) {
	objectID, before, limit := aq.Object, aq.Before, aq.Limit
	tx := s.db.WithContext(ctx)
	q := tx.Model(&AuditEvent{})
	if objectID != nil {
		q = q.Where("(target_id = ? OR related_id = ?)", *objectID, *objectID)
	}
	if aq.Actor != nil {
		q = q.Where("actor_id = ?", *aq.Actor)
	}
	if aq.Action != "" {
		q = q.Where("action = ?", aq.Action)
	}
	if aq.Since != nil {
		q = q.Where("occurred_at >= ?", aq.Since.UTC())
	}
	if aq.Until != nil {
		q = q.Where("occurred_at < ?", aq.Until.UTC())
	}
	if before != nil {
		var b AuditEvent
		if err := tx.Where("id = ?", *before).Take(&b).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUnknownEvent
		} else if err != nil {
			return nil, err
		}
		q = q.Where("(occurred_at < ? OR (occurred_at = ? AND id < ?))", b.OccurredAt, b.OccurredAt, b.ID)
	}
	var out []AuditEvent
	err := q.Order("occurred_at DESC, id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// AvatarDigests returns the avatar digest of each of the users that has one.
func (s *Service) AvatarDigests(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []Avatar
	if err := s.db.WithContext(ctx).Select("user_id", "digest").Where("user_id IN ?", userIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, a := range rows {
		out[a.UserID] = a.Digest
	}
	return out, nil
}
