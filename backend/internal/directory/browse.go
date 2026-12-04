package directory

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Item is an object with its row: a Folder, User, Group or Client.
type Item struct {
	Object
	Row any
}

// Locate finds any object by id; ErrNotFound if it is none (the reserved admin client included).
func (s *Service) Locate(ctx context.Context, id uuid.UUID) (Object, error) {
	return Locate(s.db.WithContext(ctx), id)
}

// Item returns one object with its row.
func (s *Service) Item(ctx context.Context, id uuid.UUID) (Item, error) {
	tx := s.db.WithContext(ctx)
	o, err := Locate(tx, id)
	if err != nil {
		return Item{}, err
	}
	var row any
	switch o.Kind {
	case KindFolder:
		var f Folder
		err = take(tx, &f, id)
		row = f
	case KindUser:
		var u User
		err = take(tx, &u, id)
		row = u
	case KindGroup:
		var g Group
		err = take(tx, &g, id)
		row = g
	default:
		var c Client
		err = takeClient(tx, &c, id)
		row = c
	}
	return Item{Object: o, Row: row}, err
}

// List returns what the folder holds: its folders, users, groups and clients, each kind by its
// key. ErrNotFound when the folder does not exist.
func (s *Service) List(ctx context.Context, folderID uuid.UUID) ([]Item, error) {
	tx := s.db.WithContext(ctx)
	var f Folder
	if err := take(tx, &f, folderID); err != nil {
		return nil, err
	}
	var (
		fs []Folder
		us []User
		gs []Group
		cs []Client
	)
	if err := tx.Where("parent_id = ?", folderID).Order("name_key").Find(&fs).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("folder_id = ?", folderID).Order("username_key").Find(&us).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("folder_id = ?", folderID).Order("name_key").Find(&gs).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("folder_id = ? AND id <> ?", folderID, AdminClientID).Order("slug").Find(&cs).Error; err != nil {
		return nil, err
	}
	paths := map[uuid.UUID]string{folderID: f.Path}
	return items(fs, us, gs, cs, paths), nil
}

// items puts rows into one list, folders first; paths has the path of every leaf's folder.
func items(fs []Folder, us []User, gs []Group, cs []Client, paths map[uuid.UUID]string) []Item {
	out := make([]Item, 0, len(fs)+len(us)+len(gs)+len(cs))
	for _, f := range fs {
		out = append(out, Item{Object{ID: f.ID, Kind: KindFolder, Name: f.Name, Path: f.Path}, f})
	}
	for _, u := range us {
		out = append(out, Item{Object{ID: u.ID, Kind: KindUser, Name: u.Username, Path: LeafPath(paths[u.FolderID], u.ID)}, u})
	}
	for _, g := range gs {
		out = append(out, Item{Object{ID: g.ID, Kind: KindGroup, Name: g.Name, Path: LeafPath(paths[g.FolderID], g.ID)}, g})
	}
	for _, c := range cs {
		out = append(out, Item{Object{ID: c.ID, Kind: KindClient, Name: c.Slug, Path: LeafPath(paths[c.FolderID], c.ID)}, c})
	}
	return out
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
