package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// password is SEED_PASSWORD with a hasher under the idp's pepper: every seeded person and every
// direct member of admins (the bootstrap admin) gets it, and their email is marked verified, so
// a demo can sign in without mail round trips. nil: nobody gets a password.
type password struct {
	value  string
	hasher *auth.Hasher
}

// minPassword is the coming rule's minimum (8), stricter than today's auth.MinPasswordLen.
const minPassword = 8

// newPassword pairs SEED_PASSWORD with IDP_PASSWORD_PEPPER, decoded as the idp decodes it.
func newPassword(value, pepper string) (*password, error) {
	if value == "" {
		return nil, nil
	}
	p := decodePepper(pepper)
	if p == nil {
		return nil, errors.New("SEED_PASSWORD needs IDP_PASSWORD_PEPPER, the idp's own (base64 of at least 32 bytes)")
	}
	return &password{value: value, hasher: auth.NewHasher(p, nil)}, nil
}

// decodePepper mirrors internal/config: standard or URL-safe base64, padded or not, ≥ 32 bytes.
func decodePepper(v string) []byte {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(v); err == nil && len(b) >= 32 {
			return b
		}
	}
	return nil
}

// check applies the coming password rule for one user: at least 8 characters, at most
// auth.MaxPasswordLen, and not the username, the email or the email's local part (ignoring case).
// The message never quotes the password.
func (p *password) check(username, email string) error {
	switch n := utf8.RuneCountInString(p.value); {
	case n < minPassword:
		return fmt.Errorf("SEED_PASSWORD must be at least %d characters long", minPassword)
	case n > auth.MaxPasswordLen:
		return fmt.Errorf("SEED_PASSWORD must be at most %d characters long", auth.MaxPasswordLen)
	}
	local, _, _ := strings.Cut(email, "@")
	for _, v := range []string{username, email, local} {
		if v != "" && strings.EqualFold(p.value, v) {
			return fmt.Errorf("SEED_PASSWORD must not equal the username, the email or the email's local part of user %s", username)
		}
	}
	return nil
}

// credential is the seed's view of a users row's password hash (auth's is unexported).
type credential struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"`
	PasswordHash *string   `gorm:"column:password_hash"`
}

func (credential) TableName() string { return "users" }

// adminMembers are the users directly in the group admins: the bootstrap admin, and whoever else.
func (s *seeder) adminMembers(admins uuid.UUID) ([]directory.User, error) {
	var us []directory.User
	err := s.gdb.WithContext(s.ctx).Where("id IN (?)",
		s.gdb.Model(&directory.Membership{}).Select("member_user_id").Where("group_id = ? AND member_user_id IS NOT NULL", admins)).
		Order("username_key").Find(&us).Error
	return us, err
}

// checkPasswords refuses the password before anything is written if it fails the rule for any
// user it would be set on: the seeded people (as they are, or as they will be) and the admins.
func (s *seeder) checkPasswords(admins []directory.User) error {
	for _, p := range s.people() {
		email := p.username + "@" + s.domain
		if u, err := s.dir.UserByLogin(s.ctx, p.username); err == nil {
			email = u.Email
		} else if !errors.Is(err, directory.ErrNotFound) {
			return err
		}
		if err := s.pw.check(p.username, email); err != nil {
			return err
		}
	}
	for _, u := range admins {
		if err := s.pw.check(u.Username, u.Email); err != nil {
			return err
		}
	}
	return nil
}

// setPassword gives u the password and marks its email verified, unless both hold already.
func (s *seeder) setPassword(u directory.User) error {
	var c credential
	if err := s.gdb.WithContext(s.ctx).Where("id = ?", u.ID).Take(&c).Error; err != nil {
		return err
	}
	same := false
	if c.PasswordHash != nil {
		ok, rehash, _ := s.pw.hasher.Verify(s.ctx, s.pw.value, *c.PasswordHash)
		same = ok && !rehash
	}
	if same && u.EmailVerified {
		s.existing++
		return nil
	}
	err := s.gdb.WithContext(s.ctx).Transaction(func(tx *gorm.DB) error {
		if !same {
			h, err := s.pw.hasher.Hash(s.ctx, s.pw.value)
			if err != nil {
				return err
			}
			if err := tx.Model(&credential{}).Where("id = ?", u.ID).Update("password_hash", h).Error; err != nil {
				return err
			}
			if err := s.dir.Record(tx, directory.System, "user.password.set", u.ID, directory.KindUser, nil, map[string]any{"via": "seed"}); err != nil {
				return err
			}
		}
		if !u.EmailVerified {
			if err := tx.Model(&directory.User{}).Where("id = ?", u.ID).Update("email_verified", true).Error; err != nil {
				return err
			}
			return s.dir.Record(tx, directory.System, "user.email.verified", u.ID, directory.KindUser, nil,
				map[string]any{"username": u.Username, "via": "seed"})
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.made("password for %s", u.Username)
	return nil
}
