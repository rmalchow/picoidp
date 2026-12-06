## Context

Before this change, `CompleteSignUp(ctx, token, password, ip)` checked the second password against
the pending sign-up's hash, created the user with that hash and returned a session cookie. The sign-in
flow (`auth/flow.go`, `flowState` sealed in `__Host-idp_signin`) already knows a step that asks for a
new password (`K = flowNewPassword`): sign-in by code uses it for accounts without a password. After
it, `finish()` plans enrolment against the bar and creates the session.

## Decisions

### 1. The link hands over a flow that starts at the new-password page

`CompleteSignUp(ctx, token)` creates the user without a password and seals a `flowState` with the
user, the credential stamp (the value that ends a flow when the user's credentials change under it),
`K = flowNewPassword`, the pending sign-up's return target, and two markers:

- `C = true`: the mail step is done. The link proved the address just as a mail code would, so no
  confirm code follows.
- `V = viaSignup` (new, value 3): `SetNewPassword` records `user.password.set {"via":"signup"}`, which
  the audit list already shows for a sign-up.

`web/signup.go` then calls the same `continueFlow` the code paths use, so the browser gets the
flow cookie and a 303 to `/login/password-new`. Nothing about levels or sessions is decided in the
sign-up code any more; the scenario "session at the level `password`" goes away.

Rejected: a sign-up-specific new-password page. The flow page exists, applies the password rules, and
leads on to enrolment.

### 2. Approval: no password until the approved user signs in

An account awaiting approval gets no flow; the page says it awaits approval. Once approved, the user
signs in with a mail code, because an account without a password takes that path. There the flow asks
for the new password. The "approved" mail now says so. Rejected: keeping the password on the form only
for approval mode. That would mean two forms and two stored-hash paths, for a rare setting.

### 3. What goes with the password

- No second password on `/signup/verify`, so no per-token throttle and no `signup_confirm` statistics
  series. The flow's own throttles cover the new-password page.
- No hash in the pending sign-up, so a hash under an unknown pepper is no longer a case. Migration
  00027 drops the column. MariaDB uses `DROP COLUMN IF EXISTS`, like the other MariaDB migrations.
- `ErrAwaitingApproval` stays: accounts created awaiting approval before this change still hold a
  password, and sign-in still refuses them with that message.
- The sign-up form lost its "Forgot your password?" link. With no password on the page, it pointed
  nowhere useful.

### 4. Holding the link is enough

The second password guarded against someone who intercepts the link. Now whoever opens the link and
presses the button chooses the password. That is the same trust a sign-in code mailed to that address
gets, and the address is all a sign-up proves. Recorded as accepted.

## Risks

- Pending sign-ups that exist at upgrade time lose their stored password. Their links still work and
  lead to the new-password page. Nobody is locked out, and the old password is simply not used.
