package directory

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// notExpired restricts a membership query to rows still valid at now.
func notExpired(q *gorm.DB, now time.Time) *gorm.DB {
	return q.Where("(expires_at IS NULL OR expires_at > ?)", utc(now))
}

// member is the user of a membership, as the audit names it.
type member struct {
	id   uuid.UUID
	kind string
	name string
}

// loadMember loads the user memberID; any other kind of object is refused naming member_id,
// the request body's key.
func loadMember(tx *gorm.DB, id uuid.UUID) (member, error) {
	k, err := kind(tx, id)
	if err != nil {
		return member{}, err
	}
	if k != KindUser {
		return member{}, &InvalidError{Field: "member_id", Reason: "must be a user"}
	}
	var u User
	err = take(tx, &u, id)
	return member{id, k, u.Username}, err
}

func membershipDetail(g Group, m member, ms Membership) map[string]any {
	return map[string]any{
		"group":      ref(g.ID, g.Name),
		"member":     map[string]any{"id": m.id, "kind": m.kind, "name": m.name},
		"expires_at": ms.ExpiresAt, "note": ms.Note,
	}
}

// AddMember puts the user memberID into groupID. If it is already a member, the membership's
// expiry and note are replaced (a renewal). Any other kind of member is refused with an
// *InvalidError on member_id: groups do not nest.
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
		now := s.ts()
		var ms Membership
		err = tx.Where("group_id = ? AND member_user_id = ?", groupID, memberID).Take(&ms).Error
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
			ms = Membership{ID: uuid.Must(uuid.NewV7()), GroupID: groupID, MemberUserID: m.id, ExpiresAt: utcPtr(expiresAt), Note: note, CreatedAt: now, UpdatedAt: now}
			if err := tx.Create(&ms).Error; err != nil {
				return err
			}
			return s.record(tx, actor, "membership.add", g.ID, KindGroup, &m.id, membershipDetail(g, m, ms))
		default:
			return err
		}
	})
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
		if err := tx.Where("group_id = ? AND member_user_id = ?", groupID, memberID).Take(&ms).Error; err != nil {
			return err
		}
		if err := tx.Delete(&Membership{}, "id = ?", ms.ID).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "membership.remove", g.ID, KindGroup, &m.id, membershipDetail(g, m, ms))
	})
}

// GroupsOf returns the groups userID is a member of at now, by name. Groups do not nest: this
// is one lookup.
func (s *Service) GroupsOf(ctx context.Context, userID uuid.UUID, now time.Time) ([]Group, error) {
	return GroupsOfTx(s.db.WithContext(ctx), userID, now)
}

// GroupsOfTx is GroupsOf inside tx, for callers that need the memberships as their own
// transaction sees them (access-control's grant rule).
func GroupsOfTx(tx *gorm.DB, userID uuid.UUID, now time.Time) ([]Group, error) {
	var gs []Group
	err := tx.Model(&Group{}).
		Joins("JOIN memberships ON memberships.group_id = user_groups.id").
		Where("memberships.member_user_id = ?", userID).
		Where("(memberships.expires_at IS NULL OR memberships.expires_at > ?)", utc(now)).
		Order("user_groups.name_key").Find(&gs).Error
	return gs, err
}

func groupsByID(tx *gorm.DB, ids []uuid.UUID) ([]Group, error) {
	var gs []Group
	if len(ids) == 0 {
		return gs, nil
	}
	err := tx.Where("id IN ?", ids).Order("name_key").Find(&gs).Error
	return gs, err
}
