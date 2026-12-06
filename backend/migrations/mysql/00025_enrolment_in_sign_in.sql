-- Enrolment in the sign-in flow (openspec/specs/authentication "Enrolment step";
-- enrolment-in-sign-in design.md). sessions.proved_at: when the sign-in that made the session, or
-- its last step-up, last proved a factor the user holds (a TOTP code, a passkey, a recovery code)
-- or enrolled one; NULL for a sign-in that proved none (a password alone, a code and a new password).

-- +goose Up
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS proved_at DATETIME(6) NULL;
