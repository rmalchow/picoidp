package access

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// cacheTTL is how long a user's principal set is reused.
const cacheTTL = 5 * time.Second

// cacheSweep is the size above which an insert first drops expired sets.
const cacheSweep = 1000

type cachedSet struct {
	set   principalSet
	until time.Time
}

// principalSet is a user's principals and, among them, the groups it is a current member of with
// their paths: the groups it reads as a member (member-reads-group design.md Decision 2).
type principalSet struct {
	ids    []uuid.UUID
	groups []memberOf
}

// memberOf is a group of a user's current memberships.
type memberOf struct {
	id   uuid.UUID
	path string
}

type principalCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]cachedSet
}

// principals returns the user's principal set through the cache.
func (s *Service) principals(ctx context.Context, userID uuid.UUID) (principalSet, error) {
	now := s.now()
	s.cache.mu.Lock()
	c, ok := s.cache.m[userID]
	s.cache.mu.Unlock()
	if ok && c.until.After(now) {
		return c.set, nil
	}
	set, err := expand(s.db.WithContext(ctx), userID, now)
	if err != nil {
		return principalSet{}, err
	}
	s.cache.mu.Lock()
	defer s.cache.mu.Unlock()
	if len(s.cache.m) >= cacheSweep {
		for k, v := range s.cache.m {
			if !v.until.After(now) {
				delete(s.cache.m, k)
			}
		}
	}
	s.cache.m[userID] = cachedSet{set: set, until: now.Add(cacheTTL)}
	return set, nil
}

// expand computes the principal set of userID inside tx: the user, its groups at now (direct
// memberships), and every folder on the path of the user and of each group: the segments of
// their stored paths but the last (object-query design.md Decision 12). A user that does not exist
// has the empty set.
func expand(tx *gorm.DB, userID uuid.UUID, now time.Time) (principalSet, error) {
	var set principalSet
	var paths []string
	if err := tx.Table("directory_objects").Where("id = ? AND kind = ?", userID, directory.KindUserN).Pluck("path", &paths).Error; err != nil {
		return set, err
	}
	if len(paths) == 0 {
		return set, nil
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil {
		return set, err
	}
	set.ids = []uuid.UUID{userID}
	seen := map[uuid.UUID]bool{userID: true}
	for _, g := range groups {
		set.ids = append(set.ids, g.ID)
		set.groups = append(set.groups, memberOf{g.ID, g.Path})
		seen[g.ID] = true
		paths = append(paths, g.Path)
	}
	for _, p := range paths {
		pids, err := directory.FolderIDs(p)
		if err != nil {
			return set, err
		}
		for _, id := range pids {
			if !seen[id] {
				seen[id] = true
				set.ids = append(set.ids, id)
			}
		}
	}
	return set, nil
}
