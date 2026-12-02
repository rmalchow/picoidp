package auth

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// recoveryCount codes are issued per set, each of 50 random bits: ten base32 characters.
const recoveryCount = 10

var lowerB32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

func newRecoveryCode() string {
	b := make([]byte, 7)
	_, _ = rand.Read(b)
	c := lowerB32.EncodeToString(b)[:10]
	return c[:5] + "-" + c[5:]
}

// normaliseCode drops case, spaces and hyphens.
func normaliseCode(c string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToLower(c))
}

func (s *Service) codeHash(code string) string {
	return hex.EncodeToString(s.cfg.Keys.HMAC(kek.RecoveryCode, []byte(normaliseCode(code))))
}

// issueRecoveryCodes replaces the user's codes with a new set and returns it.
func (s *Service) issueRecoveryCodes(tx *gorm.DB, u directory.User) ([]string, error) {
	if err := tx.Where("user_id = ?", u.ID).Delete(&recoveryCode{}).Error; err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCount)
	rows := make([]recoveryCode, recoveryCount)
	now := s.ts()
	for i := range codes {
		codes[i] = newRecoveryCode()
		rows[i] = recoveryCode{ID: uuid.Must(uuid.NewV7()), UserID: u.ID, CodeHash: s.codeHash(codes[i]), CreatedAt: now}
	}
	if err := tx.Create(&rows).Error; err != nil {
		return nil, err
	}
	if err := s.dir.Record(tx, actorOf(u), "user.mfa.recovery.issue", u.ID, directory.KindUser, nil, map[string]any{"count": recoveryCount}); err != nil {
		return nil, err
	}
	return codes, nil
}

// IssueRecoveryCodes replaces the caller's recovery codes; without a second factor it is
// ErrNoSecondFactor.
func (s *Service) IssueRecoveryCodes(ctx context.Context, cur *Current) ([]string, error) {
	var codes []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, cur.User.ID); err != nil {
			return err
		}
		has, err := HasSecondFactor(tx, cur.User.ID)
		if err != nil {
			return err
		}
		if !has {
			return ErrNoSecondFactor
		}
		codes, err = s.issueRecoveryCodes(tx, cur.User)
		return err
	})
	return codes, err
}

// useRecoveryCode consumes one of the user's codes; false when it is none of them.
func (s *Service) useRecoveryCode(tx *gorm.DB, userID uuid.UUID, code string) (bool, error) {
	if c := normaliseCode(code); len(c) != 10 {
		return false, nil
	}
	res := tx.Where("user_id = ? AND code_hash = ?", userID, s.codeHash(code)).Delete(&recoveryCode{})
	return res.RowsAffected == 1, res.Error
}

// RecoveryCodesLeft counts the user's unused recovery codes.
func (s *Service) RecoveryCodesLeft(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&recoveryCode{}).Where("user_id = ?", userID).Count(&n).Error
	return int(n), err
}

// factorRemoved deletes the user's recovery codes once no second factor is left.
func factorRemoved(tx *gorm.DB, userID uuid.UUID) error {
	has, err := HasSecondFactor(tx, userID)
	if err != nil || has {
		return err
	}
	return tx.Where("user_id = ?", userID).Delete(&recoveryCode{}).Error
}
