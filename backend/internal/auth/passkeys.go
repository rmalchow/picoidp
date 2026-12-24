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
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// MaxPasskeys is the most passkeys one user may register.
const MaxPasskeys = 20

// kindOf is the kind of an answer of p: its stored backup-eligible flag, which go-webauthn holds
// equal to the answer's, and the answer's user verification. Only the sign-in event records it.
func kindOf(p Passkey, uv bool) directory.PasskeyKind { return directory.KindOf(p.BackupEligible, uv) }

// The user verification each ceremony requests (one-sign-in-setting design.md Decision 6): a
// passkey sign-in without a password needs it, since it counts as both factors; at the second
// step after the password any passkey counts, so it is not asked for (discouraged: a key with a
// PIN is touched, not asked its PIN every time; passkey-uv-discouraged design.md); a registration
// prefers it, so that a key with a PIN can later sign in alone.
// Where the target's requirement asks user verification of a passkey (sign-in-requirement
// design.md Decision 7), the second-factor step prefers it (uvSecondFactorAsked: a PIN-less key
// still answers by touch and the enrolment step then offers what counts), while the step-up and
// registration require it.
const (
	uvPasswordless      = protocol.VerificationRequired
	uvSecondFactor      = protocol.VerificationDiscouraged
	uvSecondFactorAsked = protocol.VerificationPreferred
	uvStepUp            = protocol.VerificationDiscouraged
	uvRegister          = protocol.VerificationPreferred
)

// verified reports a passkey answer of kind k that carried user verification.
func verified(k directory.PasskeyKind) bool {
	return k == directory.KindKeyUV || k == directory.KindSyncedUV
}

// newWebAuthn configures go-webauthn for the base host (mfa design.md Decision 8): the host name
// without port as RP ID, the URL as is as the one origin, discoverable credentials, no
// attestation. The configured user verification, required, is only a fail-closed default: every
// ceremony overrides it, and one that forgot to would demand it.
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
		return &directory.InvalidError{Field: "name", Code: "name", Reason: "must be 1 to 64 characters without control characters"}
	}
	return nil
}

type registerState struct {
	Flow    uuid.UUID            `json:"flow,omitzero"`    // the sign-in flow's enrolment: the flow
	Session uuid.UUID            `json:"session,omitzero"` // My profile's: the session (profile-factors)
	Data    webauthn.SessionData `json:"data"`
}

// beginRegistration is the registration options for u and their state, sealed with bind.
func (s *Service) beginRegistration(ctx context.Context, u directory.User, bind registerState, uv protocol.UserVerificationRequirement) (*protocol.CredentialCreation, string, error) {
	w, err := s.waUserOf(s.db.WithContext(ctx), u)
	if err != nil {
		return nil, "", err
	}
	if len(w.creds) >= MaxPasskeys {
		return nil, "", ErrTooManyPasskeys
	}
	// WithAuthenticatorSelection replaces the whole struct: copy the configured one (resident key
	// required) and change only the user verification.
	sel := s.wa.Config.AuthenticatorSelection
	sel.UserVerification = uv
	opts, data, err := s.wa.BeginRegistration(w, webauthn.WithAuthenticatorSelection(sel),
		webauthn.WithExclusions(webauthn.Credentials(w.creds).CredentialDescriptors()))
	if err != nil {
		return nil, "", err
	}
	bind.Data = *data
	state, err := s.cfg.Keys.Seal("passkey-register", bind, stateTTL)
	return opts, state, err
}

