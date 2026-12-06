package migrations

import (
	"time"

	"gorm.io/gorm"
)

// openCodeWindows is version 29 (rework review, L11): 00024 dropped the password-reset links
// without a replacement, so a user who had no password and an unverified address (created by an
// administrator, a link pending) was left with no way in until an administrator's Send sign-in.
// Such users get the 7-day window for sign-in codes that creating them opens now. A Go migration
// because the window is a timestamp computed and bound in Go (README.md, Conventions: no SQL date
// functions). Frozen once shipped.
func openCodeWindows(tx *gorm.DB, now time.Time) error {
	now = now.UTC().Truncate(time.Microsecond)
	return tx.Exec(`UPDATE users SET code_window_until = ? WHERE password_hash IS NULL AND email_verified = ? AND (code_window_until IS NULL OR code_window_until < ?)`,
		now.Add(7*24*time.Hour), false, now).Error
}
