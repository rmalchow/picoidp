package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// MaxPasskeys is the most passkeys one user may register.
const MaxPasskeys = 20

// newWebAuthn configures go-webauthn for the base host (design.md Decision 8): the host name
// without port as RP ID, the URL as is as the one origin, discoverable credentials, user
// verification always required, no attestation.
func newWebAuthn(publicURL string) (*webauthn.WebAuthn, error) {
	u, err := url.Parse(publicURL)
	if err != nil {
		return nil, err
	}
	return webauthn.New(&webauthn.Config{
		RPID:          u.Hostname(),
		RPDisplayName: u.Hostname(),
		RPOrigins:     []string{publicURL},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		},
		AttestationPreference: protocol.PreferNoAttestation,
		// Extension outputs a password manager adds unasked are of no interest; refusing them
		// would refuse the passkey.
		ExtensionsUnsolicitedOutputPolicy: protocol.UnsolicitedOutputPolicyIgnore,
	})
}

// waUser is a directory user with their passkeys, as go-webauthn sees them.
type waUser struct {
	u     directory.User
	creds []webauthn.Credential
}

func (w waUser) WebAuthnID() []byte { return w.u.ID[:] }
func (w waUser) WebAuthnName() string {
	return w.u.Username
}
func (w waUser) WebAuthnDisplayName() string {
	if w.u.DisplayName != "" {
		return w.u.DisplayName
	}
	return w.u.Username
}
func (w waUser) WebAuthnCredentials() []webauthn.Credential { return w.creds }

func credentialOf(p Passkey) webauthn.Credential {
	id, _ := base64.RawURLEncoding.DecodeString(p.CredentialID)
	var tr []protocol.AuthenticatorTransport
	for t := range strings.SplitSeq(p.Transports, ",") {
		if t != "" {
			tr = append(tr, protocol.AuthenticatorTransport(t))
		}
	}
	return webauthn.Credential{
		ID: id, PublicKey: p.PublicKey, Transport: tr,
		Flags:         webauthn.CredentialFlags{UserPresent: true, UserVerified: true, BackupEligible: p.BackupEligible, BackupState: p.BackupState},
		Authenticator: webauthn.Authenticator{SignCount: uint32(p.SignCount)},
	}
}

func credentialKey(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// Passkeys lists the user's passkeys, oldest first.
func (s *Service) Passkeys(ctx context.Context, userID uuid.UUID) ([]Passkey, error) {
	return passkeysOf(s.db.WithContext(ctx), userID)
}

func passkeysOf(tx *gorm.DB, userID uuid.UUID) ([]Passkey, error) {
	var out []Passkey
	err := tx.Where("user_id = ?", userID).Order("created_at, id").Find(&out).Error
	return out, err
}

func (s *Service) waUserOf(tx *gorm.DB, u directory.User) (waUser, error) {
	keys, err := passkeysOf(tx, u.ID)
	if err != nil {
		return waUser{}, err
	}
	w := waUser{u: u}
	for _, p := range keys {
		w.creds = append(w.creds, credentialOf(p))
	}
	return w, nil
}

// CheckPasskeyName validates a passkey's name: 1 to 64 characters, no control characters.
func CheckPasskeyName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > 64 || !utf8.ValidString(name) || strings.TrimSpace(name) == "" ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return &directory.InvalidError{Field: "name", Reason: "must be 1 to 64 characters without control characters"}
	}
	return nil
}

type registerState struct {
	Session uuid.UUID            `json:"session"`
	Data    webauthn.SessionData `json:"data"`
}

// BeginPasskeyRegistration returns the registration options for the caller (to be passed to
// navigator.credentials.create) and their sealed state.
func (s *Service) BeginPasskeyRegistration(ctx context.Context, cur *Current) (*protocol.CredentialCreation, string, error) {
	w, err := s.waUserOf(s.db.WithContext(ctx), cur.User)
	if err != nil {
		return nil, "", err
	}
	if len(w.creds) >= MaxPasskeys {
		return nil, "", ErrTooManyPasskeys
	}
	opts, data, err := s.wa.BeginRegistration(w, webauthn.WithExclusions(webauthn.Credentials(w.creds).CredentialDescriptors()))
	if err != nil {
		return nil, "", err
	}
	state, err := s.cfg.Keys.Seal("passkey-register", registerState{Session: cur.Session.ID, Data: *data}, stateTTL)
	return opts, state, err
}

