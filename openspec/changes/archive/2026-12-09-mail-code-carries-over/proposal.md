## Why

The owner hit this on id.rand0m.me:

> within a login flow, there should not be two mail tokens (e.g.: no password, user gets mail token,
> enters token, sets password - then currently, there is another mail token before the second factor -
> this is pointless: if there is a verified mail token in the flow that is no older than 5 minutes, we can
> just continue.

Here is what happens today when **Code by mail** is switched on as a second-factor method
(`second_factors` contains `mail`) and a second factor is required:

1. carl, created by an administrator without a password, types his name at `/login`.
2. A **`sign-in` code** is mailed (`authentication` › Mail code; purposes are `sign-in`, `confirm` and
   `second-factor`). He enters it at `/login/code`.
3. "Choose a password". He sets one.
4. The sign-in now needs a second factor, and carl holds none. The **enrolment step** offers "Add an
   authenticator app" and "Email me a code instead".
5. He picks the mail code, and a **`second-factor` code** is mailed, the second mail within a minute or
   two, to the same mailbox.

The second code proves nothing the first did not. Both show that whoever is at the browser can read carl's
mailbox, and the first one did that two minutes ago. The same double mail happens to bob, whose address is
unverified: password, then a **`confirm` code** (sent because the address is unverified), then the same
enrolment choice, then a `second-factor` code.

The flow already knows it used a code: `flowState.C` in `backend/internal/auth/flow.go` ("the flow used a
mail code"). That flag is why the *confirm* code is never sent twice today ("Confirm code before
enrolment … unless the flow already used a mail code"). The `second-factor` code is the one place that
still ignores it.

## What Changes

- A correct `sign-in` or `confirm` code in the flow **counts as the `mail` second factor** for 5 minutes,
  while `mail` is switched on and only when the sign-in would otherwise need a second factor. The sign-in
  then completes with the factor kinds `password mail` and the methods `pwd mail`. No enrolment page is
  shown and no second mail is sent.
- After 5 minutes the flow behaves exactly as today. That is the owner's bound: a mailbox proof older than
  that is not reused.
- The rule applies only where the enrolment step would offer "Email me a code instead", and only before
  the user has chosen anything there. Someone who clicked "Add an authenticator app" and then got the
  confirm code still gets the authenticator setup.
- **Unchanged:**
  - A factor the user *holds* (authenticator app, passkey) is still asked at the second-factor step.
  - An enrolment link that asks for a second factor (`/login?enrol=second-factor`) still offers the
    choice: the user came to add one.
  - The optional replacement after a recovery code is still offered.
  - With `mail` switched off there is no `mail` kind to count, so the flow goes on to "Add an
    authenticator app" as today, already without a further code.

## Capabilities

### Modified Capabilities

- `authentication`:
  - new requirement Recent mail code counts
  - Enrolment step: "Email me a code instead" unless a recent code counts in its place
  - Code step: a `confirm` code continues with the enrolment step where it applies (the old text said it
    always completes the sign-in, which the code never did)
  - Confirm code before enrolment: the scenario "After a sign-in code" now pins `second_factors` to
    `[totp, passkey]`, so it no longer contradicts the new rule

## Impact

- `backend/internal/auth/flow.go`: a new field holding when the flow's mail code was accepted (Unix
  microseconds), next to `C`.
- `backend/internal/auth/signin.go`: `EnterCode` sets it.
- `backend/internal/auth/enrol.go` / `finish`: before planning the enrolment, add `mail` where the rule
  applies.
- Tests in `backend/internal/auth` and `backend/internal/web`.
- `docs/users/signing-in.md`.
- No data or API change.
