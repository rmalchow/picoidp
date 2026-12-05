package access

import (
	"context"
	"errors"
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
	ids   []uuid.UUID
	until time.Time
}

type principalCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]cachedSet
}

// principals returns the user's principal set through the cache.
func (s *Service) principals(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	now := s.now()
	s.cache.mu.Lock()
	c, ok := s.cache.m[userID]
	s.cache.mu.Unlock()
	if ok && c.until.After(now) {
		return c.ids, nil
	}
	ids, err := expand(s.db.WithContext(ctx), userID, now)
	if err != nil {
		return nil, err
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
	s.cache.m[userID] = cachedSet{ids: ids, until: now.Add(cacheTTL)}
	return ids, nil
}

// expand computes the principal set of userID inside tx: the user, its groups at now (direct
// memberships), and every folder on the path of the user and of each group. A user that does
// not exist has the empty set.
func expand(tx *gorm.DB, userID uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	var u directory.User
	err := tx.Select("id", "folder_id").Where("id = ?", userID).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	groups, err := directory.GroupsOfTx(tx, userID, now)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{userID}
	folderIDs := []uuid.UUID{u.FolderID}
	for _, g := range groups {
		ids = append(ids, g.ID)
		folderIDs = append(folderIDs, g.FolderID)
	}
	var paths []string
	if err := tx.Model(&directory.Folder{}).Where("id IN ?", folderIDs).Pluck("path", &paths).Error; err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for _, p := range paths {
		pids, err := directory.PathIDs(p)
		if err != nil {
			return nil, err
		}
		for _, id := range pids {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}
