package directory

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

const adminsGroup = "admins"

// Bootstrap creates the first administrator when the directory has no users: the user, the
// group "admins" in the root folder (reused if the root already has it), the membership and,
// through the ACL.Bootstrapped hook, the group's admin entry on the root, in one transaction under the tree lock. username and email are the IDP_BOOTSTRAP_ADMIN_*
// settings, empty when unset. It returns the admins group's id, uuid.Nil when it created
// nothing.
func (s *Service) Bootstrap(ctx context.Context, username, email string) (uuid.UUID, error) {
	var groupID uuid.UUID
	var created bool
	err := s.write(ctx, System, ErrNotFound, func(tx *gorm.DB) error {
		if err := LockTree(tx); err != nil {
			return err
		}
		if has, err := exists(tx, &User{}, "1 = 1"); err != nil {
			return err
		} else if has {
			if username != "" {
				s.log.Info("bootstrap settings ignored: the directory already has users")
			}
			return nil
		}
		if username == "" {
			s.log.Warn("the directory has no users; set IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL")
			return nil
		}
		now := s.ts()
		u := User{
			ID: uuid.Must(uuid.NewV7()), FolderID: RootID,
			Username: username, UsernameKey: db.Key(username), Email: email, EmailKey: db.Key(email),
			DisplayName: username, DisplayNameKey: db.Key(username), Enabled: true, ApprovedAt: &now, CreatedAt: now, UpdatedAt: now,
		}
		if err := validateUser(&u); err != nil {
			return err
		}
		var g Group
		err := tx.Where("name_key = ?", db.Key(adminsGroup)).Take(&g).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			g = Group{
				ID: uuid.Must(uuid.NewV7()), FolderID: RootID, Name: adminsGroup, NameKey: db.Key(adminsGroup),
				Description: "Administrators of this idp", DescriptionKey: db.Key("Administrators of this idp"), CreatedAt: now, UpdatedAt: now,
			}
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		case g.FolderID != RootID:
			return fmt.Errorf("a group named %q exists outside the root folder; rename or move it", g.Name)
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		ms := Membership{ID: uuid.Must(uuid.NewV7()), GroupID: g.ID, MemberUserID: u.ID, CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&ms).Error; err != nil {
			return err
		}
		if s.ACL.Bootstrapped != nil {
			if err := s.ACL.Bootstrapped(tx, g.ID); err != nil {
				return err
			}
		}
		groupID, created = g.ID, true
		return s.record(tx, System, "directory.bootstrap", u.ID, KindUser, &g.ID, map[string]any{
			"user":  map[string]any{"id": u.ID, "username": u.Username, "email": u.Email},
			"group": ref(g.ID, g.Name),
		})
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("bootstrap: %w", err)
	}
	if created {
		s.log.Info("bootstrap administrator created", "username", username)
	}
	return groupID, nil
}
