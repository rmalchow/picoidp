## Decisions a reviewer would ask about

**Recovery code: confirm code always, not only before an enrolment.** `enrolPlan.confirm` used to
check "anything to enrol?" before "recovery code used?", so with nothing to enrol (setting empty or
`[mail]`, where the held step falls back to every held factor, recovery codes included) the confirm
code was skipped. The order is swapped. The proof (`proved_at`) is set by the confirm code (or, in a
flow that started with a sign-in code, at once). Rejected: refusing recovery codes while TOTP is
switched off: it would lock out a user whose authenticator is lost exactly when the setting changed.

**Step-up by recovery code keeps the old proof.** Rejected: a confirm code inside the step-up: the
step-up page has no code step, and a step-up is not where a proof is wanted; "Confirm it's you"
(`/login?enrol=proof`) is.

**Mail code counting.** `UPDATE mail_codes SET wrong = wrong + 1 WHERE id = ? AND purpose = ? AND
wrong < 5`, compare only when one row changed, delete on the fifth. The row lock orders parallel
entries on PostgreSQL and MariaDB; SQLite serialises anyway. A correct code counts too, then is
deleted. Rejected: `SELECT … FOR UPDATE` (not portable to SQLite's driver as GORM renders it).

**Mail for holders of switched-off factors.** `plan` offers mail where the user holds no TOTP
secret or passkey *of a method switched on* (`noneCounts`), not only where the user holds none.
Worked example: `second_factors = [passkey, mail]`, bob holds only TOTP. He passes the password and
his TOTP code (the held step still asks what he holds), and the enrolment step offers "Add a
passkey" and "Email me a code instead". Before, it offered only the passkey; with `[mail]` alone,
nothing. The confirm code rules still use "holds nothing at all" (`first`): bob proved a held factor.
Rejected: refusing settings that would strand holders: the administrator may not know who holds what.

**Kept admin session.** The `CredentialChanged` hook gets the kept session; admin grants made from
it stay. Only My profile's removals and new codes keep a session; an administrator's change or a
sign-in's enrolment keep none, as before.

**Return target cap: refuse, not truncate.** The flow cookie holds the return target JSON-escaped
(`&` is `&`) and base64-encoded twice, beside a 1 KB padded name; 1024 escaped bytes keep it
under 4 KB. A longer target is refused with 400 ("This sign-in link is too long") where a flow would
carry it. Rejected: silently dropping the target (the user would land on My profile, the
application never told).

**Resend: a rate per address, not the send caps.** The caps are checked in the background job; a
synchronous check of them would count each send twice. 30 a minute (the first page's rate) is far
above what the caps let through, so no legitimate resend is affected.

**Migration 29 is Go.** The window is a timestamp; the conventions forbid SQL date functions.

**Release build without test helpers.** `auth/testsupport.go` is `//go:build !release`; the
Dockerfile and `check.sh` build with `-tags release`. Rejected: an `export_test.go`, which other
packages' tests (web, oidc) cannot see.
