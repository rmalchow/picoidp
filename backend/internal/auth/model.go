// Package auth is sign-in: password hashing, the sign-in throttle, browser sessions, the
// sign-in flow and its mail codes. It owns the users.password_hash column.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// credential is auth's narrow view of a user's kind row (users): the password hash only.
type credential struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"`
	PasswordHash *string   `gorm:"column:password_hash"`
	// LastSignInAt: the user's last completed sign-in but a step-up (completeLogin); nil for none.
	LastSignInAt *time.Time `gorm:"column:last_sign_in_at"`
}

func (credential) TableName() string { return "users" }

// SetPasswordHash writes the user's password hash (nil: none) inside tx: every password write.
// Like a credential change it leaves the user's updated_at alone.
func SetPasswordHash(tx *gorm.DB, userID uuid.UUID, hash *string) error {
	return tx.Model(&credential{}).Where("id = ?", userID).Update("password_hash", hash).Error
}

// PasswordHash reads the user's password hash inside tx, nil when none; directory.ErrNotFound
// for no user.
func PasswordHash(tx *gorm.DB, userID uuid.UUID) (*string, error) {
	var c credential
	if err := tx.Where("id = ?", userID).Take(&c).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, directory.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return c.PasswordHash, nil
}

// AppProfile is the application of a session for My profile (/, /profile/, /api/me/).
const AppProfile = "profile"

// Session is one sign-in of one browser for one application (per-app-sign-ins design.md
// Decisions 1, 2). The browser token, the cookie value, is never stored, only its hash, which every
// session of that browser carries; (token_hash, app) is unique.
type Session struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	TokenHash string    `gorm:"column:token_hash"`
	// App is the application the session is for: AppProfile, or a client's object id, for the
	// admin app directory.AdminClientID (the reserved row of idp-admin).
	App      string    `gorm:"column:app"`
	UserID   uuid.UUID `gorm:"column:user_id"`
	AuthTime time.Time `gorm:"column:auth_time"`
	AMR      string    `gorm:"column:amr"` // space-separated: "pwd", "pwd otp mfa", "pwd hwk mfa", "hwk mfa" (a passkey alone with user verification); after a step-up the union, e.g. "pwd otp hwk mfa"
	// Factors are the factor kinds the sign-in proved: what every judgement of the session
	// compares with the switches in force (sign-in-methods design.md Decision 2), never AMR.
	Factors directory.Factors `gorm:"column:factors"`
	// ProvedAt is when the sign-in, or its last step-up, last proved a factor the user holds or
	// enrolled one (enrolment-in-sign-in design.md); nil for none.
	ProvedAt   *time.Time `gorm:"column:proved_at"`
	LastSeenAt time.Time  `gorm:"column:last_seen_at"`
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	IP         string     `gorm:"column:ip"`
	UserAgent  string     `gorm:"column:user_agent"`
}

func (Session) TableName() string { return "sessions" }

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
	UserVerified   bool       `gorm:"column:user_verified"` // answered with user verification at least once: shown only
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

// HasFactor reports whether the user holds a factor of one of req's methods, which a step-up could
// add: a TOTP secret while totp is among them, a passkey while passkey is. Recovery codes exist
// only beside one of these and do not count by themselves.
func (s *Service) HasFactor(ctx context.Context, userID uuid.UUID, req directory.Requirement) (bool, error) {
	gdb := s.db.WithContext(ctx)
	if req.Has(directory.MethodTOTP) {
		var n int64
		if err := gdb.Model(&totpSecret{}).Where("user_id = ?", userID).Limit(1).Count(&n).Error; err != nil || n > 0 {
			return n > 0, err
		}
	}
	if !req.Has(directory.MethodPasskey) {
		return false, nil
	}
	return HasPasskey(gdb, userID)
}

// Enrolment counts the enabled users by the second factors they hold (sign-in-methods design.md
// Decision 6): a TOTP secret only, passkeys only, both, none.
type Enrolment struct {
	TOTPOnly    int64 `json:"totp_only"`
	PasskeyOnly int64 `json:"passkey_only"`
	Both        int64 `json:"both"`
	None        int64 `json:"none"`
}

