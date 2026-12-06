package directory

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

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

// UserPatch changes the non-nil fields and ExpiresAt when set; set to null it means "never".
type UserPatch struct {
	Username    *string
	Email       *string
	DisplayName *string
	GivenName   *string
	FamilyName  *string
	Enabled     *bool
	ExpiresAt   Change[time.Time]
}

// User returns one user.
func (s *Service) User(ctx context.Context, id uuid.UUID) (User, error) {
	var u User
	return u, take(s.db.WithContext(ctx), &u, id)
}

// UserByLogin finds a user by email when login contains "@", otherwise by username, both
// case-insensitively. An empty name, one over MaxLogin characters, or one no stored name can equal
// (unstorable) is ErrNotFound without a query.
func (s *Service) UserByLogin(ctx context.Context, login string) (User, error) {
	if login == "" || utf8.RuneCountInString(login) > MaxLogin || unstorable(login) {
		return User{}, ErrNotFound // nothing that names no user is folded or sent to the database
	}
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
		"expires_at": u.ExpiresAt, "approved_at": u.ApprovedAt, "folder_id": u.FolderID,
	}
}

// newUser builds the row of a new user from in, validated, without times.
func newUser(id, folderID uuid.UUID, in UserInput) (User, error) {
	if err := ValidateUserInput(in); err != nil {
		return User{}, err
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	return User{
		ID: id, FolderID: folderID,
		Username: in.Username, UsernameKey: db.Key(in.Username), Email: in.Email, EmailKey: db.Key(in.Email),
		DisplayName: in.DisplayName, DisplayNameKey: db.Key(in.DisplayName), GivenName: in.GivenName, FamilyName: in.FamilyName,
		Enabled: in.Enabled, ExpiresAt: utcPtr(in.ExpiresAt),
	}, nil
}

// CreateUser creates a user in folderID, approved at its creation, its address open to sign-in
// codes for CodeWindow.
func (s *Service) CreateUser(ctx context.Context, actor Actor, folderID uuid.UUID, in UserInput) (User, error) {
	u, err := newUser(uuid.Must(uuid.NewV7()), folderID, in)
	if err != nil {
		return User{}, err
	}
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var f Folder
		if err := take(tx, &f, folderID); err != nil {
			return err
		}
		if err := userConflict(tx, &u); err != nil {
			return err
		}
		u.CreatedAt = s.ts()
		u.UpdatedAt = u.CreatedAt
		u.ApprovedAt = &u.CreatedAt
		window := u.CreatedAt.Add(CodeWindow)
		u.CodeWindowUntil = &window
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

// SignUpUser creates a user who signed up (self-signup design.md Decision 9): id from the link,
// in folderID, enabled, approved now unless awaiting, its email verified (the sign-up link was
// mailed there), the user as actor of user.create (detail: the attributes, "via": "signup",
// "awaiting") and of user.email.verified, and then, in the same transaction, then
// (auth's password hash). A taken username or email, or the id already used, is a
// *ConflictError; a folder that does not exist is ErrNotFound.
func (s *Service) SignUpUser(ctx context.Context, id, folderID uuid.UUID, in UserInput, awaiting bool,
	then func(tx *gorm.DB, u User) error) (User, error) {
	in.Enabled, in.ExpiresAt, in.GivenName, in.FamilyName = true, nil, "", ""
	u, err := newUser(id, folderID, in)
	if err != nil {
		return User{}, err
	}
	actor := Actor{ID: id, Name: u.Username}
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		var f Folder
		if err := take(tx, &f, folderID); err != nil {
			return err
		}
		if found, err := exists(tx, &User{}, "id = ?", id); err != nil {
			return err
		} else if found {
			return &ConflictError{}
		}
		if err := userConflict(tx, &u); err != nil {
			return err
		}
		u.CreatedAt = s.ts()
		u.UpdatedAt = u.CreatedAt
		if !awaiting {
			u.ApprovedAt = &u.CreatedAt
		}
		u.EmailVerified = true
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		d := userAttrs(&u)
		d["via"], d["awaiting"] = "signup", awaiting
		if err := s.record(tx, actor, "user.create", u.ID, KindUser, nil, d); err != nil {
			return err
		}
		if err := s.record(tx, actor, "user.email.verified", u.ID, KindUser, nil,
			map[string]any{"username": u.Username, "via": "signup"}); err != nil {
			return err
		}
		if then != nil {
			return then(tx, u)
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// ApproveUser approves a user awaiting approval, once: ErrNotAwaiting when the user is not
// awaiting (approved already, also by a concurrent request), ErrNotFound when there is none.
func (s *Service) ApproveUser(ctx context.Context, actor Actor, id uuid.UUID) (User, error) {
	var u User
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		now := s.ts()
		res := tx.Model(&User{}).Where("id = ? AND approved_at IS NULL", id).
			Updates(map[string]any{"approved_at": now, "updated_at": now})
		if res.Error != nil {
			return res.Error
		}
		if err := take(tx, &u, id); err != nil {
			return err
		}
		if res.RowsAffected != 1 {
			return ErrNotAwaiting
		}
		return s.record(tx, actor, "user.approve", u.ID, KindUser, nil, map[string]any{"username": u.Username})
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// UserCreated reports whether a user was ever created with id: a user.create event targets it,
// which stays after the user is deleted (the replay check of a sign-up link).
func (s *Service) UserCreated(ctx context.Context, id uuid.UUID) (bool, error) {
	return exists(s.db.WithContext(ctx), &AuditEvent{}, "target_id = ? AND action = ?", id, "user.create")
}

// UpdateUser applies p. The audit event lists each changed field with its old and new value. A
// change of the email clears EmailVerified in the same row update (listed as email_verified
// when it was set) and calls EmailChanged.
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
		if _, ok := changes["email"]; ok && u.EmailVerified {
			changes["email_verified"] = [2]any{true, false}
		}
		setStr("display_name", &u.DisplayName, p.DisplayName)
		setStr("given_name", &u.GivenName, p.GivenName)
		setStr("family_name", &u.FamilyName, p.FamilyName)
		if p.Enabled != nil && *p.Enabled != u.Enabled {
			changes["enabled"] = [2]any{u.Enabled, *p.Enabled}
			u.Enabled = *p.Enabled
		}
		if p.ExpiresAt.Set {
			v := utcPtr(p.ExpiresAt.Value)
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
		cols := map[string]any{
			"username": u.Username, "username_key": u.UsernameKey, "email": u.Email, "email_key": u.EmailKey,
			"display_name": u.DisplayName, "display_name_key": u.DisplayNameKey, "given_name": u.GivenName, "family_name": u.FamilyName,
			"enabled": u.Enabled, "expires_at": u.ExpiresAt, "updated_at": u.UpdatedAt,
		}
		_, emailChanged := changes["email"]
		if emailChanged {
			// Only with the address: an unrelated change must not write back a flag that a
			// verification set since the row was read (email-verification design.md Decision 16).
			u.EmailVerified = false
			cols["email_verified"] = false
			window := u.UpdatedAt.Add(CodeWindow) // an administrator set the address
			u.CodeWindowUntil = &window
			cols["code_window_until"] = window
		}
		if err := tx.Model(&User{}).Where("id = ?", u.ID).Updates(cols).Error; err != nil {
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
		if emailChanged && s.EmailChanged != nil {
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
