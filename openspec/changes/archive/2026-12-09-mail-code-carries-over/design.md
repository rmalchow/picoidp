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

The 5 minutes are measured to the moment `finish` plans the enrolment. In practice the bound only bites
on one path: `sign-in` code, then "Choose a password", where the user can sit on the password page. After
a `confirm` code, `finish` runs the moment the code is accepted, so the code is always seconds old there.
The flow itself expires 15 minutes after its last step.

### 4. Where it applies, and where not

The rule replaces exactly one thing: the enrolment step's offer of "Email me a code instead". It
applies only where that offer would be made:

- `mail` is on
- the flow's factor kinds do not meet the return target's need
- the user holds no TOTP secret or passkey of a method switched on

On top of that, the flow must have accepted a code itself (`M` set, so sign-up's `C` does not count), the
code must be under 5 minutes old, and **the user must not have chosen anything yet** (`E` empty, or `E` =
`proof`). The paths it covers:

- **`sign-in` code, then a new password** (carl, no password).
- **`confirm` code for an unverified address** (bob). Under `[totp, mail]` this confirm code comes before
  the enrolment page, so no choice has been made.

Not covered, on purpose:

- **The deferred confirm code.** A verified user with only a password, under `[totp, mail]`, sees the
  enrolment choice first (`deferred()` in `enrol.go`). The confirm code is sent only after they click "Add
  an authenticator app" or "Add a passkey", and `ChooseEnrolment` stores that pick in `E`. Counting that
  code as `mail` would throw away a choice the user just made. The reviewer caught this in the first
  draft.
- **Held factors.** alice with a TOTP secret is asked for it at `/login/mfa` as always. The rule replaces
  *adding* a factor, never *proving* one the user holds.
- **Enrolment links naming a factor** (`second-factor`, `totp`, `passkey`, `password`). The user came to
  add something, so the choice stays. `proof` ("Confirm it's you") adds nothing, so an unverified user
  following it gets the rule like any sign-in.
- **After a recovery code** (`Y` set). The replacement offer exists to get the user a real second factor
  back, and a silent `mail` completion would hide it. Usually the offer of a mail code is not made there
  anyway, since the user holds a TOTP secret or a passkey. The exclusion covers the rare case where they
  hold only factors of switched-off methods.

### 5. The proof time is left alone

A session records when it last proved a factor (`authentication` › Sessions), used by "Confirm it's you"
and the admin client's 5-minute rule. The first draft set it to the code's time. That was wrong: every
flow that reaches the rule already has the proof time right.

- For a user with no second factor, `finish` sets it to the last factor's time, which for carl *is* the
  `sign-in` code's time.
- For a holder of a switched-off factor, it was set when that factor was proved at `/login/mfa`.
  Overwriting it with a later mailbox-only time would stretch the admin window on the strength of the
  mailbox alone.

### 6. Accepted trade-off

carl and bob no longer see "Add an authenticator app" during this first sign-in, because it completes
straight away with `mail`. They can add one in My profile › Security at any time. A required factor is
still present (`mail`), and the owner asked for exactly this: "we can just continue".

## Rejected

- **A longer bound, or the whole flow.** The owner set 5 minutes.
- **Also skipping the `confirm` code after a `sign-in` code.** Already the case today (`C`).
