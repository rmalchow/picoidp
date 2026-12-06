## Why

`users.password_hash` (the Argon2id hash of a user's password, a column of the `users` kind table)
had two writers with two rules. Package `auth` writes it for every password a person sets (after a
sign-in code, through an enrolment link, on sign-up, on a rehash) and leaves the user's `updated_at`
alone. Package `directory` had a second pair, `directory.SetPasswordHash` and
`directory.PasswordHash`, used only by the dev seed (`scripts/seed/password.go`), and its write bumped
the common row's `updated_at`. So "when was alice last changed" depended on whether the seed or alice
set her password, and both package docs said the column was auth's alone ("which directory never
touches"), which the seed path made untrue. Found by the simplification review
(`findings/simplification.html`, X2).

## What Changes

- `auth` owns the column: `auth.SetPasswordHash(tx, userID, hash)` and `auth.PasswordHash(tx, userID)`
  over auth's own credential model; auth's sign-in path (`writePassword`) uses the first, the seed
  both. `directory.SetPasswordHash` and `directory.PasswordHash` are removed.
- One rule, decided here: **a password write does not touch the user's `updated_at`**. A password is
  a credential, like a TOTP secret or a passkey, whose writes do not touch it either; `updated_at`
  says when the directory object (name, email, state, folder) last changed. The seed now follows the
  rule (before: it bumped `updated_at`).
- Both package docs say who writes the column: `auth`, and `directory.Bulk` (the dev seed's bulk
  write of tens of thousands of users with one precomputed hash, object-query Decision 23), which
  inserts whole rows and so is not a second rule.

Rejected: keeping the pair in `directory` and having auth call it (auth's three conditional writes,
compare-and-set on the old hash and "only if set", do not fit one helper, and the docs of both
packages already name auth as the owner); bumping `updated_at` on every password write (it would make
every rehash on sign-in look like an edit of the user).

## Capabilities

### Modified Capabilities

- `authentication`: "Password writes audited" states that a password write leaves `updated_at` alone.

## Impact

- `backend/internal/auth/model.go`, `signin.go`; `backend/internal/directory/objects.go`, `model.go`;
  `backend/scripts/seed/password.go`, `seed_test.go`, `customers_test.go`.
- No API, schema or UI change. Depends on nothing; written on top of the uncommitted `object-query`
  change, whose `objects.go` introduced the directory pair.
