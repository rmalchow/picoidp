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

// ceremony is one of the places where a passkey answers (passkey-matrix design.md Decision 6).
type ceremony int

const (
	ceremonyRegister     ceremony = iota // My profile → Security → Add a passkey
	ceremonySecondFactor                 // /login/mfa: the pending sign-in's step and the step-up
	ceremonyPasswordless                 // "Sign in with a passkey" on /login
)

// need is the use an answer must have in c: sign-in for passwordless, at least second factor
// elsewhere (for registration: any use but none).
func (c ceremony) need() directory.PasskeyUse {
	if c == ceremonyPasswordless {
		return directory.UseSignIn
	}
	return directory.UseSecondFactor
}

// accepts reports whether an answer of kind k reaches c's need under pol's passkey uses.
func accepts(pol directory.SignInPolicy, k directory.PasskeyKind, c ceremony) bool {
	return pol.Use(k) >= c.need()
}

// anyKind are the candidates when no passkey is known yet (passwordless, registration): a
// security key and a synced passkey, by their backup-eligible flag.
var anyKind = []bool{false, true}

// kindOf is the kind of an answer of p: its stored backup-eligible flag, which go-webauthn holds
// equal to the answer's, and the answer's user verification (passkey-matrix design.md Decision 3).
func kindOf(p Passkey, uv bool) directory.PasskeyKind { return directory.KindOf(p.BackupEligible, uv) }

// verification is the user verification to request in c's options for candidates (passkeys by
// their backup-eligible flag) under pol (passkey-matrix design.md Decision 6); offered is false
// when no candidate reaches c's need even with user verification. twoFactors (passwordless sign-in
// for a target demanding a second factor, passkey-signin-mfa design.md Decision 1) treats every
// answer without user verification as not reaching the need, since it would count one factor:
// the request is then required; the offer is unchanged.
func verification(pol directory.SignInPolicy, candidates []bool, c ceremony, twoFactors bool) (v protocol.UserVerificationRequirement, offered bool) {
	anyWithout, allWithout := false, true
	for _, synced := range candidates {
		if !accepts(pol, directory.KindOf(synced, true), c) {
			continue
		}
		offered = true
		w := !twoFactors && accepts(pol, directory.KindOf(synced, false), c)
		anyWithout, allWithout = anyWithout || w, allWithout && w
	}
	switch {
	case !offered || !anyWithout:
		return protocol.VerificationRequired, offered
	case allWithout && c == ceremonySecondFactor:
		return protocol.VerificationDiscouraged, true
	default:
		return protocol.VerificationPreferred, true
	}
}

// PolicyOf gives the sign-in policy whose passkey uses govern a ceremony for the return target
// ret: that of the policy governing ret, the default's where none does (passkey-matrix design.md
// Decision 5). web provides it.
type PolicyOf func(ctx context.Context, ret string) (directory.SignInPolicy, error)

// newWebAuthn configures go-webauthn for the base host (mfa design.md Decision 8): the host name
// without port as RP ID, the URL as is as the one origin, discoverable credentials, no
// attestation. The configured user verification, required, is only a fail-closed default: every
// ceremony overrides it from the passkey uses that govern it, and one that forgot to would demand
// it. Without attestation, a passkey's kind is what the authenticator says of itself.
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
	keys  []Passkey // the stored rows of creds, in the same order
}

