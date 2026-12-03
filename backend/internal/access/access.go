// Package access is access control: ACL entries granting permissions to principals (users,
// groups, folders) on directory objects, the permission check, effective permissions, the
// self-service rule for profile fields, and grants and revokes under the grant rule. read
// extends upwards: whoever holds read on an object also holds it on every folder above it; no
// other permission extends, and upward read reveals nothing else in those folders. See
// openspec/specs/access-control.
package access

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Entry grants Permission to a principal on a target, recursively when Inherit is set.
type Entry struct {
	ID            uuid.UUID  `gorm:"column:id;primaryKey"`
	TargetID      uuid.UUID  `gorm:"column:target_id"`
	TargetPath    string     `gorm:"column:target_path"`
	Inherit       bool       `gorm:"column:inherit"`
	PrincipalID   uuid.UUID  `gorm:"column:principal_id"`
	PrincipalKind string     `gorm:"column:principal_kind"`
	Permission    Permission `gorm:"column:permission"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

func (Entry) TableName() string { return "acl_entries" }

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

// New returns the access service on gdb and installs dir's ACL hooks, so that moves, deletes and
// the bootstrap keep the entries in step. It must run before dir.Bootstrap.
func New(gdb *gorm.DB, dir *directory.Service) *Service {
	s := &Service{db: gdb, dir: dir, now: time.Now, cache: principalCache{m: map[uuid.UUID]cachedSet{}}}
	dir.ACL.Moved = s.moved
	dir.ACL.Deleted = s.deleted
	dir.ACL.Bootstrapped = s.bootstrapped
	return s
}

// ts is the current time in the storage convention: UTC, microseconds.
func (s *Service) ts() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

// prefixes returns the ancestor paths of path, root first: "/R/S/E/A/" gives "/R/", "/R/S/",
// "/R/S/E/". The root's path has none.
func prefixes(path string) []string {
	var out []string
	for i := 1; i < len(path)-1; i++ {
		if path[i] == '/' {
			out = append(out, path[:i+1])
		}
	}
	return out
}

// pathIDs returns the ids in path, root first.
func pathIDs(path string) []uuid.UUID {
	var ids []uuid.UUID
	for _, s := range strings.Split(strings.Trim(path, "/"), "/") {
		if id, err := uuid.Parse(s); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
