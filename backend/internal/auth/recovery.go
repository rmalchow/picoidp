package auth

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/hex"
	"strings"
	"time"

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

// IssueRecoveryCodes replaces the caller's recovery codes from My profile; it needs a recent proof
// (ErrProofRequired), and without a second factor it is ErrNoSecondFactor. Like every factor
// change it ends the caller's other sessions, offline sign-ins and mail codes, and mails the
// caller (review L5).
func (s *Service) IssueRecoveryCodes(ctx context.Context, cur *Current) ([]string, error) {
	if !s.Proved(cur) {
		return nil, ErrProofRequired
	}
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
		if codes, err = s.issueRecoveryCodes(tx, cur.User); err != nil {
			return err
		}
		return s.endOthers(tx, cur.User.ID, &cur.Session.ID)
	})
	if err != nil {
		return nil, err
	}
	s.SettingsChanged(cur.User)
	return codes, nil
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

// ProofWindow is how long a proof of a held factor lets My profile remove a factor or issue
// recovery codes (rework-sign-in §4).
const ProofWindow = 5 * time.Minute

// Proved reports whether cur's session proved a factor its user holds, or enrolled one, within
// ProofWindow: a TOTP code or a passkey, or a recovery code followed by a confirm code, at a
// sign-in, a step-up or a "Confirm it's you" link.
func (s *Service) Proved(cur *Current) bool {
	return s.provedNow(cur.Session.ProvedAt)
}

func (s *Service) provedNow(p *time.Time) bool {
	return p != nil && !s.now().After(p.Add(ProofWindow))
}

// SessionProved is Proved for the session id: false for a session that is gone. The admin
// session is made only from a session that passes it (admin-session design.md).
func (s *Service) SessionProved(ctx context.Context, id uuid.UUID) (bool, error) {
	var ss []Session
	if err := s.db.WithContext(ctx).Select("id", "proved_at").Where("id = ?", id).Limit(1).Find(&ss).Error; err != nil || len(ss) == 0 {
		return false, err
	}
	return s.provedNow(ss[0].ProvedAt), nil
}

// ClearProof forgets the session's last proof, so that nothing made from a proof (an admin
// session) is made again without a new one: the admin sign-out.
func (s *Service) ClearProof(ctx context.Context, id uuid.UUID) error {
	return s.db.WithContext(ctx).Model(&Session{}).Where("id = ?", id).Update("proved_at", nil).Error
}

// factorRemoved is what removing a factor in My profile does besides the removal (rework-sign-in
// §9 req. 15): the recovery codes go with the last second factor, and the other sessions of cur's
// user, every sign-in made with offline_access and the user's mail codes end. The caller mails
// SettingsChanged after the commit.
func (s *Service) factorRemoved(tx *gorm.DB, cur *Current) error {
	has, err := HasSecondFactor(tx, cur.User.ID)
	if err != nil {
		return err
	}
	if !has {
		if err := tx.Where("user_id = ?", cur.User.ID).Delete(&recoveryCode{}).Error; err != nil {
			return err
		}
	}
	return s.endOthers(tx, cur.User.ID, &cur.Session.ID)
}
