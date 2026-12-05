// Package auth is sign-in: password hashing, the sign-in throttle, browser sessions and
// password resets. It writes the users.password_hash column, which directory never touches.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// credential is auth's narrow view of a users row: the password hash only.
type credential struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"`
	PasswordHash *string   `gorm:"column:password_hash"`
}

func (credential) TableName() string { return "users" }

// Session is one signed-in browser. The cookie value itself is never stored, only its hash.
type Session struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	TokenHash string    `gorm:"column:token_hash"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	AuthTime  time.Time `gorm:"column:auth_time"`
	AMR       string    `gorm:"column:amr"` // space-separated: "pwd", "pwd otp mfa", "pwd hwk mfa", "hwk mfa", "hwk" (a passkey alone without user verification); after a step-up the union, e.g. "pwd otp hwk mfa"
	// Passkeys are the kinds of the passkey answers it was signed in with, space-separated in
	// the order key-uv key synced-uv synced; "" for none, and on rows from before passkey-matrix
	// (judged by AMR alone, passkey-matrix design.md Decision 7).
	Passkeys   string    `gorm:"column:passkeys"`
	LastSeenAt time.Time `gorm:"column:last_seen_at"`
	ExpiresAt  time.Time `gorm:"column:expires_at"`
	IP         string    `gorm:"column:ip"`
	UserAgent  string    `gorm:"column:user_agent"`
}

func (Session) TableName() string { return "sessions" }

// ACR is the session's authentication level: "mfa" when its methods contain mfa, else "pwd".
func (s Session) ACR() string {
	if strings.Contains(" "+s.AMR+" ", " mfa ") {
		return "mfa"
	}
	return "pwd"
}

// totpSecret is a user's confirmed TOTP seed, encrypted under the key encryption key.
type totpSecret struct {
	UserID    uuid.UUID `gorm:"column:user_id;primaryKey"`
	Secret    string    `gorm:"column:secret"`
	LastStep  int64     `gorm:"column:last_step"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (totpSecret) TableName() string { return "totp_secrets" }

// recoveryCode is one unused recovery code, stored as a keyed hash.
type recoveryCode struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	CodeHash  string    `gorm:"column:code_hash"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (recoveryCode) TableName() string { return "recovery_codes" }

// Passkey is a registered WebAuthn credential: its public key, never a private one.
type Passkey struct {
	ID             uuid.UUID  `gorm:"column:id;primaryKey"`
	UserID         uuid.UUID  `gorm:"column:user_id"`
	Name           string     `gorm:"column:name"`
	CredentialID   string     `gorm:"column:credential_id"`  // base64url of the raw id
	CredentialKey  string     `gorm:"column:credential_key"` // hex SHA-256 of the raw id, unique
	PublicKey      []byte     `gorm:"column:public_key"`
	SignCount      int64      `gorm:"column:sign_count"`
	Transports     string     `gorm:"column:transports"`
	BackupEligible bool       `gorm:"column:backup_eligible"`
	BackupState    bool       `gorm:"column:backup_state"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	LastUsedAt     *time.Time `gorm:"column:last_used_at"`
}

func (Passkey) TableName() string { return "passkeys" }

