package directory

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// notExpired restricts a membership query to rows still valid at now.
func notExpired(q *gorm.DB, now time.Time) *gorm.DB {
	return q.Where("(expires_at IS NULL OR expires_at > ?)", utc(now))
}

// member is the user or group side of a membership, as the audit names it.
type member struct {
	id   uuid.UUID
	kind string
	name string
}

func loadMember(tx *gorm.DB, id uuid.UUID) (member, error) {
	k, err := kind(tx, id)
	if err != nil {
		return member{}, err
	}
	switch k {
	case KindUser:
		var u User
		err = take(tx, &u, id)
		return member{id, k, u.Username}, err
	case KindGroup:
		var g Group
		err = take(tx, &g, id)
		return member{id, k, g.Name}, err
	}
	return member{}, &InvalidError{Field: "member", Reason: "must be a user or a group"}
}

// col is the membership column that holds this member.
func (m member) col() string {
	if m.kind == KindUser {
		return "member_user_id"
	}
	return "member_group_id"
}

func membershipDetail(g Group, m member, ms Membership) map[string]any {
	return map[string]any{
		"group":      ref(g.ID, g.Name),
		"member":     map[string]any{"id": m.id, "kind": m.kind, "name": m.name},
		"expires_at": ms.ExpiresAt, "note": ms.Note,
	}
}

// AddMember puts memberID (a user or group) into groupID. If it is already a member, the
// membership's expiry and note are replaced (a renewal). Nesting that would close a cycle is
// refused with a *CycleError.
func (s *Service) AddMember(ctx context.Context, actor Actor, groupID, memberID uuid.UUID, expiresAt *time.Time, note string) error {
	if err := validateLong("note", note); err != nil {
		return err
	}
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The lock first, whatever the member's kind (design.md Decision 3).
		if err := LockTree(tx); err != nil {
			return err
		}
		var g Group
		if err := take(tx, &g, groupID); err != nil {
			return err
		}
		m, err := loadMember(tx, memberID)
		if err != nil {
			return err
		}
		if m.kind == KindGroup {
			if err := checkCycle(tx, g, m); err != nil {
				return err
			}
		}
		now := s.ts()
		var ms Membership
		err = tx.Where("group_id = ? AND "+m.col()+" = ?", groupID, memberID).Take(&ms).Error
		switch {
		case err == nil:
			ms.ExpiresAt, ms.Note, ms.UpdatedAt = utcPtr(expiresAt), note, now
			if err := tx.Model(&Membership{}).Where("id = ?", ms.ID).Updates(map[string]any{
				"expires_at": ms.ExpiresAt, "note": ms.Note, "updated_at": ms.UpdatedAt,
			}).Error; err != nil {
				return err
			}
			return s.record(tx, actor, "membership.update", g.ID, KindGroup, &m.id, membershipDetail(g, m, ms))
		case errors.Is(err, gorm.ErrRecordNotFound):
			ms = Membership{ID: uuid.Must(uuid.NewV7()), GroupID: groupID, ExpiresAt: utcPtr(expiresAt), Note: note, CreatedAt: now, UpdatedAt: now}
			if m.kind == KindUser {
				ms.MemberUserID = &m.id
			} else {
				ms.MemberGroupID = &m.id
			}
			if err := tx.Create(&ms).Error; err != nil {
				return err
			}
			return s.record(tx, actor, "membership.add", g.ID, KindGroup, &m.id, membershipDetail(g, m, ms))
		default:
			return err
		}
	})
}

// checkCycle refuses adding group m to group g when g is m or already below m. Expired rows
// count: a renewal does not re-check.
func checkCycle(tx *gorm.DB, g Group, m member) error {
	parent := map[uuid.UUID]uuid.UUID{} // reached group → the group it was reached from
	frontier := []uuid.UUID{m.id}
	visited := map[uuid.UUID]bool{m.id: true}
	for len(frontier) > 0 && !visited[g.ID] {
		var rows []Membership
		if err := tx.Where("group_id IN ? AND member_group_id IS NOT NULL", frontier).Find(&rows).Error; err != nil {
			return err
		}
		frontier = nil
		for _, r := range rows {
			if c := *r.MemberGroupID; !visited[c] {
				visited[c] = true
				parent[c] = r.GroupID
				frontier = append(frontier, c)
			}
		}
	}
	if !visited[g.ID] {
		return nil
	}
	// The path m → … → g, then g → m (the edge being added).
	ids := []uuid.UUID{g.ID}
	for id := g.ID; id != m.id; {
		id = parent[id]
		ids = append(ids, id)
	}
	slices.Reverse(ids)
	ids = append(ids, m.id)
	names := make([]string, len(ids))
	for i, id := range ids {
		var x Group
		if err := take(tx, &x, id); err != nil {
			return err
		}
		names[i] = x.Name
	}
	return &CycleError{Path: names}
}

