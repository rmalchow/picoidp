## Context

Enrolment-in-sign-in made the sign-in flow the place where factors are added and left My profile
enrolling until this change. It stored `sessions.proved_at` and noted that nothing read it yet. The
handoff asked this change to decide whether My profile needs the bar, and to add "end the rest" and
the mail to My profile's own removals.

## Decisions

### 1. The proof link is a fifth enrolment wish, `proof`

§4 says the removal's "Confirm it's you" "runs step 3 and returns". Two existing mechanisms could
carry it:

- **The step-up** (`/login/mfa?return=…`, a session topped up with the missing factor). It serves a
  page only when the session's level is *below* what the return target needs, and `/profile/security`
  needs nothing, so it redirects at once. Making it serve a proof would need a "proof" mode, and a
  recovery code there would pass without the `confirm` code §9 req. 16 asks for: the step-up has no
  place for a mail code.
- **An enrolment link** with a session runs the whole flow locked to the session's user: password,
  held factor, and after a recovery code the `confirm` code and an offer of a replacement ("Not
  now" where the level suffices). All of that already exists and is tested.

Chosen: the enrolment link, with a wish `proof` that the enrolment plan does not act on.
`/login?enrol=proof&return=/profile/security` → the name locked with "Cancel" → password → the held
factor → (after a recovery code: confirm code, then the optional replacement) → a new session with
`proved_at` → back to Security.

Cost, accepted: it asks the password again, where §4 sketched only step 3. The password page is one
more step for a rare action; the alternative was a new step-up mode. After a recovery code, the proof
time is the `confirm` code's (the flow field `H` is set again when that code passes), so "a recovery
code plus confirm, used within 5 minutes" counts from the end of both.

Rejected: a mail code as proof for a user without a second factor. A user without one has nothing
to remove (the recovery codes go with the last factor), as §4 says.

### 2. The proof is checked in `auth`, not only in the web layer

`RemoveTOTP`, `RemovePasskey` and `IssueRecoveryCodes` now take the caller's `*Current` and refuse
with `ErrProofRequired` unless `Proved(cur)`: `proved_at` within `ProofWindow` (5 minutes) of now. The
web layer only maps the error to 403 `proof_required`. The old `recent` wrapper (any sign-in within 15
minutes, in `web`) is gone. A foreign or unparsable passkey id still answers 204 and removes nothing,
after the same proof check, so the answer does not tell which ids exist.

### 3. Removal ends the rest, keeps the current session

`factorRemoved(tx, cur)` deletes the recovery codes with the last second factor and calls
`endOthers(tx, userID, &cur.Session.ID)` (the shared "other sessions, offline grants, mail codes" of
admin-credential-actions). The mail goes after the commit, and only when something was removed.

### 4. "Two factors" needs a stored flag

The chip needs to know whether a passkey ever answered with user verification. go-webauthn keeps the
stored UV bit false on purpose (passkey-levels design: readers undercount). A new column
`passkeys.user_verified` (boolean, default false) is set at registration from the answer and set to
true by any later answer carrying it (the passkey sign-in always; the second-factor step and step-up
when the authenticator volunteered it). It is display only: no judgement reads it, and it is not part
of the credential stamp. Existing passkeys show "second factor" until their next verified use.

Rejected: deriving it from the sign-in events (they hold the kind of each answer): a query over the
audit log for a chip, and events may be purged.

### 5. My profile accepts any session

Decided as the handoff leaned: "My profile accepts any session that has a level". `needFor` keeps
answering "nothing needed" for `/profile/…`. A user below the bar reaches Security, where "Add an
authenticator app" runs the flow that asks the confirm code. The API adds no level check: every
session has one (`completeLogin` refuses `LevelNone`).

### 6. The bar line is computed in the app

`GET /api/me/mfa` carries the bar (`sign_in`) and `passkey_sign_in`. The app computes "removing this
leaves no second factor under `second-factor`, or no passkey under `passkey`" and shows "Your next
sign-in asks you to add one." Rejected: a per-row flag from the server, which would duplicate the
same three-line rule for one sentence.

### 7. Tests of other packages get a direct enrolment

Many tests in `web` and `oidc` gave a signed-in user a TOTP secret or a passkey in one line through
the removed `BeginTOTP`/`ConfirmTOTP`/`FinishPasskeyRegistration`. Running the whole flow in each
would replace their session cookie (an enrolment ends every session of the user) and need a mail
code. `auth/testsupport.go` exports `AddTOTPForTest` and `AddPasskeyForTest`, which store a factor
as the flow's enrolment stores it, without a flow and without ending sessions. No endpoint calls
them; the cost is two small exported functions in the binary.

### 8. `password_change` goes from the statistics

The only current-password check outside the sign-in was `POST /api/me/password`. Its throttle key,
its step name and its statistics series go; the admin audit list keeps the label for older events.

## Risks / Trade-offs

- A user whose only factor is a touch-only security key and who has lost the password cannot "Confirm
  it's you" without "Forgot your password?" first. Accepted: the flow's normal way back.
- Existing passkeys show "second factor" until their next verified use (Decision 4).
