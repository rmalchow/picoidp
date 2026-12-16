package directory

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// Length limits, in characters. They are also the MariaDB column lengths.
const (
	MaxName     = 128 // folder and group names, display, given and family names
	MaxUsername = 64
	MaxEmail    = 254
	maxText     = 1024 // group description, membership note

	// MaxLogin bounds a sign-in name: a username or an email address, so nothing longer than an
	// address can name a user.
	MaxLogin = MaxEmail
)

// invalid refuses a field with a machine code (what the API sends and the catalogue names) and the English reason
// (what an operator reads in a log or a configuration error).
func invalid(field, code, reason string) error {
	return &InvalidError{Field: field, Code: code, Reason: reason}
}

// unstorable reports a value no stored name can equal: invalid UTF-8 or a NUL byte. PostgreSQL
// refuses such a parameter outright (SQLSTATE 22021), so a lookup checks it first and answers
// not found on every dialect alike.
func unstorable(v string) bool { return !utf8.ValidString(v) || strings.IndexByte(v, 0) >= 0 }

// isCcCf is a control (Cc) or format (Cf) character.
func isCcCf(r rune) bool { return unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) }

// checkLen checks v and its db.Key against [min, max] characters.
func checkLen(field, v string, min, max int) error {
	n := utf8.RuneCountInString(v)
	if n < min {
		if min == 1 {
			return invalid(field, "required", "required")
		}
		return invalid(field, "too_short", "too short")
	}
	if n > max || utf8.RuneCountInString(db.Key(v)) > max {
		return invalid(field, "too_long", "too long")
	}
	return nil
}

func checkNoCcCf(field, v string) error {
	if !utf8.ValidString(v) {
		return invalid(field, "not_utf8", "not valid UTF-8")
	}
	if strings.IndexFunc(v, isCcCf) >= 0 {
		return invalid(field, "control", "contains control or invisible characters")
	}
	return nil
}

func checkNFKC(field, v string) error {
	if norm.NFKC.String(v) != v {
		return invalid(field, "compat", "contains compatibility characters (e.g. fullwidth letters)")
	}
	return nil
}

// ValidateFolderName is the admin API's folder name rule, for the segments of a configured
// folder path.
func ValidateFolderName(v string) error { return validateName(v, true) }

// validateName checks a folder or group name.
func validateName(v string, folder bool) error {
	const field = "name"
	if err := checkLen(field, v, 1, MaxName); err != nil {
		return err
	}
	if err := checkNoCcCf(field, v); err != nil {
		return err
	}
	if strings.TrimSpace(v) != v {
		return invalid(field, "trim", "has leading or trailing white space")
	}
	if folder && strings.Contains(v, "/") {
		return invalid(field, "slash", `contains "/"`)
	}
	return nil
}

// ValidateUsername checks a username: 1–64 characters, no white space, no control or format
// characters, no "@", unchanged by NFKC.
func ValidateUsername(v string) error {
	const f = "username"
	if err := checkLen(f, v, 1, MaxUsername); err != nil {
		return err
	}
	if err := checkNoCcCf(f, v); err != nil {
		return err
	}
	if strings.IndexFunc(v, unicode.IsSpace) >= 0 {
		return invalid(f, "white_space", "contains white space")
	}
	if strings.Contains(v, "@") {
		return invalid(f, "at", `contains "@"`)
	}
	return checkNFKC(f, v)
}

// ValidateEmail checks an email: a bare address (no display name), at most 254 characters,
// unchanged by NFKC.
func ValidateEmail(v string) error {
	const f = "email"
	if err := checkLen(f, v, 1, MaxEmail); err != nil {
		return err
	}
	if err := checkNoCcCf(f, v); err != nil {
		return err
	}
	if a, err := mail.ParseAddress(v); err != nil || a.Address != v || a.Name != "" {
		return invalid(f, "email_bare", "must be a bare address such as alice@example.org")
	}
	return checkNFKC(f, v)
}

// validateText checks a display, given or family name (min 1 or 0, no Cc/Cf).
func validateText(field, v string, min int) error {
	if err := checkLen(field, v, min, MaxName); err != nil {
		return err
	}
	return checkNoCcCf(field, v)
}

// validateLong checks a group description or membership note: up to 1024 characters; of the
// control and format characters only new line, carriage return and tab are allowed.
func validateLong(field, v string) error {
	if err := checkLen(field, v, 0, maxText); err != nil {
		return err
	}
	if !utf8.ValidString(v) {
		return invalid(field, "not_utf8", "not valid UTF-8")
	}
	if strings.IndexFunc(v, func(r rune) bool { return r != '\n' && r != '\r' && r != '\t' && isCcCf(r) }) >= 0 {
		return invalid(field, "control", "contains control or invisible characters")
	}
	return nil
}

// ValidateUserInput checks the attributes of a new user exactly as CreateUser and SignUpUser do
// (DisplayName defaulting to Username), so that a form outside directory refuses what the
// creation would.
func ValidateUserInput(in UserInput) error {
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	return validateUser(&User{
		Username: in.Username, Email: in.Email, DisplayName: in.DisplayName,
		GivenName: in.GivenName, FamilyName: in.FamilyName,
	})
}