// key is the stored passkey of credential id, nil when the user has none such.
func (w waUser) key(id []byte) *Passkey {
	ck := credentialKey(id)
	for i := range w.keys {
		if w.keys[i].CredentialKey == ck {
			return &w.keys[i]
		}
	}
	return nil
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
		// UserVerified false: go-webauthn keeps the stored bit in the credential a login returns,
		// so any reader of that bit undercounts rather than overcounts (passkey-levels Decision 3).
		Flags:         webauthn.CredentialFlags{UserPresent: true, UserVerified: false, BackupEligible: p.BackupEligible, BackupState: p.BackupState},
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
	w := waUser{u: u, keys: keys}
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
// navigator.credentials.create) and their sealed state. Registration is governed by the default's
// passkey uses (passkey-matrix design.md Decision 5); ErrPasskeysOff where they accept none.
func (s *Service) BeginPasskeyRegistration(ctx context.Context, cur *Current) (*protocol.CredentialCreation, string, error) {
	pol, err := s.dir.PolicyFor(ctx, directory.DefaultSettingsID)
	if err != nil {
		return nil, "", err
	}
	v, offered := verification(pol, anyKind, ceremonyRegister, false)
	if !offered {
		return nil, "", ErrPasskeysOff
	}
	w, err := s.waUserOf(s.db.WithContext(ctx), cur.User)
	if err != nil {
		return nil, "", err
	}
	if len(w.creds) >= MaxPasskeys {
		return nil, "", ErrTooManyPasskeys
	}
	// WithAuthenticatorSelection replaces the whole struct: copy the configured one (resident key
	// required) and change only the user verification.
	sel := s.wa.Config.AuthenticatorSelection
	sel.UserVerification = v
	opts, data, err := s.wa.BeginRegistration(w, webauthn.WithAuthenticatorSelection(sel),
		webauthn.WithExclusions(webauthn.Credentials(w.creds).CredentialDescriptors()))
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
		s.passkeyRefused(ctx, "parse", cur.User.ID, err)
		return Passkey{}, nil, ErrPasskeyFailed
	}
	u := cur.User
	cred, err := s.wa.CreateCredential(waUser{u: u}, st.Data, parsed)
	if err != nil {
		s.passkeyRefused(ctx, "verify", u.ID, err)
		return Passkey{}, nil, ErrPasskeyFailed
	}
	// The default's passkey uses in force now, never those of the options (passkey-matrix
	// design.md Decision 5).
	pol, err := s.dir.PolicyFor(ctx, directory.DefaultSettingsID)
	if err != nil {
		return Passkey{}, nil, err
	}
	if k := directory.KindOf(cred.Flags.BackupEligible, cred.Flags.UserVerified); !accepts(pol, k, ceremonyRegister) {
		s.passkeyRefused(ctx, "policy", u.ID, fmt.Errorf("an answer of kind %s is not accepted by the default sign-in policy", k))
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

// Factors are the kinds of second factor a user has: never a secret, id or name.
type Factors struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// Any reports whether there is a second factor at all.
func (f Factors) Any() bool { return f.TOTP || f.Passkeys > 0 }

// SecondFactors reports, for each of the users, whether they have a TOTP secret and how many
// passkeys; a user without either is absent (the zero Factors).
func (s *Service) SecondFactors(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]Factors, error) {
	out := map[uuid.UUID]Factors{}
	if len(userIDs) == 0 {
		return out, nil
	}
	gdb := s.db.WithContext(ctx)
	var totp []uuid.UUID
	if err := gdb.Model(&totpSecret{}).Where("user_id IN ?", userIDs).Pluck("user_id", &totp).Error; err != nil {
		return nil, err
	}
	for _, id := range totp {
		out[id] = Factors{TOTP: true}
	}
	var keys []struct {
		UserID uuid.UUID
		N      int
	}
	if err := gdb.Model(&Passkey{}).Select("user_id, COUNT(*) AS n").Where("user_id IN ?", userIDs).Group("user_id").Scan(&keys).Error; err != nil {
		return nil, err
	}
	for _, k := range keys {
		f := out[k.UserID]
		f.Passkeys = k.N
		out[k.UserID] = f
	}
	return out, nil
}

type assertState struct {
	User    uuid.UUID            `json:"user,omitzero"`    // the pending sign-in's user; zero for /login
	Session uuid.UUID            `json:"session,omitzero"` // the stepped-up session (passkey-stepup)
	Data    webauthn.SessionData `json:"data"`
}

// PasskeyOptions are request options for navigator.credentials.get, as JSON, and their state.
type PasskeyOptions struct {
	JSON  string
	State string
}

func (s *Service) sealAssertion(purpose string, bind assertState, opts *protocol.CredentialAssertion, data *webauthn.SessionData) (PasskeyOptions, error) {
	b, err := json.Marshal(opts.Response)
	if err != nil {
		return PasskeyOptions{}, err
	}
	bind.Data = *data
	state, err := s.cfg.Keys.Seal(purpose, bind, stateTTL)
	return PasskeyOptions{JSON: string(b), State: state}, err
}

// LoginPasskeyOptions starts a discoverable passkey sign-in (no user known yet) under d, the
// demand of the sign-in page's return target: its policy's passkey uses decide what is offered,
// and user verification is required where d demands a second factor (passkey-signin-mfa
// design.md Decision 1). It is ErrPasskeyOff when the passkey uses let no kind of answer sign in.
func (s *Service) LoginPasskeyOptions(d Demand) (PasskeyOptions, error) {
	v, offered := verification(d.Policy, anyKind, ceremonyPasswordless, d.TwoFactors())
	if !offered {
		return PasskeyOptions{}, ErrPasskeyOff
	}
	opts, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(v))
	if err != nil {
		return PasskeyOptions{}, err
	}
	return s.sealAssertion("passkey-login", assertState{}, opts, data)
}