// FinishPasskeyRegistration verifies the browser's answer to state and stores the passkey. It
// returns the recovery codes when a set was issued (the user had no second factor), and then
// ends the user's other sessions.
func (s *Service) FinishPasskeyRegistration(ctx context.Context, cur *Current, name, state string, credential []byte) (Passkey, []string, error) {
	if err := CheckPasskeyName(name); err != nil {
		return Passkey{}, nil, err
	}
	var st registerState
	if err := s.cfg.Keys.Open("passkey-register", state, &st); err != nil || st.Session != cur.Session.ID {
		return Passkey{}, nil, ErrInvalidState
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		s.passkeyRefused("parse", cur.User.ID, err)
		return Passkey{}, nil, ErrPasskeyFailed
	}
	u := cur.User
	cred, err := s.wa.CreateCredential(waUser{u: u}, st.Data, parsed)
	if err != nil {
		s.passkeyRefused("verify", u.ID, err)
		return Passkey{}, nil, ErrPasskeyFailed
	}
	tr := make([]string, 0, len(cred.Transport))
	for _, t := range cred.Transport {
		tr = append(tr, string(t))
	}
	p := Passkey{
		ID: uuid.Must(uuid.NewV7()), UserID: u.ID, Name: name,
		CredentialID: base64.RawURLEncoding.EncodeToString(cred.ID), CredentialKey: credentialKey(cred.ID),
		PublicKey: cred.PublicKey, SignCount: int64(cred.Authenticator.SignCount), Transports: strings.Join(tr, ","),
		BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState, CreatedAt: s.ts(),
	}
	var codes []string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Passkey{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
			return err
		} else if n >= MaxPasskeys {
			return ErrTooManyPasskeys
		}
		has, err := HasSecondFactor(tx, u.ID)
		if err != nil {
			return err
		}
		if err := tx.Create(&p).Error; err != nil {
			return s.duplicate(ctx, err, &Passkey{}, "credential_key = ?", p.CredentialKey, ErrPasskeyFailed)
		}
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.passkey.add", u.ID, directory.KindUser, nil,
			map[string]any{"passkey": p.ID.String(), "name": p.Name}); err != nil {
			return err
		}
		if !has {
			codes, err = s.firstFactor(tx, cur)
		}
		return err
	})
	if err != nil {
		return Passkey{}, nil, err
	}
	return p, codes, nil
}

// RenamePasskey renames one of the user's passkeys; another user's is ErrNotFound.
func (s *Service) RenamePasskey(ctx context.Context, actor directory.Actor, userID, id uuid.UUID, name string) (Passkey, error) {
	if err := CheckPasskeyName(name); err != nil {
		return Passkey{}, err
	}
	var p Passkey
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Passkey{}).Where("id = ? AND user_id = ?", id, userID).Update("name", name)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNotFound
		}
		if err := tx.Where("id = ?", id).Take(&p).Error; err != nil {
			return err
		}
		return s.dir.Record(tx, actor, "user.mfa.passkey.rename", userID, directory.KindUser, nil,
			map[string]any{"passkey": id.String(), "name": name})
	})
	return p, err
}

// RemovePasskey deletes one of the user's passkeys, and the recovery codes with the last
// factor. Another user's passkey is left alone, without an error.
func (s *Service) RemovePasskey(ctx context.Context, actor directory.Actor, userID, id uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		var p Passkey
		err := tx.Where("id = ? AND user_id = ?", id, userID).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", id, userID).Delete(&Passkey{}).Error; err != nil {
			return err
		}
		if err := s.dir.Record(tx, actor, "user.mfa.passkey.remove", userID, directory.KindUser, nil,
			map[string]any{"passkey": id.String(), "name": p.Name}); err != nil {
			return err
		}
		return factorRemoved(tx, userID)
	})
}

// RemoveSecondFactors deletes the user's TOTP secret, every passkey and the recovery codes in one
// transaction, on behalf of an administrator (actor), recording each removal as the user's own
// removal would be recorded.
func (s *Service) RemoveSecondFactors(ctx context.Context, actor directory.Actor, userID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, userID); err != nil {
			return err
		}
		res := tx.Where("user_id = ?", userID).Delete(&totpSecret{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			if err := s.dir.Record(tx, actor, "user.mfa.totp.remove", userID, directory.KindUser, nil, nil); err != nil {
				return err
			}
		}
		ps, err := passkeysOf(tx, userID)
		if err != nil {
			return err
		}
		for _, p := range ps {
			if err := tx.Where("id = ?", p.ID).Delete(&Passkey{}).Error; err != nil {
				return err
			}
			if err := s.dir.Record(tx, actor, "user.mfa.passkey.remove", userID, directory.KindUser, nil,
				map[string]any{"passkey": p.ID.String(), "name": p.Name}); err != nil {
				return err
			}
		}
		return tx.Where("user_id = ?", userID).Delete(&recoveryCode{}).Error
	})
}