// verifyRegistration checks a registration answer of u to a state sealed with bind (its flow) and returns the passkey to store and whether the answer carried user verification.
func (s *Service) verifyRegistration(ctx context.Context, u directory.User, bind registerState, name, state string, credential []byte) (Passkey, bool, error) {
	if err := CheckPasskeyName(name); err != nil {
		return Passkey{}, false, err
	}
	var st registerState
	if err := s.cfg.Keys.Open("passkey-register", state, &st); err != nil || st.Flow != bind.Flow || st.Session != bind.Session {
		return Passkey{}, false, ErrInvalidState
	}
	if len(credential) > maxCredential {
		return Passkey{}, false, ErrPasskeyFailed
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		s.passkeyRefused(ctx, "parse", u.ID, err)
		return Passkey{}, false, ErrPasskeyFailed
	}
	cred, err := s.wa.CreateCredential(waUser{u: u}, st.Data, parsed)
	if err != nil {
		s.passkeyRefused(ctx, "verify", u.ID, err)
		return Passkey{}, false, ErrPasskeyFailed
	}
	tr := make([]string, 0, len(cred.Transport))
	for _, t := range cred.Transport {
		tr = append(tr, string(t))
	}
	uv := parsed.Response.AttestationObject.AuthData.Flags.HasUserVerified()
	return Passkey{
		ID: uuid.Must(uuid.NewV7()), UserID: u.ID, Name: name,
		CredentialID: base64.RawURLEncoding.EncodeToString(cred.ID), CredentialKey: credentialKey(cred.ID),
		PublicKey: cred.PublicKey, SignCount: int64(cred.Authenticator.SignCount), Transports: strings.Join(tr, ","),
		BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState, UserVerified: uv, CreatedAt: s.ts(),
	}, uv, nil
}

// storePasskey stores p for u within MaxPasskeys and records it, in tx, whose caller locked the
// user. first reports that u had no second factor before.
func (s *Service) storePasskey(ctx context.Context, tx *gorm.DB, u directory.User, p Passkey) (first bool, err error) {
	var n int64
	if err := tx.Model(&Passkey{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
		return false, err
	} else if n >= MaxPasskeys {
		return false, ErrTooManyPasskeys
	}
	has, err := HasSecondFactor(tx, u.ID)
	if err != nil {
		return false, err
	}
	if err := tx.Create(&p).Error; err != nil {
		return false, s.duplicate(ctx, err, &Passkey{}, "credential_key = ?", p.CredentialKey, ErrPasskeyFailed)
	}
	return !has, s.dir.Record(tx, actorOf(u), "user.mfa.passkey.add", u.ID, directory.KindUser, nil,
		map[string]any{"passkey": p.ID.String(), "name": p.Name})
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

// RemovePasskey deletes one of cur's user's passkeys from My profile, and the recovery codes
// with the last second factor. It needs a recent proof (ErrProofRequired otherwise). In the same
// transaction the user's other sessions, every sign-in made with offline_access and the user's
// mail codes end; the user is then mailed. Another user's passkey is left alone, without an error.
func (s *Service) RemovePasskey(ctx context.Context, cur *Current, id uuid.UUID) error {
	if !s.Proved(cur) {
		return ErrProofRequired
	}
	u, removed := cur.User, false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, u.ID); err != nil {
			return err
		}
		var p Passkey
		err := tx.Where("id = ? AND user_id = ?", id, u.ID).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", id, u.ID).Delete(&Passkey{}).Error; err != nil {
			return err
		}
		removed = true
		if err := s.dir.Record(tx, actorOf(u), "user.mfa.passkey.remove", u.ID, directory.KindUser, nil,
			map[string]any{"passkey": id.String(), "name": p.Name}); err != nil {
			return err
		}
		return s.factorRemoved(tx, cur)
	})
	if err == nil && removed {
		s.SettingsChanged(u, "")
	}
	return err
}

// Factors are the kinds of second factor a user has and when they were last used: never a secret,
// id or name. TOTPUsedAt is TOTPUsedAt's reading of the secret; PasskeysUsedAt the latest use among
// the passkeys. Either is nil while unused.
type Factors struct {
	TOTP           bool       `json:"totp"`
	Passkeys       int        `json:"passkeys"`
	TOTPUsedAt     *time.Time `json:"totp_used_at"`
	PasskeysUsedAt *time.Time `json:"passkeys_used_at"`
	// The details an administrator with credentials on the user is given (SecondFactorDetails): when the
	// TOTP secret was enrolled and each passkey's identifier, name and enrolment time. Omitted otherwise.
	TOTPEnrolledAt *time.Time    `json:"totp_enrolled_at,omitempty"`
	PasskeyList    []PasskeyInfo `json:"passkey_list,omitempty"`
}

