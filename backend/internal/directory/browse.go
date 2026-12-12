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

// AuditQuery selects audit events: Object's (all when nil), strictly older than the event Before,
// occurred at or after Since and before Until (each when set), at most Limit.
type AuditQuery struct {
	Object, Before *uuid.UUID
	Since, Until   *time.Time
	Limit          int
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
