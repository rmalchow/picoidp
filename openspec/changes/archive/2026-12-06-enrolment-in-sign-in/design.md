## Decisions

### 1. The plan is computed, not stored

The flow cookie stores only facts about the flow: the link's wish (`e`), the locked user (`x`), "a
code was used" (`c`), "a recovery code was used" (`y`), the time of the last proof (`h`). What to add is
recomputed from the database at every step (`plan`). The credential stamp guarantees the factors did not
change in between, so the answer is stable; and a bar changed mid-flow is honoured. Rejected: storing
the plan in the cookie (a second source of truth that the stamp would have to cover too).

### 2. What "needs" means: governed targets only, until My profile follows

The level a sign-in needs comes from a hook the web layer sets (`auth.Service.Need`): the bar (raised by
`acr_values=mfa`) for an authorization request and the admin app on one host, nothing for My profile or
other paths. So a password-only user signing in to My profile under a bar of `second-factor` gets a
session as before, and still reaches My profile, which still enrols. Rejected for now: the bar for every
sign-in. It would make every sign-in to My profile enrol, which is profile-show-remove's decision, and it
would change dozens of existing tests that sign in to My profile under the built-in bar. The hook is unset
in `auth`'s own tests: nothing is needed there unless a test sets it.

### 3. The confirm code is once per flow

`c` is set by any correct mail code (sign-in or confirm). The rule of §9 req. 7 then reads: a confirm code
is due when the flow used none and the address is unverified, or a factor is about to be added after a
recovery code, or a first second factor is about to be added after a password alone (`amr` exactly
`pwd`). A passkey alone proves a held factor, so it never triggers the third case.

### 4. The password is written before the factor, in its own transaction

When a flow needs a password and then a factor (carl: code → password → authenticator), the password is
written when chosen, with the stamp checked, and the flow's stamp is refreshed. Rejected: carrying the
hash in the cookie until the factor is added (a password hash in a cookie, sealed or not, and a page
reload losing it). Cost: a flow abandoned after the password leaves the password set, which is what the
user chose anyway.

### 5. The session is created with the factor, the codes shown after

Enrolling the factor, ending the other sessions, issuing recovery codes and creating the session are one
transaction (`completeLogin` with a `before` step). The recovery-codes page is the response to that POST,
with the session cookie already set; "I saved them" is a link to the return target. Rejected: a further
flow step for the codes (the codes would have to live in the cookie or the database in plain text until
the next request).

### 6. Enrolment links: `password | totp | passkey | second-factor`

The brief names `password|passkey|totp`; the proposal named `password|second-factor|passkey`. All four
are accepted: `second-factor` is the chooser, used by the "requires two-step sign-in" pages, where the
user picks. With a session, the name is the session's (posted names are ignored) and the flow is
locked to that user: `Login` and `PasskeyLogin` take the browser's flow and refuse another user;
`openFlow` refuses a flow whose proved user is not the locked one.

### 7. A new authenticator replaces the old one

TOTP is one secret per user. Step 4 offers "Add an authenticator app" also to a user who has one (after
a recovery code, or `?enrol=totp`); storing it deletes the old secret in the same transaction. Audit:
`user.mfa.totp.remove {"replaced":true}` then `user.mfa.totp.add`. Lost passkeys are never removed
(decided by the owner).

### 8. The no-factor pages link to an enrolment link

oidc's "requires two-step sign-in" page and the admin gate's page linked to `/profile/security`. They now
link to `/login?enrol=second-factor|passkey&return=<the request>`, which runs the flow and comes back. The
result carries the canonical request (`oidc.Result.URL`).

### 9. No download button

The sketch shows "Download · Copy · I saved them". The pages run no inline script and `html/template`
refuses `data:` links; the codes are shown as selectable text and the user copies them. "I saved them"
continues.

### 10. The authenticator page allows `data:` images

The QR code is a `data:image/png` URL, as in My profile. That one page is served with `img-src 'self'
data:`; every other page keeps `img-src 'self'`.
