package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"rsc.io/qr"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// TOTP parameters (RFC 6238 with its defaults): HMAC-SHA1, six digits, 30-second steps, a
// 160-bit seed. Codes of one step before and after the current one are accepted.
const (
	totpStep   = 30
	totpDigits = 6
	seedBytes  = 20
	stateTTL   = 5 * time.Minute
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// hotp is RFC 4226's code for counter.
func hotp(seed []byte, counter uint64) string {
	m := hmac.New(sha1.New, seed)
	_ = binary.Write(m, binary.BigEndian, counter)
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

func totpStepAt(t time.Time) int64 { return t.Unix() / totpStep }

// matchStep returns the step among T-1, T, T+1 above after whose code is code, or -1.
func matchStep(seed []byte, code string, now time.Time, after int64) int64 {
	code = strings.ReplaceAll(code, " ", "")
	if len(code) != totpDigits {
		return -1
	}
	found := int64(-1)
	t := totpStepAt(now)
	for step := t - 1; step <= t+1; step++ {
		if step > after && subtle.ConstantTimeCompare([]byte(hotp(seed, uint64(step))), []byte(code)) == 1 && found < 0 {
			found = step
		}
	}
	return found
}

func totpAAD(userID uuid.UUID) []byte { return []byte("totp:" + userID.String()) }

// TOTPSetup is a new, not yet stored TOTP secret.
type TOTPSetup struct {
	Secret string `json:"secret"` // base32, for typing
	URI    string `json:"uri"`    // otpauth://
	QR     string `json:"qr"`     // data:image/png;base64,…
	State  string `json:"state"`  // sealed seed, bound to the session
}

type totpState struct {
	Seed    []byte    `json:"seed"`
	Session uuid.UUID `json:"session"`
}

func (s *Service) host() string {
	u, _ := url.Parse(s.cfg.BaseURL)
	return u.Hostname()
}

// BeginTOTP makes a new seed for the caller and stores nothing.
func (s *Service) BeginTOTP(ctx context.Context, cur *Current) (TOTPSetup, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&totpSecret{}).Where("user_id = ?", cur.User.ID).Count(&n).Error; err != nil {
		return TOTPSetup{}, err
	} else if n > 0 {
		return TOTPSetup{}, ErrTOTPExists
	}
	seed := make([]byte, seedBytes)
	_, _ = rand.Read(seed)
	secret := b32.EncodeToString(seed)
	host := s.host()
	uri := "otpauth://totp/" + url.PathEscape(host) + ":" + url.PathEscape(cur.User.Username) +
		"?" + url.Values{"secret": {secret}, "issuer": {host}}.Encode()
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return TOTPSetup{}, err
	}
	code.Scale = 4
	state, err := s.cfg.Keys.Seal("totp-enrol", totpState{Seed: seed, Session: cur.Session.ID}, stateTTL)
	if err != nil {
		return TOTPSetup{}, err
	}
	return TOTPSetup{
		Secret: secret, URI: uri, State: state,
		QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	}, nil
}

// ConfirmTOTP stores the seed of state once code is right for it. It returns the recovery codes
// when a set was issued (the user had no second factor), and then ends the user's other sessions.
func (s *Service) ConfirmTOTP(ctx context.Context, cur *Current, state, code string) ([]string, error) {
	var st totpState
	if err := s.cfg.Keys.Open("totp-enrol", state, &st); err != nil || st.Session != cur.Session.ID || len(st.Seed) != seedBytes {
		return nil, ErrInvalidState
	}
	step := matchStep(st.Seed, code, s.now(), -1)
	if step < 0 {
		return nil, ErrWrongCode
	}
	u := cur.User
	var codes []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&totpSecret{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
			return err
		} else if n > 0 {
			return ErrTOTPExists
		}
		first, err := HasSecondFactor(tx, u.ID)
		if err != nil {
			return err
		}
		row := totpSecret{UserID: u.ID, Secret: s.cfg.Keys.Encrypt(kek.TOTPSeed, st.Seed, totpAAD(u.ID)), LastStep: step, CreatedAt: s.ts()}
		if err := tx.Create(&row).Error; err != nil {
			return s.duplicate(ctx, err, &totpSecret{}, "user_id = ?", u.ID, ErrTOTPExists)
		}
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.totp.add", u.ID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		if !first {
			codes, err = s.firstFactor(tx, cur)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// duplicate turns an insert error into dup when a row matching where exists after all (a
// concurrent insert under a unique key).
func (s *Service) duplicate(ctx context.Context, err error, model any, where string, arg any, dup error) error {
	var n int64
	if s.db.WithContext(ctx).Model(model).Where(where, arg).Count(&n).Error == nil && n > 0 {
		return dup
	}
	return err
}

// firstFactor is what adding a user's first second factor does: a set of recovery codes, every
// other session of the user ended (design.md Decision 11) and every offline sign-in of the user to
// clients revoked, the current session's included.
func (s *Service) firstFactor(tx *gorm.DB, cur *Current) ([]string, error) {
	if err := tx.Where("user_id = ? AND id <> ?", cur.User.ID, cur.Session.ID).Delete(&Session{}).Error; err != nil {
		return nil, err
	}
	if err := s.credentialChanged(tx, cur.User.ID); err != nil {
		return nil, err
	}
	return s.issueRecoveryCodes(tx, cur.User)
}

// TOTPCreatedAt is when the user's TOTP secret was set up, nil when there is none.
func (s *Service) TOTPCreatedAt(ctx context.Context, userID uuid.UUID) (*time.Time, error) {
	var row totpSecret
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &row.CreatedAt, nil
}

// RemoveTOTP deletes the user's TOTP secret, and the recovery codes with the last factor.
func (s *Service) RemoveTOTP(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		res := tx.Where("user_id = ?", userID).Delete(&totpSecret{})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if err := s.dir.Record(tx, actor, "user.mfa.totp.remove", userID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		return factorRemoved(tx, userID)
	})
}

// checkTOTP accepts code for the user once: the step it matched is recorded by a conditional
// update, so that neither a replay nor a concurrent request is accepted again.
func (s *Service) checkTOTP(tx *gorm.DB, userID uuid.UUID, code string) (bool, error) {
	var row totpSecret
	err := tx.Where("user_id = ?", userID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	seed, err := s.cfg.Keys.Decrypt(kek.TOTPSeed, row.Secret, totpAAD(userID))
	if err != nil {
		return false, fmt.Errorf("totp secret of user %s: %w", userID, err)
	}
	step := matchStep(seed, code, s.now(), row.LastStep)
	if step < 0 {
		return false, nil
	}
	res := tx.Model(&totpSecret{}).Where("user_id = ? AND last_step < ?", userID, step).Update("last_step", step)
	return res.RowsAffected == 1, res.Error
}
