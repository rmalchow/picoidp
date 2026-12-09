//go:build !release

package auth

import (
	"context"
	"crypto/rand"

	"github.com/go-webauthn/webauthn/protocol"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// Direct enrolment for tests (profile-show-remove design.md): users add factors only in the
// sign-in flow (enrol.go), and no endpoint calls these. They store a factor as the flow's
// enrolment stores it, recovery codes for a first second factor included, but outside a flow and
// without ending any session, so that a test can give a signed-in user a factor in one line. The
// release build (-tags release: deployment/Dockerfile, backend/scripts/check.sh) leaves them out.

// AddTOTPForTest stores a new TOTP secret for u, its current step counted as used, and returns
// the secret in base32 and the recovery codes issued with a first second factor.
func (s *Service) AddTOTPForTest(ctx context.Context, u directory.User) (string, []string, error) {
	seed := make([]byte, seedBytes)
	_, _ = rand.Read(seed)
	var codes []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		has, err := HasSecondFactor(tx, u.ID)
		if err != nil {
			return err
		}
		row := totpSecret{UserID: u.ID, Secret: s.cfg.Keys.Encrypt(kek.TOTPSeed, seed, totpAAD(u.ID)), LastStep: totpStepAt(s.now()), CreatedAt: s.ts()}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.totp.add", u.ID, directory.KindUser, nil, nil); err != nil {
			return err
		}
		if !has {
			codes, err = s.issueRecoveryCodes(tx, u)
		}
		return err
	})
	return b32.EncodeToString(seed), codes, err
}

// AddPasskeyForTest registers a passkey named name for u with the answer register gives to the
// registration options, and returns it with the recovery codes issued with a first second factor.
func (s *Service) AddPasskeyForTest(ctx context.Context, u directory.User, name string, register func(*protocol.CredentialCreation) []byte) (Passkey, []string, error) {
	opts, state, err := s.beginRegistration(ctx, u, registerState{}, uvRegister)
	if err != nil {
		return Passkey{}, nil, err
	}
	p, _, err := s.verifyRegistration(ctx, u, registerState{}, name, state, register(opts))
	if err != nil {
		return Passkey{}, nil, err
	}
	var codes []string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		first, err := s.storePasskey(ctx, tx, u, p)
		if err != nil || !first {
			return err
		}
		codes, err = s.issueRecoveryCodes(tx, u)
		return err
	})
	return p, codes, err
}