// PasskeyInfo is what an administrator sees of a passkey: its identifier, the name the user gave it and
// when it was registered. Never its key, its credential identifier or its transports.
type PasskeyInfo struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Any reports whether there is a second factor at all.
func (f Factors) Any() bool { return f.TOTP || f.Passkeys > 0 }

// SecondFactors reports, for each of the users, whether they have a TOTP secret and how many
// passkeys, with their last uses; a user without either is absent (the zero Factors).
func (s *Service) SecondFactors(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]Factors, error) {
	out := map[uuid.UUID]Factors{}
	if len(userIDs) == 0 {
		return out, nil
	}
	gdb := s.db.WithContext(ctx)
	var totp []totpSecret
	if err := gdb.Select("user_id, last_step, created_at").Where("user_id IN ?", userIDs).Find(&totp).Error; err != nil {
		return nil, err
	}
	for _, t := range totp {
		out[t.UserID] = Factors{TOTP: true, TOTPUsedAt: TOTPUsedAt(t.LastStep, t.CreatedAt)}
	}
	// Rows, not COUNT and MAX: SQLite gives MAX of a time as text (at most 20 passkeys a user).
	var keys []Passkey
	if err := gdb.Select("user_id, last_used_at").Where("user_id IN ?", userIDs).Find(&keys).Error; err != nil {
		return nil, err
	}
	for _, k := range keys {
		f := out[k.UserID]
		f.Passkeys++
		if k.LastUsedAt != nil && (f.PasskeysUsedAt == nil || k.LastUsedAt.After(*f.PasskeysUsedAt)) {
			u := db.UTC(*k.LastUsedAt)
			f.PasskeysUsedAt = &u
		}
		out[k.UserID] = f
	}
	return out, nil
}

