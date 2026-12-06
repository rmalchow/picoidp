package access

// The snapshot of the equivalence test (object-query design.md Decision 20): every object, entry
// and membership, read once, for the old decision logic in oracle_test.go to run on. loadSnapshot
// is the ONLY code of the oracle that knows the schema; the decision logic reads the snapshot
// alone. Stage 2 of object-query rewrites loadSnapshot for the new tables, as its own diff.

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// snapObject is one directory object. Parent is a folder's parent (uuid.Nil for the root) or a
// leaf's folder. The keys are the columns the old search matched and ranked by (directory's
// kindSpec): NameKey is a folder's or group's name_key, a user's username_key, a client's slug;
// EmailKey a user's email_key; DisplayKey a user's display_name_key or a client's name_key;
// DescKey a group's description_key. "" where the kind has no such column.
type snapObject struct {
	ID, Parent                             uuid.UUID
	Kind, Name, Path                       string
	NameKey, EmailKey, DisplayKey, DescKey string
	Enabled                                bool
	ApprovedAt, ExpiresAt                  *time.Time
}

// snapEntry is one ACL entry; TargetPath is its target's path (stored as target_path today).
type snapEntry struct {
	ID, TargetID, PrincipalID uuid.UUID
	TargetPath, PrincipalKind string
	Inherit                   bool
	Permission                Permission
}

// snapMembership is one membership row, expired or not.
type snapMembership struct {
	GroupID, UserID uuid.UUID
	ExpiresAt       *time.Time
}

type snapshot struct {
	objects     []snapObject // folders, users, groups, clients (never the reserved admin client)
	byID        map[uuid.UUID]snapObject
	byPath      map[string]snapObject
	entries     []snapEntry
	memberships []snapMembership
}

func (sn *snapshot) index() {
	sn.byID, sn.byPath = map[uuid.UUID]snapObject{}, map[string]snapObject{}
	for _, o := range sn.objects {
		sn.byID[o.ID], sn.byPath[o.Path] = o, o
	}
}

// loadSnapshot reads the snapshot from the baseline's tables: directory_objects (every object's
// common row), acl_entries with their targets' paths and principals' kinds, memberships. The
// keys map as the old ones did: name_key is a folder's or group's name, a user's username, a
// client's slug; address_key a user's email (NULL for clients); display_key a user's display name
// or a client's name; description_key a group's description.
func loadSnapshot(tx *gorm.DB) (*snapshot, error) {
	sn := &snapshot{}
	var rows []struct {
		ID         uuid.UUID  `gorm:"column:id"`
		Kind       int        `gorm:"column:kind"`
		ParentID   *uuid.UUID `gorm:"column:parent_id"`
		Path       string     `gorm:"column:path"`
		Name       string     `gorm:"column:name"`
		NameKey    string     `gorm:"column:name_key"`
		EmailKey   *string    `gorm:"column:address_key"`
		DisplayKey *string    `gorm:"column:display_key"`
		DescKey    *string    `gorm:"column:description_key"`
		Enabled    *bool      `gorm:"column:enabled"`
		ApprovedAt *time.Time `gorm:"column:approved_at"`
		ExpiresAt  *time.Time `gorm:"column:expires_at"`
	}
	if err := tx.Table("directory_objects").Select("id, kind, parent_id, path, name, name_key, address_key, "+
		"display_key, description_key, enabled, approved_at, expires_at").
		Where("id <> ?", directory.AdminClientID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, r := range rows {
		o := snapObject{
			ID: r.ID, Kind: directory.KindName(r.Kind), Name: r.Name, Path: r.Path, NameKey: r.NameKey,
			EmailKey: str(r.EmailKey), DisplayKey: str(r.DisplayKey), DescKey: str(r.DescKey),
			Enabled: r.Enabled != nil && *r.Enabled, ApprovedAt: r.ApprovedAt, ExpiresAt: r.ExpiresAt,
		}
		if r.ParentID != nil {
			o.Parent = *r.ParentID
		}
		sn.objects = append(sn.objects, o)
	}
	var es []struct {
		E    snapEntry `gorm:"embedded"` // a named field: GORM skips embedded unexported types
		Kind int       `gorm:"column:principal_kind_n"`
	}
	if err := tx.Table("acl_entries e").
		Select("e.id, e.target_id, e.principal_id, t.path AS target_path, p.kind AS principal_kind_n, e.inherit, e.permission").
		Joins("JOIN directory_objects t ON t.id = e.target_id").
		Joins("JOIN directory_objects p ON p.id = e.principal_id").
		Scan(&es).Error; err != nil {
		return nil, err
	}
	for _, e := range es {
		e.E.PrincipalKind = directory.KindName(e.Kind)
		sn.entries = append(sn.entries, e.E)
	}
	if err := tx.Table("memberships").Select("group_id, member_user_id AS user_id, expires_at").
		Scan(&sn.memberships).Error; err != nil {
		return nil, err
	}
	sn.index()
	return sn, nil
}
