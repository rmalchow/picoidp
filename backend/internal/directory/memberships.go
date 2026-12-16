package directory

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// CurrentMembership is the condition "membership row m is current at now", for the alias m: it
// has not expired (object-query design.md Decision 15). Every reader of current memberships uses
// it; the readers of every row of a pair (AddMember, RemoveMember, the delete counts, the purge)
// do not.
func CurrentMembership(m string, now time.Time) (string, []any) {
	return "(" + m + ".expires_at IS NULL OR " + m + ".expires_at > ?)", []any{db.UTC(now)}
}

// loadMember locates the user memberID; any other kind of object is refused naming member_id,
// the request body's key.
func loadMember(tx *gorm.DB, id uuid.UUID) (Object, error) {
	o, err := Locate(tx, id)
	if err == nil && o.Kind != KindUser {
		err = &InvalidError{Field: "member_id", Code: "must_be_user", Reason: "must be a user"}
	}
	return o, err
}

func membershipDetail(g Group, m Object, ms Membership) map[string]any {
	return map[string]any{"group": ref(g.ID, g.Name), "member": principalRef(m), "expires_at": ms.ExpiresAt, "note": ms.Note}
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
		g, err := loadGroup(tx, groupID)
		if err != nil {
			return err
		}
		m, err := loadMember(tx, memberID)
		if err != nil {
			return err
		}
		return s.addMember(tx, actor, g, m, expiresAt, note)
	})
}

// addMember adds or renews m's membership in g inside tx, which holds the tree lock, and drops the
// pair's open request: whatever it asked for, someone who may has just decided the membership
// (membership-requests design.md Decision 2).
func (s *Service) addMember(tx *gorm.DB, actor Actor, g Group, m Object, expiresAt *time.Time, note string) error {
	if err := tx.Where("group_id = ? AND user_id = ?", g.ID, m.ID).Delete(&MembershipRequest{}).Error; err != nil {
		return err
	}
	now := s.ts()
	var ms Membership
	err := tx.Where("group_id = ? AND member_user_id = ?", g.ID, m.ID).Take(&ms).Error
	switch {
	case err == nil:
		ms.ExpiresAt, ms.Note, ms.UpdatedAt = utcPtr(expiresAt), note, now
		if err := tx.Model(&Membership{}).Where("id = ?", ms.ID).Updates(map[string]any{
			"expires_at": ms.ExpiresAt, "note": ms.Note, "updated_at": ms.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "membership.update", g.ID, KindGroup, &m.ID, membershipDetail(g, m, ms))
	case errors.Is(err, gorm.ErrRecordNotFound):
		ms = Membership{ID: uuid.Must(uuid.NewV7()), GroupID: g.ID, MemberUserID: m.ID, ExpiresAt: utcPtr(expiresAt), Note: note, CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&ms).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "membership.add", g.ID, KindGroup, &m.ID, membershipDetail(g, m, ms))
	default:
		return err
	}
}

// dropExtend deletes the pair's open extend request: its membership is gone (Decision 2).
func dropExtend(tx *gorm.DB, groupID, userID uuid.UUID) error {
	return tx.Where("group_id = ? AND user_id = ? AND kind = ?", groupID, userID, RequestExtend).Delete(&MembershipRequest{}).Error
}

// RemoveMember deletes memberID's membership in groupID.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, groupID, memberID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		g, err := loadGroup(tx, groupID)
		if err != nil {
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
		if err := dropExtend(tx, g.ID, m.ID); err != nil {
			return err
		}
		return s.record(tx, actor, "membership.remove", g.ID, KindGroup, &m.ID, membershipDetail(g, m, ms))
	})
}

// GroupsOfTx returns the groups userID is a member of at now, by name, inside tx (groups do not
// nest: one lookup).
func GroupsOfTx(tx *gorm.DB, userID uuid.UUID, now time.Time) ([]Group, error) {
	cur, args := CurrentMembership("m", now)
	return loadGroups(objects(tx).Joins("JOIN memberships m ON m.group_id = o.id").
		Where("m.member_user_id = ?", userID).Where(cur, args...).Order("o.name_key"))
}