// SecondFactorDetails is SecondFactors with the details of PasskeyInfo and the TOTP enrolment time filled in, for
// the users given. Call it only for administrators holding credentials on them.
func (s *Service) SecondFactorDetails(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]Factors, error) {
	out, err := s.SecondFactors(ctx, userIDs)
	if err != nil || len(userIDs) == 0 {
		return out, err
	}
	gdb := s.db.WithContext(ctx)
	var totp []totpSecret
	if err := gdb.Select("user_id, created_at").Where("user_id IN ?", userIDs).Find(&totp).Error; err != nil {
		return nil, err
	}
	for _, t := range totp {
		f := out[t.UserID]
		at := db.UTC(t.CreatedAt)
		f.TOTPEnrolledAt = &at
		out[t.UserID] = f
	}
	var ps []Passkey
	if err := gdb.Select("id, user_id, name, created_at").Where("user_id IN ?", userIDs).Order("created_at, id").Find(&ps).Error; err != nil {
		return nil, err
	}
	for _, p := range ps {
		f := out[p.UserID]
		f.PasskeyList = append(f.PasskeyList, PasskeyInfo{ID: p.ID, Name: p.Name, CreatedAt: db.UTC(p.CreatedAt)})
		out[p.UserID] = f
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

// LoginPasskeyOptions starts a discoverable passkey sign-in (no user known yet) for the return
// target ret, user verification required. It is ErrPasskeyOff while ret's requirement accepts no
// passkey alone: passkeys may not sign in on their own, or its application refuses one.
func (s *Service) LoginPasskeyOptions(ctx context.Context, ret string) (PasskeyOptions, error) {
	ok, err := s.PasskeyAlone(ctx, ret)
	if err != nil {
		return PasskeyOptions{}, err
	}
	if !ok {
		return PasskeyOptions{}, ErrPasskeyOff
	}
	opts, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(uvPasswordless))
	if err != nil {
		return PasskeyOptions{}, err
	}
	return s.sealAssertion("passkey-login", assertState{}, opts, data)
}

// PasskeyAlone reports whether the requirement of the return target ret accepts a passkey alone:
// passkey_first_factor is on and its application does not refuse it.
func (s *Service) PasskeyAlone(ctx context.Context, ret string) (bool, error) {
	req, _, err := s.requirement(ctx, ret)
	return req.PasskeyAlone, err
}

// secondFactorOptions are request options for u's passkeys, with the user verification uv,
// sealed under purpose with bind; nil when u has none.
func (s *Service) secondFactorOptions(ctx context.Context, u directory.User, purpose string, bind assertState, uv protocol.UserVerificationRequirement) (*PasskeyOptions, error) {
	w, err := s.waUserOf(s.db.WithContext(ctx), u)
	if err != nil {
		return nil, err
	}
	if len(w.creds) == 0 {
		return nil, nil
	}
	opts, data, err := s.wa.BeginLogin(w, webauthn.WithUserVerification(uv))
	if err != nil {
		return nil, err
	}
	po, err := s.sealAssertion(purpose, bind, opts, data)
	return &po, err
}

// used records an accepted assertion on the passkey row: counter, backup state, last use, and
// that it answered with user verification (uv). An answer that looks cloned is refused.
func (s *Service) used(tx *gorm.DB, cred *webauthn.Credential, uv bool) error {
	if cred.Authenticator.CloneWarning {
		return ErrWrongCode
	}
	set := map[string]any{
		"sign_count": int64(cred.Authenticator.SignCount), "backup_state": cred.Flags.BackupState, "last_used_at": s.ts(),
	}
	if uv {
		set["user_verified"] = true
	}
	return tx.Model(&Passkey{}).Where("credential_key = ?", credentialKey(cred.ID)).Updates(set).Error
}

// PasskeyLogin signs in with a passkey alone (the factor kind passkey_alone): the answer, with user
// verification, to a state of LoginPasskeyOptions from a passkey of an active user, while
// passkeys may sign in on their own when the answer arrives. A touch-only answer completes no
// sign-in. The outcome is a session, or for a user whose email is not verified the flow's confirm
// code, remembering ret. Every failure is ErrWrongCode. flow, the browser's flow ("" for none),
// carries an enrolment link's wish and signed-in user: another user's passkey is a failure.
func (s *Service) PasskeyLogin(ctx context.Context, flow, state string, credential []byte, ret string, requester Requester, prevCookie string) (Outcome, error) {
	carry := s.carried(flow)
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
	if key == nil || (carry.X != uuid.Nil && found.ID != carry.X) {
		return wrong()
	}
	// The setting in force now, for the return target, and the UV flag of this answer, never the
	// sealed request: checked before anything is recorded.
	alone, err := s.PasskeyAlone(ctx, ret)
	if err != nil {
		return Outcome{}, err
	}
	if !alone || !parsed.Response.AuthenticatorData.Flags.HasUserVerified() {
		return wrong()
	}
	m := methods{AMR: "hwk mfa", Passkeys: kindOf(*key, true).String(), Factors: directory.FactorPasskeyAlone}
	if err := s.used(gdb, cred, true); errors.Is(err, ErrWrongCode) {
		return wrong()
	} else if err != nil {
		return Outcome{}, err
	}
	s.throttle.Succeeded("", addr)
	s.count(stepPasskey, "success")
	stamp, err := stampOf(gdb, found.ID)
	if err != nil {
		return Outcome{}, err
	}
	fs := flowState{
		F: uuid.Must(uuid.NewV7()), N: padName(found.Username), U: found.ID, S: stamp, V: viaPasskey, R: ret,
		A: m.AMR, W: m.Passkeys, L: string(m.Factors), T: s.ts().UnixMicro(), E: carry.E, X: carry.X, B: carry.B, Q: carry.Q, D: carry.D, O: carry.O,
	}
	applyChoice(&fs, requester.Choice, requester.Device)
	fs.H = fs.T
	return s.finish(ctx, found, fs, requester, prevCookie)
}

// checkPasskey verifies a passkey answer of user u to a state sealed under purpose with bind (the
// pending sign-in's user, or the stepped-up session), at the second-factor step, where any
// passkey counts. It returns the answer's kind; ok is false for any refusal.
func (s *Service) checkPasskey(ctx context.Context, u directory.User, purpose string, bind assertState, state string, credential []byte) (kind directory.PasskeyKind, ok bool, err error) {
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
	uv := parsed.Response.AuthenticatorData.Flags.HasUserVerified()
	kind = kindOf(*key, uv)
	if err := s.used(gdb, cred, uv); errors.Is(err, ErrWrongCode) {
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
