## Decisions

### 1. Count the earlier code as the `mail` factor; do not just skip the step

The sign-in's **factor kinds** are recorded with the session and every grant, for example `password`,
`password totp` or `password mail`. They are what the sign-in policy judges, then and later at every
refresh (`oidc` › Sign-in policy). There were two ways to "just continue":

- **(a) Add the kind `mail`.** The session is `password mail`, exactly what "Email me a code instead"
  produces today, only without the second mail.
- **(b) Skip the enrolment and complete with `password` alone.** Rejected. The session would not meet
  the setting, so the next code exchange is refused with `invalid_grant`. Even if the check were bent, the
  sign-in would no longer record what it actually checked.

(a) keeps everything downstream unchanged. A later switch-off of `mail` ends such sign-ins at their next
refresh, as it does for every `mail` sign-in today.

### 2. Is `password mail` after a `sign-in` code really two factors?

Not really, and today's flow is no better. carl's password was set *because* he read the `sign-in` code
from his mailbox, so his session rests on the mailbox alone either way: with today's second mail it is
the mailbox twice, with this change it is the mailbox once. The same holds for "Forgot your password?"
followed by a mail second factor. The `confirm` case (bob: password he already had, then the code) is a
genuine two-factor sign-in. Recorded so that no reviewer thinks this change weakens anything. It removes
a redundant mail, and nothing more.

### 3. Store when, not just whether

`C` stays a boolean ("never a second confirm code"). A new field `M`, the acceptance time of the flow's
mail code in Unix microseconds, carries the 5-minute bound. It is a separate field because `C` is also
set by sign-up, where no code was entered in this flow (`signup.go`: `C: true`), and that must not count
as a fresh mailbox proof.

The 5 minutes are measured to the moment the sign-in would offer the enrolment, the same instant
`finish` plans it. The flow itself expires 15 minutes after its last step, so the bound is meaningful.

### 4. Where it applies, and where not

Applies:

- after a correct `sign-in` code, then the new password
- after a correct `confirm` code (unverified address, or a first factor after a password alone)

But only when all of these hold:

- `mail` is on
- the flow's factor kinds do not meet the need of the return target
- the flow has no enrolment link wish (`E` empty)
- the flow did not pass with a recovery code (`Y` false)

Does not apply:

- **Held factors.** alice with a TOTP secret is asked for it at `/login/mfa` as always. The rule only
  replaces *adding* a factor, never *proving* one the user holds.
- **`/login?enrol=second-factor`.** The user came to add a factor, so the choice stays.
- **After a recovery code.** The replacement offer exists to get the user a new real second factor.
  Silently completing with `mail` would hide that offer.

### 5. The proof time

A session records when it last "proved a factor" (used by "Confirm it's you" and the admin client's
5-minute rule). A sign-in completed by this rule records the code's acceptance time, not the completion
time. That is what was actually proved, and when.

## Rejected

- **A longer bound, or the whole flow.** The owner set 5 minutes.
- **Also skipping the `confirm` code after a `sign-in` code.** Already the case today (`C`).
