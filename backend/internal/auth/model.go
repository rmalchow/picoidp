// Package auth is sign-in: password hashing, the sign-in throttle, browser sessions and
// password resets. It writes the users.password_hash column, which directory never touches.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// credential is auth's narrow view of a users row: the password hash only.
type credential struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"`
	PasswordHash *string   `gorm:"column:password_hash"`
}

func (credential) TableName() string { return "users" }

// Session is one signed-in browser. The cookie value itself is never stored, only its hash.
type Session struct {
	ID         uuid.UUID `gorm:"column:id;primaryKey"`
	TokenHash  string    `gorm:"column:token_hash"`
	UserID     uuid.UUID `gorm:"column:user_id"`
	AuthTime   time.Time `gorm:"column:auth_time"`
	AMR        string    `gorm:"column:amr"` // space-separated: "pwd"
	LastSeenAt time.Time `gorm:"column:last_seen_at"`
	ExpiresAt  time.Time `gorm:"column:expires_at"`
	IP         string    `gorm:"column:ip"`
	UserAgent  string    `gorm:"column:user_agent"`
}

func (Session) TableName() string { return "sessions" }

// passwordReset is the one pending reset token of a user.
type passwordReset struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	UserID    uuid.UUID `gorm:"column:user_id"`
	TokenHash string    `gorm:"column:token_hash"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (passwordReset) TableName() string { return "password_resets" }

var (
	// ErrBadCredentials is every failed password check, whatever the reason.
	ErrBadCredentials = errors.New("wrong username or password")
	// ErrInvalidToken is a reset token that is unknown, used, replaced, expired, or whose user is inactive.
	ErrInvalidToken = errors.New("the link is invalid or has expired")
)

// ThrottledError is an attempt refused by the throttle without checking the password.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("too many attempts, retry after %s", e.RetryAfter)
}