// HasSecondFactor reports whether the user has a TOTP secret or a passkey.
func HasSecondFactor(tx *gorm.DB, userID uuid.UUID) (bool, error) {
	for _, m := range []any{&totpSecret{}, &Passkey{}} {
		var n int64
		if err := tx.Model(m).Where("user_id = ?", userID).Limit(1).Count(&n).Error; err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// HasPasskey reports whether the user has a passkey.
func HasPasskey(tx *gorm.DB, userID uuid.UUID) (bool, error) {
	var n int64
	err := tx.Model(&Passkey{}).Where("user_id = ?", userID).Limit(1).Count(&n).Error
	return n > 0, err
}

// HasFactor reports whether the user has a factor that would meet a demand under pol
// (passkey-matrix design.md Decision 8): a passkey whose answer with user verification counts as
// second factor under pol's passkey uses, or, unless passkey (a passkey is demanded), a TOTP
// secret. Recovery codes exist only beside one of these and do not count by themselves.
func (s *Service) HasFactor(ctx context.Context, userID uuid.UUID, pol directory.SignInPolicy, passkey bool) (bool, error) {
	gdb := s.db.WithContext(ctx)
	if !passkey {
		var n int64
		if err := gdb.Model(&totpSecret{}).Where("user_id = ?", userID).Limit(1).Count(&n).Error; err != nil || n > 0 {
			return n > 0, err
		}
	}
	keys, err := passkeysOf(gdb, userID)
	if err != nil {
		return false, err
	}
	for _, p := range keys {
		if accepts(pol, kindOf(p, true), ceremonySecondFactor) {
			return true, nil
		}
	}
	return false, nil
}

func hasMethod(amr, m string) bool { return strings.Contains(" "+amr+" ", " "+m+" ") }

// HasPassword reports a sign-in whose methods include the password: one that can step up.
func HasPassword(amr string) bool { return hasMethod(amr, "pwd") }

// proofs is what a sign-in with the methods amr and the passkey kinds passkeys proves under
// pol's passkey uses (passkey-matrix design.md Decision 9): whether a first factor counts, how
// many factors count (at most two), and whether a passkey counts. The password, a TOTP and a
// recovery code always count; a passkey after the password counts where its kind's use is at
// least second factor; a passkey alone where it is sign-in, as two factors with user
// verification. A sign-in naming a passkey without recording a kind (from before passkey-matrix)
// is judged by its methods alone, as before.
func proofs(amr, passkeys string, pol directory.SignInPolicy) (first bool, factors int, passkey bool) {
	kinds := directory.ParseKinds(passkeys)
	if hasMethod(amr, "hwk") && len(kinds) == 0 {
		if hasMethod(amr, "mfa") {
			return true, 2, true
		}
		return true, 1, true
	}
	if hasMethod(amr, "pwd") {
		first, factors = true, 1
		if hasMethod(amr, "otp") {
			factors = 2
		}
		for _, k := range kinds {
			if pol.Use(k) >= directory.UseSecondFactor {
				factors, passkey = 2, true
			}
		}
		return first, factors, passkey
	}
	for _, k := range kinds {
		if pol.Use(k) == directory.UseSignIn {
			first, passkey = true, true
			if k.UV() {
				factors = 2
			} else {
				factors = max(factors, 1)
			}
		}
	}
	return first, factors, passkey
}

// FirstFactor reports whether a sign-in with the methods amr and the passkey kinds passkeys has a
// first factor that counts under pol's passkey uses: what My profile asks of a session under the
// default's (passkey-matrix design.md Decision 5).
func FirstFactor(amr, passkeys string, pol directory.SignInPolicy) bool {
	first, _, _ := proofs(amr, passkeys, pol)
	return first
}

// Meets reports whether a sign-in with the methods amr and the passkey kinds passkeys meets pol,
// with a second factor demanded on top when mfa (acr_values=mfa): a first factor that counts, two
// factors where a second factor is demanded, and a passkey where pol requires one (passkey-matrix
// design.md Decision 9; a passkey requirement implies a second factor).
func Meets(amr, passkeys string, pol directory.SignInPolicy, mfa bool) bool {
	first, factors, passkey := proofs(amr, passkeys, pol)
	return first && (factors >= 2 || !(mfa || pol.MFA())) && (passkey || !pol.RequirePasskey)
}

// lockUser locks the user's row until the transaction ends, so that factor changes of one user
// run one after the other (design.md Decision 14). SQLite takes no row locks and needs none.
func lockUser(tx *gorm.DB, userID uuid.UUID) error {
	if tx.Dialector.Name() == "sqlite" {
		return tx.Where("id = ?", userID).Take(&credential{}).Error
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).Take(&credential{}).Error
}

// passwordReset is the one pending reset token of a user. Email is the address it was mailed
// to: the token works only while the user still has it (email-verification design.md Decision 16).
type passwordReset struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	Email     string    `gorm:"column:email"`
	TokenHash string    `gorm:"column:token_hash"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (passwordReset) TableName() string { return "password_resets" }

// emailVerification is the one pending verification code-and-link pair of a user
// (email-verification design.md Decisions 1, 5, 16): the code as an HMAC bound to the user, the
// link token as its SHA-256, and the address both were mailed to.
type emailVerification struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	Email     string    `gorm:"column:email"`
	CodeHash  string    `gorm:"column:code_hash"`
	TokenHash string    `gorm:"column:token_hash"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (emailVerification) TableName() string { return "email_verifications" }

// pendingSignup is an emailed sign-up waiting for its link (signup-opaque-link design.md
// Decision 1): what the form gave, the password as its stored hash, and the hash of the token.
type pendingSignup struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"` // the id the user will be created with
	TokenHash    string    `gorm:"column:token_hash"`
	Username     string    `gorm:"column:username"`
	Email        string    `gorm:"column:email"`
	DisplayName  string    `gorm:"column:display_name"`
	PasswordHash string    `gorm:"column:password_hash"`
	ReturnTarget string    `gorm:"column:return_target"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	ExpiresAt    time.Time `gorm:"column:expires_at"`
}

func (pendingSignup) TableName() string { return "pending_signups" }

var (
	// ErrBadCredentials is every failed password check, whatever the reason.
	ErrBadCredentials = errors.New("wrong username or password")
	// ErrAwaitingApproval is the right password of an enabled, unexpired user awaiting approval.
	ErrAwaitingApproval = errors.New("the account awaits approval")
	// ErrInvalidToken is a reset token that is unknown, used, replaced, expired, or whose user is inactive.
	ErrInvalidToken = errors.New("the link is invalid or has expired")
	// ErrWrongCode is a second factor that was not accepted: a wrong or replayed code, a
	// passkey answer that does not verify.
	ErrWrongCode = errors.New("that code or passkey was not accepted")
	// ErrPendingInvalid is a pending sign-in that is missing, expired, altered or void.
	ErrPendingInvalid = errors.New("the sign-in has expired")
	// ErrInvalidState is a ceremony or set-up state that is expired, altered or for another session.
	ErrInvalidState = errors.New("the set-up has expired, start again")
	// ErrTOTPExists is a TOTP set-up while the user has a secret.
	ErrTOTPExists = errors.New("an authenticator app is already set up")
	// ErrPasskeyFailed is a passkey registration whose answer does not verify.
	ErrPasskeyFailed = errors.New("the passkey could not be registered")
	// ErrPasskeyOff is passwordless sign-in where the passkey uses let no kind of answer sign in.
	ErrPasskeyOff = errors.New("passkey sign-in is not offered")
	// ErrPasskeysOff is a passkey registration where the default accepts no kind of answer.
	ErrPasskeysOff = errors.New("passkeys are turned off")
	// ErrTooManyPasskeys is a registration beyond MaxPasskeys.
	ErrTooManyPasskeys = errors.New("too many passkeys")
	// ErrNoSecondFactor is issuing recovery codes without a second factor.
	ErrNoSecondFactor = errors.New("set up a second factor first")
	// ErrNotFound is a passkey id that is not the caller's.
	ErrNotFound = errors.New("not found")
)

// ThrottledError is an attempt refused by the throttle without checking the password.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many attempts, retry after %s", e.RetryAfter)
}