// EnrolmentCounts counts the enabled users by the second factors they hold. One query.
func (s *Service) EnrolmentCounts(ctx context.Context) (Enrolment, error) {
	var rows []struct {
		T, P bool
		N    int64
	}
	err := s.db.WithContext(ctx).Raw(`SELECT t, p, COUNT(*) AS n FROM (SELECT
		EXISTS (SELECT 1 FROM totp_secrets WHERE totp_secrets.user_id = o.id) AS t,
		EXISTS (SELECT 1 FROM passkeys WHERE passkeys.user_id = o.id) AS p
		FROM directory_objects o WHERE o.kind = ? AND o.enabled = ?) x GROUP BY t, p`, directory.KindUserN, true).Scan(&rows).Error
	var out Enrolment
	for _, r := range rows {
		switch {
		case r.T && r.P:
			out.Both += r.N
		case r.T:
			out.TOTPOnly += r.N
		case r.P:
			out.PasskeyOnly += r.N
		default:
			out.None += r.N
		}
	}
	return out, err
}

// lockUser locks the user's row until the transaction ends, so that factor changes of one user
// run one after the other (design.md Decision 14). SQLite takes no row locks and needs none.
// LockUser takes the row lock of the user for the rest of the transaction tx (SQLite serialises
// writes and takes none), so that a change to the user's sign-ins is ordered against the others.
func LockUser(tx *gorm.DB, userID uuid.UUID) error { return lockUser(tx, userID) }

func lockUser(tx *gorm.DB, userID uuid.UUID) error {
	if tx.Dialector.Name() == "sqlite" {
		return tx.Where("id = ?", userID).Take(&credential{}).Error
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).Take(&credential{}).Error
}

// pendingSignup is an emailed sign-up waiting for its link (signup-opaque-link design.md
// Decision 1): what the form gave, the password as its stored hash, and the hash of the token.
type pendingSignup struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"` // the id the user will be created with
	TokenHash    string    `gorm:"column:token_hash"`
	Username     string    `gorm:"column:username"`
	Email        string    `gorm:"column:email"`
	DisplayName  string    `gorm:"column:display_name"`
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
	// ErrInvalidToken is a sign-up link that is unknown, used, expired or void.
	ErrInvalidToken = errors.New("the link is invalid or has expired")
	// ErrWrongCode is a second factor that was not accepted: a wrong or replayed code, a
	// passkey answer that does not verify.
	ErrWrongCode = errors.New("that code or passkey was not accepted")
	// ErrPendingInvalid is a sign-in flow that is missing, expired, altered or void (a changed
	// credential stamp, an inactive user, a mail code that ended).
	ErrPendingInvalid = errors.New("the sign-in has expired")
	// ErrReturnTooLong: a flow's return target would push its cookie past what browsers keep.
	ErrReturnTooLong = errors.New("the return target is too long")
	// ErrInvalidState is a ceremony or set-up state that is expired, altered or for another session.
	ErrInvalidState = errors.New("the set-up has expired, start again")
	// ErrPasskeyFailed is a passkey registration whose answer does not verify.
	ErrPasskeyFailed = errors.New("the passkey could not be registered")
	// ErrPasskeyOff is passwordless sign-in while passkeys may not sign in on their own.
	ErrPasskeyOff = errors.New("passkey sign-in is not offered")
	// ErrTooManyPasskeys is a registration beyond MaxPasskeys.
	ErrTooManyPasskeys = errors.New("too many passkeys")
	// ErrNoSecondFactor is issuing recovery codes without a second factor.
	ErrNoSecondFactor = errors.New("set up a second factor first")
	// ErrProofRequired is a removal or a new set of recovery codes in My profile without a held
	// factor proved within ProofWindow.
	ErrProofRequired = errors.New("confirm it's you first")
	// ErrNotFound is a passkey id that is not the caller's.
	ErrNotFound = errors.New("not found")
	// ErrMethodOff refuses adding a second factor of a method the server's setting does not offer.
	ErrMethodOff = errors.New("this kind of second factor is not offered")
	// ErrTOTPExists refuses a second authenticator app in My profile: remove the first.
	ErrTOTPExists = errors.New("an authenticator app is already set up; remove it first")
	// ErrHasSecondFactor refuses a mail code as the proof of a user holding a second factor.
	ErrHasSecondFactor = errors.New("confirm it with your authenticator app or passkey")
)

// ThrottledError is an attempt refused by the throttle without checking the password.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many attempts, retry after %s", e.RetryAfter)
}
