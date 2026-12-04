package access

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Holders returns the active users holding p on objectID: the reverse of Can, for every
// permission but the upward read of a folder (which never applies to a user, the one object the
// sign-up approvers are asked about, self-signup design.md Decision 10). The applicable entries
// implying p are expanded to users: a user principal is itself; a group, its members whose
// membership has not expired; a folder, the users below it and the unexpired members of the
// groups below it. Distinct, in no particular order.
func (s *Service) Holders(ctx context.Context, p Permission, objectID uuid.UUID) ([]uuid.UUID, error) {
	entries, err := s.Entries(ctx, objectID)
	if err != nil {
		return nil, err
	}
	tx := s.db.WithContext(ctx)
	now := s.ts()
	members := func(q *gorm.DB) *gorm.DB {
		return tx.Model(&directory.Membership{}).Select("member_user_id").
			Where("group_id IN (?)", q).
			Where("(expires_at IS NULL OR expires_at > ?)", now)
	}
	seen := map[uuid.UUID]bool{}
	var candidates []uuid.UUID
	add := func(ids []uuid.UUID) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				candidates = append(candidates, id)
			}
		}
	}
	for _, e := range entries {
		if !closure(e.Permission).Has(p) {
			continue
		}
		var ids []uuid.UUID
		switch e.PrincipalKind {
		case directory.KindUser:
			ids = []uuid.UUID{e.PrincipalID}
		case directory.KindGroup:
			if err := members(tx.Model(&directory.Group{}).Select("id").Where("id = ?", e.PrincipalID)).
				Pluck("member_user_id", &ids).Error; err != nil {
				return nil, err
			}
		case directory.KindFolder:
			var paths []string
			if err := tx.Model(&directory.Folder{}).Where("id = ?", e.PrincipalID).Pluck("path", &paths).Error; err != nil {
				return nil, err
			}
			if len(paths) == 0 {
				continue
			}
			// Paths hold only lowercase hex, '-' and '/': the prefix needs no escaping.
			below := tx.Model(&directory.Folder{}).Select("id").Where("path LIKE ?", paths[0]+"%")
			if err := tx.Model(&directory.User{}).Where("folder_id IN (?)", below).Pluck("id", &ids).Error; err != nil {
				return nil, err
			}
			var viaGroups []uuid.UUID
			if err := members(tx.Model(&directory.Group{}).Select("id").Where("folder_id IN (?)", below)).
				Pluck("member_user_id", &viaGroups).Error; err != nil {
				return nil, err
			}
			ids = append(ids, viaGroups...)
		}
		add(ids)
	}
	out := []uuid.UUID{}
	for start := 0; start < len(candidates); start += effectiveChunk {
		chunk := candidates[start:min(start+effectiveChunk, len(candidates))]
		var users []directory.User
		if err := tx.Where("id IN ?", chunk).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, u := range users {
			if u.Active(s.now()) {
				out = append(out, u.ID)
			}
		}
	}
	return out, nil
}
