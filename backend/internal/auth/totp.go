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

// TOTPUsedAt is a TOTP secret's last use: the start of its last accepted step, nil while that step
// is the enrolment's. Enrolment accepts at most the step after the one it ran in, and later codes
// only later steps (last-use-timestamps design.md Decision 2).
func TOTPUsedAt(lastStep int64, created time.Time) *time.Time {
	if lastStep <= totpStepAt(created)+1 {
		return nil
	}
	t := time.Unix(lastStep*totpStep, 0).UTC()
	return &t
}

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
	Flow    uuid.UUID `json:"flow"`             // the sign-in flow's enrolment: the flow
	Session uuid.UUID `json:"session,omitzero"` // My profile's: the session (profile-factors)
}

func (s *Service) host() string {
	u, _ := url.Parse(s.cfg.BaseURL)
	return u.Hostname()
}

// newTOTP makes a new seed for u, sealed with bind (its flow).
func (s *Service) newTOTP(u directory.User, bind totpState) (TOTPSetup, error) {
	bind.Seed = make([]byte, seedBytes)
	_, _ = rand.Read(bind.Seed)
	state, err := s.cfg.Keys.Seal("totp-enrol", bind, stateTTL)
	if err != nil {
		return TOTPSetup{}, err
	}
	return s.totpSetup(u, bind.Seed, state)
}

// totpSetup is the set-up of seed for u: its key, URI and QR code, with its sealed state.
func (s *Service) totpSetup(u directory.User, seed []byte, state string) (TOTPSetup, error) {
	secret := b32.EncodeToString(seed)
	host := s.host()
	uri := "otpauth://totp/" + url.PathEscape(host) + ":" + url.PathEscape(u.Username) +
		"?" + url.Values{"secret": {secret}, "issuer": {host}}.Encode()
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return TOTPSetup{}, err
	}
	code.Scale = 4
	return TOTPSetup{
		Secret: secret, URI: uri, State: state,
		QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	}, nil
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

// RemoveTOTP deletes the TOTP secret of cur's user from My profile, and the recovery codes with
// the last second factor, as RemovePasskey does.
func (s *Service) RemoveTOTP(ctx context.Context, cur *Current) error {
	if !s.Proved(cur) {
		return ErrProofRequired
	}
	u, removed := cur.User, false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		res := tx.Where("user_id = ?", u.ID).Delete(&totpSecret{})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		removed = true
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.totp.remove", u.ID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		return s.factorRemoved(tx, cur)
	})
	if err == nil && removed {
		s.SettingsChanged(u, "")
	}
	return err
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
