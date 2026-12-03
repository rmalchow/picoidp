package directory

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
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

// likePattern is a substring LIKE pattern for the folded q, with '!' as the escape character.
func likePattern(q string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return "%" + r.Replace(db.Key(q)) + "%"
}

// Search finds folders by name, users by username or email, groups by name and clients by client
// id containing q, compared through db.Key; at most perKind of each kind, by key.
func (s *Service) Search(ctx context.Context, q string, perKind int) ([]Item, error) {
	tx := s.db.WithContext(ctx)
	p := likePattern(q)
	var (
		fs []Folder
		us []User
		gs []Group
		cs []Client
	)
	if err := tx.Where("name_key LIKE ? ESCAPE '!'", p).Order("name_key").Limit(perKind).Find(&fs).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("username_key LIKE ? ESCAPE '!' OR email_key LIKE ? ESCAPE '!'", p, p).Order("username_key").Limit(perKind).Find(&us).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("name_key LIKE ? ESCAPE '!'", p).Order("name_key").Limit(perKind).Find(&gs).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("slug LIKE ? ESCAPE '!' AND id <> ?", p, AdminClientID).Order("slug").Limit(perKind).Find(&cs).Error; err != nil {
		return nil, err
	}
	var folderIDs []uuid.UUID
	for _, u := range us {
		folderIDs = append(folderIDs, u.FolderID)
	}
	for _, g := range gs {
		folderIDs = append(folderIDs, g.FolderID)
	}
	for _, c := range cs {
		folderIDs = append(folderIDs, c.FolderID)
	}
	paths := map[uuid.UUID]string{}
	if len(folderIDs) > 0 {
		var parents []Folder
		if err := tx.Select("id", "path").Where("id IN ?", folderIDs).Find(&parents).Error; err != nil {
			return nil, err
		}
		for _, f := range parents {
			paths[f.ID] = f.Path
		}
	}
	return items(fs, us, gs, cs, paths), nil
}

// DirectMembership is one membership row with both sides named.
type DirectMembership struct {
	GroupID    uuid.UUID
	GroupName  string
	MemberID   uuid.UUID
	MemberKind string
	MemberName string
	ExpiresAt  *time.Time
	Note       string
}

// Memberships returns the direct, unexpired members of a group with their expiry and note,
// users by username, then groups by name.
func (s *Service) Memberships(ctx context.Context, groupID uuid.UUID) ([]DirectMembership, error) {
	tx := s.db.WithContext(ctx)
	var g Group
	if err := take(tx, &g, groupID); err != nil {
		return nil, err
	}
	var rows []Membership
	if err := notExpired(tx, s.now()).Where("group_id = ?", groupID).Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]Membership{}
	var userIDs, groupIDs []uuid.UUID
	for _, r := range rows {
		byID[r.MemberID()] = r
		if r.MemberUserID != nil {
			userIDs = append(userIDs, *r.MemberUserID)
		} else {
			groupIDs = append(groupIDs, *r.MemberGroupID)
		}
	}
	out := []DirectMembership{}
	if len(userIDs) > 0 {
		var us []User
		if err := tx.Where("id IN ?", userIDs).Order("username_key").Find(&us).Error; err != nil {
			return nil, err
		}
		for _, u := range us {
			r := byID[u.ID]
			out = append(out, DirectMembership{g.ID, g.Name, u.ID, KindUser, u.Username, r.ExpiresAt, r.Note})
		}
	}
	gs, err := groupsByID(tx, groupIDs)
	if err != nil {
		return nil, err
	}
	for _, m := range gs {
		r := byID[m.ID]
		out = append(out, DirectMembership{g.ID, g.Name, m.ID, KindGroup, m.Name, r.ExpiresAt, r.Note})
	}
	return out, nil
}

// MembershipsOf returns the direct, unexpired memberships of a user or group, by group name.
func (s *Service) MembershipsOf(ctx context.Context, memberID uuid.UUID) ([]DirectMembership, error) {
	tx := s.db.WithContext(ctx)
	m, err := loadMember(tx, memberID)
	if err != nil {
		return nil, err
	}
	var rows []Membership
	if err := notExpired(tx, s.now()).Where(m.col()+" = ?", memberID).Find(&rows).Error; err != nil {
		return nil, err
	}
	byGroup := map[uuid.UUID]Membership{}
	var ids []uuid.UUID
	for _, r := range rows {
		byGroup[r.GroupID] = r
		ids = append(ids, r.GroupID)
	}
	gs, err := groupsByID(tx, ids)
	if err != nil {
		return nil, err
	}
	out := []DirectMembership{}
	for _, g := range gs {
		r := byGroup[g.ID]
		out = append(out, DirectMembership{g.ID, g.Name, m.id, m.kind, m.name, r.ExpiresAt, r.Note})
	}
	return out, nil
}

// ErrUnknownEvent is an audit cursor that names no event.
var ErrUnknownEvent = errors.New("unknown event")

// Audit returns at most limit events, newest first by (occurred_at, id): those targeting or
// related to objectID, or all of them when it is nil, strictly older than the event before when
// it is set (ErrUnknownEvent if before names none).
func (s *Service) Audit(ctx context.Context, objectID, before *uuid.UUID, limit int) ([]AuditEvent, error) {
	tx := s.db.WithContext(ctx)
	q := tx.Model(&AuditEvent{})
	if objectID != nil {
		q = q.Where("(target_id = ? OR related_id = ?)", *objectID, *objectID)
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