// secondFactorOptions are request options for u's passkeys whose answer with user verification
// reaches second factor under pol, sealed under purpose with bind; nil when there is none.
func (s *Service) secondFactorOptions(ctx context.Context, u directory.User, pol directory.SignInPolicy, purpose string, bind assertState) (*PasskeyOptions, error) {
	w, err := s.waUserOf(s.db.WithContext(ctx), u)
	if err != nil {
		return nil, err
	}
	q := waUser{u: u}
	var cands []bool
	for i, p := range w.keys {
		if accepts(pol, kindOf(p, true), ceremonySecondFactor) {
			q.creds, q.keys = append(q.creds, w.creds[i]), append(q.keys, p)
			cands = append(cands, p.BackupEligible)
		}
	}
	v, offered := verification(pol, cands, ceremonySecondFactor, false)
	if !offered {
		return nil, nil
	}
	opts, data, err := s.wa.BeginLogin(q, webauthn.WithUserVerification(v))
	if err != nil {
		return nil, err
	}
	po, err := s.sealAssertion(purpose, bind, opts, data)
	return &po, err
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
// a passkey of an active user, whose kind may sign in under the passkey uses of the demand
// demand gives for ret when the answer arrives, and whose session would meet that demand
// (passkey-signin-mfa design.md Decision 1). The outcome is a session, or for a user whose email
// is not verified the pending verification remembering ret. Every failure is ErrWrongCode.
func (s *Service) PasskeyLogin(ctx context.Context, state string, credential []byte, ret string, requester Requester, prevCookie string, demand DemandOf) (Outcome, error) {
	addr := AddrKey(requester.Addr)
	if err := s.admit(ctx, stepPasskey, "", addr, nil); err != nil {
		return Outcome{}, err
	}
	// found is the active user the answer names, once known: the target of a failure.
	var found directory.User
	wrong := func() (Outcome, error) {
		var target *directory.User
		if found.ID != uuid.Nil {
			target = &found
		}
		s.failed(ctx, stepPasskey, target, nil)
		return Outcome{}, ErrWrongCode
	}
	if len(credential) > maxCredential {
		return wrong()
	}
	var st assertState
	if err := s.cfg.Keys.Open("passkey-login", state, &st); err != nil {
		return wrong()
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return wrong()
	}
	gdb := s.db.WithContext(ctx)
	var w waUser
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
		w, err = s.waUserOf(gdb, u)
		return w, err
	}, st.Data, parsed)
	if err != nil {
		return wrong()
	}
	key := w.key(cred.ID)
	if key == nil {
		return wrong()
	}
	// The demand in force now, the stored kind and the UV flag of this answer, never the sealed
	// request (passkey-matrix design.md Decision 5): checked before anything is recorded. The
	// session about to be created must meet the demand (passkey-signin-mfa design.md Decision 1).
	d, err := demand(ctx, ret)
	if err != nil {
		return Outcome{}, err
	}
	uv := parsed.Response.AuthenticatorData.Flags.HasUserVerified()
	kind := kindOf(*key, uv)
	m := methods{AMR: "hwk", Passkeys: kind.String()}
	if uv {
		m.AMR = "hwk mfa"
	}
	if !accepts(d.Policy, kind, ceremonyPasswordless) || !d.Met(Session{AMR: m.AMR, Passkeys: m.Passkeys}) {
		return wrong()
	}
	if err := s.used(gdb, cred); errors.Is(err, ErrWrongCode) {
		return wrong()
	} else if err != nil {
		return Outcome{}, err
	}
	s.throttle.Succeeded("", addr)
	s.count(stepPasskey, "success")
	return s.finish(ctx, found, nil, m, ret, requester, prevCookie)
}

// checkPasskey verifies a passkey answer of user u to a state sealed under purpose with bind (the
// pending sign-in's user, or the stepped-up session), at the second-factor step under pol's
// passkey uses in force now. It returns the answer's kind; ok is false for any refusal.
func (s *Service) checkPasskey(ctx context.Context, u directory.User, purpose string, bind assertState, state string, credential []byte, pol directory.SignInPolicy) (kind directory.PasskeyKind, ok bool, err error) {
	if len(credential) > maxCredential {
		return 0, false, nil
	}
	var st assertState
	if err := s.cfg.Keys.Open(purpose, state, &st); err != nil || st.User != bind.User || st.Session != bind.Session {
		return 0, false, nil
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return 0, false, nil
	}
	gdb := s.db.WithContext(ctx)
	w, err := s.waUserOf(gdb, u)
	if err != nil {
		return 0, false, err
	}
	cred, err := s.wa.ValidateLogin(w, st.Data, parsed)
	if err != nil {
		return 0, false, nil
	}
	key := w.key(cred.ID)
	if key == nil {
		return 0, false, nil
	}
	kind = kindOf(*key, parsed.Response.AuthenticatorData.Flags.HasUserVerified())
	if !accepts(pol, kind, ceremonySecondFactor) {
		return 0, false, nil
	}
	if err := s.used(gdb, cred); errors.Is(err, ErrWrongCode) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, fmt.Errorf("passkey use not recorded: %w", err)
	}
	return kind, true, nil
}

// passkeyRefused logs why go-webauthn refused a registration answer. Its errors name the check
// that failed (origin, RP ID hash, flags, challenge) and carry no key material.
func (s *Service) passkeyRefused(ctx context.Context, step string, userID uuid.UUID, err error) {
	var pe *protocol.Error
	if errors.As(err, &pe) {
		s.log.WarnContext(ctx, "passkey registration refused", "step", step, "user_id", userID, "error", pe.Details, "info", pe.DevInfo)
		return
	}
	s.log.WarnContext(ctx, "passkey registration refused", "step", step, "user_id", userID, "error", err)
}
