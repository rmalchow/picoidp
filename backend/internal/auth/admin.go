package auth

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// An administrator's actions on another user's sign-in (admin-credential-actions design.md):
// delete the password, remove the second factors. Each ends every session of the user, every
// sign-in made with offline_access and the user's mail codes in its transaction, and mails the
// user that their sign-in settings changed after the commit.

var (
	// ErrOwnPassword is an administrator deleting their own password.
	ErrOwnPassword = errors.New("you cannot delete your own password")
	// ErrNoPassword is deleting the password of a user who has none.
	ErrNoPassword = errors.New("the user has no password")
	// ErrSignInMailTooSoon is a "Send sign-in" within a minute of the last one to the same user.
	ErrSignInMailTooSoon = errors.New("a sign-in mail was sent to this user less than a minute ago")
)

// DeletePassword deletes the password of the user userID on behalf of an administrator (actor),
// never the actor's own. The user's address may receive sign-in codes for directory.CodeWindow
// from now, verified or not, so that their next sign-in is "Check your email" when they have no
// other first factor. Recorded as user.password.remove with the administrator as actor.
func (s *Service) DeletePassword(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	if actor.ID == userID {
		return ErrOwnPassword
	}
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		res := tx.Model(&credential{}).Where("id = ? AND password_hash IS NOT NULL", userID).Update("password_hash", nil)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNoPassword
		}
		window := s.ts().Add(directory.CodeWindow)
		if err := directory.SetCodeWindow(tx, userID, &window); err != nil {
			return err
		}
		if err := s.endOthers(tx, userID, nil, nil, netip.Addr{}); err != nil {
			return err
		}
		return s.dir.Record(tx, actor, "user.password.remove", userID, directory.KindUser, nil, nil)
	})
	if err != nil {
		return err
	}
	s.SettingsChanged(u, "")
	return nil
}

// RemoveSecondFactors deletes the user's TOTP secret, every passkey and the recovery codes in one
// transaction, on behalf of an administrator (actor), recording each removal as the user's own
// removal would be recorded. A user without any is left alone and not mailed.
func (s *Service) RemoveSecondFactors(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	removed := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		res := tx.Where("user_id = ?", userID).Delete(&totpSecret{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			removed = true
			if err := s.dir.Record(tx, actor, "user.mfa.totp.remove", userID, directory.KindUser, nil, nil); err != nil {
				return err
			}
		}
		ps, err := passkeysOf(tx, userID)
		if err != nil {
			return err
		}
		for _, p := range ps {
			removed = true
			if err := tx.Where("id = ?", p.ID).Delete(&Passkey{}).Error; err != nil {
				return err
			}
			if err := s.dir.Record(tx, actor, "user.mfa.passkey.remove", userID, directory.KindUser, nil,
				map[string]any{"passkey": p.ID.String(), "name": p.Name}); err != nil {
				return err
			}
		}
		if err := tx.Where("user_id = ?", userID).Delete(&recoveryCode{}).Error; err != nil {
			return err
		}
		if !removed {
			return nil
		}
		return s.endOthers(tx, userID, nil, nil, netip.Addr{})
	})
	if err != nil {
		return err
	}
	if removed {
		s.SettingsChanged(u, "")
	}
	return nil
}

// WithPassword reports which of the users have a password.
func (s *Service) WithPassword(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var ids []uuid.UUID
	if err := s.db.WithContext(ctx).Model(&credential{}).Where("id IN ? AND password_hash IS NOT NULL", userIDs).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// LastSignIns reads, for each of the users, when they last completed a sign-in; a user who never
// did (since the column exists) is absent (last-use-timestamps design.md Decision 1).
func (s *Service) LastSignIns(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	out := map[uuid.UUID]time.Time{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []credential
	if err := s.db.WithContext(ctx).Select("id, last_sign_in_at").
		Where("id IN ? AND last_sign_in_at IS NOT NULL", userIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.LastSignInAt != nil {
			out[r.ID] = db.UTC(*r.LastSignInAt)
		}
	}
	return out, nil
}

// AdminRemoveTOTP removes the TOTP secret of the user userID on behalf of an administrator (actor). A user
// without one is ErrNotFound. The user's other sessions and sign-ins end, and the user is mailed.
func (s *Service) AdminRemoveTOTP(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		res := tx.Where("user_id = ?", userID).Delete(&totpSecret{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if err := s.dir.Record(tx, actor, "user.mfa.totp.remove", userID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		return s.adminFactorRemoved(tx, userID)
	})
	if err != nil {
		return err
	}
	s.SettingsChanged(u, "")
	return nil
}

// AdminRemovePasskey removes one passkey, passkeyID, of the user userID on behalf of an administrator (actor).
// A passkey that is not the user's is ErrNotFound. As AdminRemoveTOTP, the sessions end and the user is mailed.
func (s *Service) AdminRemovePasskey(ctx context.Context, actor directory.Actor, userID, passkeyID uuid.UUID) error {
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		var p Passkey
		err := tx.Where("id = ? AND user_id = ?", passkeyID, userID).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", passkeyID, userID).Delete(&Passkey{}).Error; err != nil {
			return err
		}
		if err := s.dir.Record(tx, actor, "user.mfa.passkey.remove", userID, directory.KindUser, nil,
			map[string]any{"passkey": passkeyID.String(), "name": p.Name}); err != nil {
			return err
		}
		return s.adminFactorRemoved(tx, userID)
	})
	if err != nil {
		return err
	}
	s.SettingsChanged(u, "")
	return nil
}

// adminFactorRemoved is what removing one factor on an administrator's behalf does besides the removal: the
// recovery codes go with the last second factor, and every session, offline sign-in and mail code of the
// user ends (as RemoveSecondFactors does). The caller mails SettingsChanged after the commit.
func (s *Service) adminFactorRemoved(tx *gorm.DB, userID uuid.UUID) error {
	has, err := HasSecondFactor(tx, userID)
	if err != nil {
		return err
	}
	if !has {
		if err := tx.Where("user_id = ?", userID).Delete(&recoveryCode{}).Error; err != nil {
			return err
		}
	}
	return s.endOthers(tx, userID, nil, nil, netip.Addr{})
}