// RemoveMember deletes memberID's membership in groupID.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, groupID, memberID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var g Group
		if err := take(tx, &g, groupID); err != nil {
			return err
		}
		m, err := loadMember(tx, memberID)
		if err != nil {
			return err
		}
		var ms Membership
		if err := tx.Where("group_id = ? AND "+m.col()+" = ?", groupID, memberID).Take(&ms).Error; err != nil {
			return err
		}
		if err := tx.Delete(&Membership{}, "id = ?", ms.ID).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "membership.remove", g.ID, KindGroup, &m.id, membershipDetail(g, m, ms))
	})
}

// GroupsOf returns the groups memberID (a user or group) is in at now, directly or through
// nested groups, by name.
func (s *Service) GroupsOf(ctx context.Context, memberID uuid.UUID, now time.Time) ([]Group, error) {
	return GroupsOfTx(s.db.WithContext(ctx), memberID, now)
}

// GroupsOfTx is GroupsOf inside tx, for callers that need the memberships as their own
// transaction sees them (access-control's grant rule).
func GroupsOfTx(tx *gorm.DB, memberID uuid.UUID, now time.Time) ([]Group, error) {
	visited := map[uuid.UUID]bool{memberID: true}
	var found []uuid.UUID
	q := notExpired(tx.Model(&Membership{}), now).Where("member_user_id = ? OR member_group_id = ?", memberID, memberID)
	for {
		var ids []uuid.UUID
		if err := q.Distinct().Pluck("group_id", &ids).Error; err != nil {
			return nil, err
		}
		var next []uuid.UUID
		for _, id := range ids {
			if !visited[id] {
				visited[id] = true
				next = append(next, id)
			}
		}
		if len(next) == 0 {
			break
		}
		found = append(found, next...)
		q = notExpired(tx.Model(&Membership{}), now).Where("member_group_id IN ?", next)
	}
	return groupsByID(tx, found)
}

// Members returns the members of groupID at now. Without transitive, the direct user and group
// members; with it, also everything reachable through nested groups.
func (s *Service) Members(ctx context.Context, groupID uuid.UUID, transitive bool, now time.Time) ([]User, []Group, error) {
	tx := s.db.WithContext(ctx)
	visited := map[uuid.UUID]bool{groupID: true}
	var userIDs, groupIDs []uuid.UUID
	seenUser := map[uuid.UUID]bool{}
	frontier := []uuid.UUID{groupID}
	for len(frontier) > 0 {
		var rows []Membership
		if err := notExpired(tx, now).Where("group_id IN ?", frontier).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		frontier = nil
		for _, r := range rows {
			switch {
			case r.MemberUserID != nil && !seenUser[*r.MemberUserID]:
				seenUser[*r.MemberUserID] = true
				userIDs = append(userIDs, *r.MemberUserID)
			case r.MemberGroupID != nil && !visited[*r.MemberGroupID]:
				visited[*r.MemberGroupID] = true
				groupIDs = append(groupIDs, *r.MemberGroupID)
				frontier = append(frontier, *r.MemberGroupID)
			}
		}
		if !transitive {
			break
		}
	}
	var users []User
	if len(userIDs) > 0 {
		if err := tx.Where("id IN ?", userIDs).Order("username_key").Find(&users).Error; err != nil {
			return nil, nil, err
		}
	}
	groups, err := groupsByID(tx, groupIDs)
	return users, groups, err
}

func groupsByID(tx *gorm.DB, ids []uuid.UUID) ([]Group, error) {
	var gs []Group
	if len(ids) == 0 {
		return gs, nil
	}
	err := tx.Where("id IN ?", ids).Order("name_key").Find(&gs).Error
	return gs, err
}
