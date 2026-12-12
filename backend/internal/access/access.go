// Package access is access control: ACL entries granting permissions to principals (users,
// groups, folders) on directory objects, the permission check, effective permissions, the
// self-service rule for profile fields, and grants and revokes under the grant rule. read
// extends upwards: whoever holds read on an object also holds it on every folder above it; no
// other permission extends, and upward read reveals nothing else in those folders. A current
// member of a group reads it (and so, upwards, the folders above it), without an entry. See
// openspec/specs/access-control.
package access

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Entry grants Permission to a principal on a target, recursively when Inherit is set.
// TargetPath and PrincipalKind are not stored: they are read from the target's and the
// principal's common rows by readEntries, the one reader of entries (object-query design.md
// Decision 6).
type Entry struct {
	ID            uuid.UUID  `gorm:"column:id;primaryKey"`
	TargetID      uuid.UUID  `gorm:"column:target_id"`
	TargetPath    string     `gorm:"-"`
	Inherit       bool       `gorm:"column:inherit"`
	PrincipalID   uuid.UUID  `gorm:"column:principal_id"`
	PrincipalKind string     `gorm:"-"`
	Permission    Permission `gorm:"column:permission"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

func (Entry) TableName() string { return "acl_entries" }

// readEntries reads the entries matching cond (on alias e) with their targets' paths and their
// principals' kinds, joined from the common rows.
func readEntries(tx *gorm.DB, cond string, args ...any) ([]Entry, error) {
	var rows []struct {
		Entry      `gorm:"embedded"`
		TargetPath string `gorm:"column:target_path"`
		PKind      int    `gorm:"column:principal_kind"`
	}
	err := tx.Table("acl_entries e").
		Select("e.*, t.path AS target_path, p.kind AS principal_kind").
		Joins("JOIN directory_objects t ON t.id = e.target_id").
		Joins("JOIN directory_objects p ON p.id = e.principal_id").
		Where(cond, args...).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = r.Entry
		out[i].TargetPath, out[i].PrincipalKind = r.TargetPath, directory.KindName(r.PKind)
		out[i].CreatedAt, out[i].UpdatedAt = out[i].CreatedAt.UTC(), out[i].UpdatedAt.UTC()
	}
	return out, nil
}

// Applied is an entry that applies to an object; Inherited when it targets a folder above it.
type Applied struct {
	Entry
	Inherited bool
}

// ErrForbidden is a grant or revoke the actor may not make.
var ErrForbidden = errors.New("forbidden")

// Service decides and changes who may do what, where.
type Service struct {
	db    *gorm.DB
	dir   *directory.Service
	now   func() time.Time
	cache principalCache
}

// New returns the access service on gdb and installs dir's ACL hooks: the count of the entries a
// delete cascades, for its audit event, and the bootstrap's grant. It must run before
// dir.Bootstrap.
func New(gdb *gorm.DB, dir *directory.Service) *Service {
	s := &Service{db: gdb, dir: dir, now: time.Now, cache: principalCache{m: map[uuid.UUID]cachedSet{}}}
	dir.ACL.Deleting = s.deleting
	dir.ACL.Bootstrapped = s.bootstrapped
	return s
}

// ts is the current time in the storage convention: UTC, microseconds.
func (s *Service) ts() time.Time { return db.UTC(s.now()) }
