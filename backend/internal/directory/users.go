package directory

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// UserInput are the attributes of a new user. DisplayName defaults to Username.
type UserInput struct {
	Username    string
	Email       string
	DisplayName string
	GivenName   string
	FamilyName  string
	Enabled     bool
	ExpiresAt   *time.Time // nil: never
}

// UserPatch changes the non-nil fields. ExpiresAt set to a pointer to nil means "never".
type UserPatch struct {
	Username    *string
	Email       *string
	DisplayName *string
	GivenName   *string
	FamilyName  *string
	Enabled     *bool
	ExpiresAt   **time.Time
}

// User returns one user.
func (s *Service) User(ctx context.Context, id uuid.UUID) (User, error) {
	var u User
	return u, take(s.db.WithContext(ctx), &u, id)
}

// UserByLogin finds a user by email when login contains "@", otherwise by username, both
// case-insensitively.
func (s *Service) UserByLogin(ctx context.Context, login string) (User, error) {
	col := "username_key"
	if strings.Contains(login, "@") {
		col = "email_key"
	}
	var u User
	err := s.db.WithContext(ctx).Where(col+" = ?", db.Key(login)).Take(&u).Error
	return u, mapErr(err, ErrNotFound)
}

func validateUser(u *User) error {
	if err := ValidateUsername(u.Username); err != nil {
		return err
	}
	if err := ValidateEmail(u.Email); err != nil {
		return err
	}
	if err := validateText("display_name", u.DisplayName, 1); err != nil {
		return err
	}
	if err := validateText("given_name", u.GivenName, 0); err != nil {
		return err
	}
	return validateText("family_name", u.FamilyName, 0)
}

// userConflict looks up the username and email keys among other users.
func userConflict(tx *gorm.DB, u *User) error {
	for _, c := range []struct{ field, col, key string }{
		{"username", "username_key", u.UsernameKey}, {"email", "email_key", u.EmailKey},
	} {
		if found, err := exists(tx, &User{}, c.col+" = ? AND id <> ?", c.key, u.ID); err != nil {
			return err
		} else if found {
			return &ConflictError{Field: c.field}
		}
	}
	return nil
}

func userAttrs(u *User) map[string]any {
	return map[string]any{
		"username": u.Username, "email": u.Email, "display_name": u.DisplayName,
		"given_name": u.GivenName, "family_name": u.FamilyName, "enabled": u.Enabled,
		"expires_at": u.ExpiresAt, "folder_id": u.FolderID,
	}
}

// CreateUser creates a user in folderID.
func (s *Service) CreateUser(ctx context.Context, actor Actor, folderID uuid.UUID, in UserInput) (User, error) {
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	u := User{
		ID: uuid.Must(uuid.NewV7()), FolderID: folderID,
		Username: in.Username, UsernameKey: db.Key(in.Username), Email: in.Email, EmailKey: db.Key(in.Email),
		DisplayName: in.DisplayName, DisplayNameKey: db.Key(in.DisplayName), GivenName: in.GivenName, FamilyName: in.FamilyName,
		Enabled: in.Enabled, ExpiresAt: utcPtr(in.ExpiresAt),
	}
	if err := validateUser(&u); err != nil {
		return User{}, err
	}
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var f Folder
		if err := take(tx, &f, folderID); err != nil {
			return err
		}
		if err := userConflict(tx, &u); err != nil {
			return err
		}
		u.CreatedAt = s.ts()
		u.UpdatedAt = u.CreatedAt
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return s.record(tx, actor, "user.create", u.ID, KindUser, nil, userAttrs(&u))
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// UpdateUser applies p. The audit event lists each changed field with its old and new value.
func (s *Service) UpdateUser(ctx context.Context, actor Actor, id uuid.UUID, p UserPatch) (User, error) {
	var u User
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		if err := take(tx, &u, id); err != nil {
			return err
		}
		wasActive := u.Active(s.now())
		changes := map[string][2]any{}
		setStr := func(name string, dst *string, v *string) {
			if v != nil && *v != *dst {
				changes[name] = [2]any{*dst, *v}
				*dst = *v
			}
		}
		setStr("username", &u.Username, p.Username)
		setStr("email", &u.Email, p.Email)
		setStr("display_name", &u.DisplayName, p.DisplayName)
		setStr("given_name", &u.GivenName, p.GivenName)
		setStr("family_name", &u.FamilyName, p.FamilyName)
		if p.Enabled != nil && *p.Enabled != u.Enabled {
			changes["enabled"] = [2]any{u.Enabled, *p.Enabled}
			u.Enabled = *p.Enabled
		}
		if p.ExpiresAt != nil {
			v := utcPtr(*p.ExpiresAt)
			if (v == nil) != (u.ExpiresAt == nil) || (v != nil && !v.Equal(*u.ExpiresAt)) {
				changes["expires_at"] = [2]any{u.ExpiresAt, v}
				u.ExpiresAt = v
			}
		}
		if len(changes) == 0 {
			return nil
		}
		if err := validateUser(&u); err != nil {
			return err
		}
		u.UsernameKey, u.EmailKey, u.DisplayNameKey = db.Key(u.Username), db.Key(u.Email), db.Key(u.DisplayName)
		if err := userConflict(tx, &u); err != nil {
			return err
		}
		u.UpdatedAt = s.ts()
		if err := tx.Model(&User{}).Where("id = ?", u.ID).Updates(map[string]any{
			"username": u.Username, "username_key": u.UsernameKey, "email": u.Email, "email_key": u.EmailKey,
			"display_name": u.DisplayName, "display_name_key": u.DisplayNameKey, "given_name": u.GivenName, "family_name": u.FamilyName,
			"enabled": u.Enabled, "expires_at": u.ExpiresAt, "updated_at": u.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		if !wasActive || !u.Active(s.now()) {
			if s.EndSessions != nil {
				if err := s.EndSessions(tx, u.ID); err != nil {
					return err
				}
			}
			if s.EndGrants != nil {
				if err := s.EndGrants(tx, u.ID); err != nil {
					return err
				}
			}
		}
		if _, ok := changes["email"]; ok && s.EmailChanged != nil {
			if err := s.EmailChanged(tx, u.ID); err != nil {
				return err
			}
		}
		return s.record(tx, actor, "user.update", u.ID, KindUser, nil, map[string]any{
			"username": u.Username, "changes": changes,
		})
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// DeleteUser deletes a user and, through the foreign keys, its memberships.
func (s *Service) DeleteUser(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		// The tree lock, so that no grant naming the user commits after its entries are gone.
		if err := LockTree(tx); err != nil {
			return err
		}
		var u User
		if err := take(tx, &u, id); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Membership{}).Where("member_user_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		if err := s.unadmit(tx, actor, u.ID, KindUser, u.Username); err != nil {
			return err
		}
		if err := tx.Delete(&User{}, "id = ?", id).Error; err != nil {
			return err
		}
		d := userAttrs(&u)
		d["memberships_removed"] = n
		if err := s.deleted(tx, id, d); err != nil {
			return err
		}
		return s.record(tx, actor, "user.delete", u.ID, KindUser, nil, d)
	})
}