// SecondFactors reports, for each of the users, whether they have a TOTP secret or a passkey.
func (s *Service) SecondFactors(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(userIDs) == 0 {
		return out, nil
	}
	for _, m := range []any{&totpSecret{}, &Passkey{}} {
		var ids []uuid.UUID
		if err := s.db.WithContext(ctx).Model(m).Where("user_id IN ?", userIDs).Distinct().Pluck("user_id", &ids).Error; err != nil {
			return nil, err
		}
		for _, id := range ids {
			out[id] = true
		}
	}
	return out, nil
}

type assertState struct {
	User uuid.UUID            `json:"user,omitzero"` // the pending sign-in's user; zero for /login
	Data webauthn.SessionData `json:"data"`
}

// PasskeyOptions are request options for navigator.credentials.get, as JSON, and their state.
type PasskeyOptions struct {
	JSON  string
	State string
}

func (s *Service) sealAssertion(purpose string, user uuid.UUID, opts *protocol.CredentialAssertion, data *webauthn.SessionData) (PasskeyOptions, error) {
	b, err := json.Marshal(opts.Response)
	if err != nil {
		return PasskeyOptions{}, err
	}
	state, err := s.cfg.Keys.Seal(purpose, assertState{User: user, Data: *data}, stateTTL)
	return PasskeyOptions{JSON: string(b), State: state}, err
}

// LoginPasskeyOptions starts a discoverable passkey sign-in (no user known yet).
func (s *Service) LoginPasskeyOptions() (PasskeyOptions, error) {
	opts, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return PasskeyOptions{}, err
	}
	return s.sealAssertion("passkey-login", uuid.Nil, opts, data)
}

// used records an accepted assertion on the passkey row: counter, backup state, last use. An
// answer that looks cloned is refused.
func (s *Service) used(tx *gorm.DB, cred *webauthn.Credential) error {
	if cred.Authenticator.CloneWarning {
		return ErrWrongCode
	}
	return tx.Model(&Passkey{}).Where("credential_key = ?", credentialKey(cred.ID)).Updates(map[string]any{
		"sign_count": int64(cred.Authenticator.SignCount), "backup_state": cred.Flags.BackupState, "last_used_at": s.ts(),
	}).Error
}

// PasskeyLogin signs in with a passkey alone: the answer to a state of LoginPasskeyOptions from
// a passkey of an active user. Every failure is ErrWrongCode.
func (s *Service) PasskeyLogin(ctx context.Context, state string, credential []byte, client Client, prevCookie string) (string, error) {
	addr := AddrKey(client.Addr)
	if wait := s.throttle.Attempt("", addr, s.now()); wait > 0 {
		return "", &ThrottledError{wait}
	}
	var st assertState
	if err := s.cfg.Keys.Open("passkey-login", state, &st); err != nil {
		return "", ErrWrongCode
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return "", ErrWrongCode
	}
	gdb := s.db.WithContext(ctx)
	var found directory.User
	_, cred, err := s.wa.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		id, err := uuid.FromBytes(handle)
		if err != nil {
			return nil, ErrWrongCode
		}
		u, err := s.dir.User(ctx, id)
		if err != nil || !u.Active(s.now()) {
			return nil, ErrWrongCode
		}
		found = u
		return s.waUserOf(gdb, u)
	}, st.Data, parsed)
	if err != nil {
		return "", ErrWrongCode
	}
	if err := s.used(gdb, cred); err != nil {
		return "", err
	}
	s.throttle.Succeeded("", addr)
	return s.completeLogin(ctx, found, nil, "hwk mfa", client, prevCookie)
}

// checkPasskey verifies a passkey answer at the second-factor step for user u.
func (s *Service) checkPasskey(ctx context.Context, u directory.User, state string, credential []byte) (bool, error) {
	var st assertState
	if err := s.cfg.Keys.Open("passkey-mfa", state, &st); err != nil || st.User != u.ID {
		return false, nil
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return false, nil
	}
	gdb := s.db.WithContext(ctx)
	w, err := s.waUserOf(gdb, u)
	if err != nil {
		return false, err
	}
	cred, err := s.wa.ValidateLogin(w, st.Data, parsed)
	if err != nil {
		return false, nil
	}
	if err := s.used(gdb, cred); errors.Is(err, ErrWrongCode) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("passkey use not recorded: %w", err)
	}
	return true, nil
}

// passkeyRefused logs why go-webauthn refused a registration answer. Its errors name the check
// that failed (origin, RP ID hash, flags, challenge) and carry no key material.
func (s *Service) passkeyRefused(step string, userID uuid.UUID, err error) {
	var pe *protocol.Error
	if errors.As(err, &pe) {
		s.log.Warn("passkey registration refused", "step", step, "user_id", userID, "error", pe.Details, "info", pe.DevInfo)
		return
	}
	s.log.Warn("passkey registration refused", "step", step, "user_id", userID, "error", err)
}
