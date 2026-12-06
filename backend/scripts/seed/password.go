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
// a demo can sign in without mail round trips. SEED_PASSWORD_<USERNAME> (the username upper-cased)
// gives that one user its own password instead. nil: nobody gets a password.
type password struct {
	value  string
	own    map[string]string // lower-cased username → its own password
	hasher *auth.Hasher
}

// overridePrefix starts the per-user variables, e.g. SEED_PASSWORD_ALICE.
const overridePrefix = "SEED_PASSWORD_"

// overrides reads SEED_PASSWORD_<USERNAME> from environ ("KEY=value" entries), keyed by the
// lower-cased username; empty values are ignored.
func overrides(environ []string) map[string]string {
	own := map[string]string{}
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		if name, ok := strings.CutPrefix(k, overridePrefix); ok && name != "" && v != "" {
			own[strings.ToLower(name)] = v
		}
	}
	return own
}

// of is the password user username gets.
func (p *password) of(username string) string {
	if v, ok := p.own[strings.ToLower(username)]; ok {
		return v
	}
	return p.value
}

// name is the variable a user's password comes from, for messages.
func (p *password) name(username string) string {
	if _, ok := p.own[strings.ToLower(username)]; ok {
		return overridePrefix + strings.ToUpper(username)
	}
	return "SEED_PASSWORD"
}

// minPassword is the coming rule's minimum (8), stricter than today's auth.MinPasswordLen.
const minPassword = 8

// newPassword pairs SEED_PASSWORD (and the per-user overrides, which need it) with
// IDP_PASSWORD_PEPPER, decoded as the idp decodes it.
func newPassword(value string, own map[string]string, pepper string) (*password, error) {
	if value == "" {
		if len(own) > 0 {
			return nil, errors.New("SEED_PASSWORD_<USERNAME> needs SEED_PASSWORD for everyone else")
		}
		return nil, nil
	}
	p := decodePepper(pepper)
	if p == nil {
		return nil, errors.New("SEED_PASSWORD needs IDP_PASSWORD_PEPPER, the idp's own (base64 of at least 32 bytes)")
	}
	return &password{value: value, own: own, hasher: auth.NewHasher(p, nil)}, nil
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
	value, name := p.of(username), p.name(username)
	switch n := utf8.RuneCountInString(value); {
	case n < minPassword:
		return fmt.Errorf("%s must be at least %d characters long", name, minPassword)
	case n > auth.MaxPasswordLen:
		return fmt.Errorf("%s must be at most %d characters long", name, auth.MaxPasswordLen)
	}
	local, _, _ := strings.Cut(email, "@")
	for _, v := range []string{username, email, local} {
		if v != "" && strings.EqualFold(value, v) {
			return fmt.Errorf("%s must not equal the username, the email or the email's local part of user %s", name, username)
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
	targets := map[string]bool{}
	for _, p := range s.people() {
		targets[strings.ToLower(p.username)] = true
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
		targets[strings.ToLower(u.Username)] = true
		if err := s.pw.check(u.Username, u.Email); err != nil {
			return err
		}
	}
	// An override for nobody the seed sets a password on is a typo: refuse rather than ignore it.
	for name := range s.pw.own {
		if !targets[name] {
			return fmt.Errorf("%s%s names no seeded person and no member of admins", overridePrefix, strings.ToUpper(name))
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
		ok, rehash, _ := s.pw.hasher.Verify(s.ctx, s.pw.of(u.Username), *c.PasswordHash)
		same = ok && !rehash
	}
	if same && u.EmailVerified {
		s.existing++
		return nil
	}
	err := s.gdb.WithContext(s.ctx).Transaction(func(tx *gorm.DB) error {
		if !same {
			h, err := s.pw.hasher.Hash(s.ctx, s.pw.of(u.Username))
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
