## Context

This reverses a decision recorded in the `profile-factors` change
(`openspec/changes/archive/2026-12-10-profile-factors/design.md`, Decision 3, last paragraph). There the
mailed code for a first factor was built — a sealed "mail proof" token for the set-up — and taken out
the same hour, because the owner preferred that a fresh sign-in counts. The consequence was written down
plainly: "someone who signs in with only a password can add a first factor for 5 minutes without a
mailed code". On 2026-12-13, reading the security review's finding X-01 (the walkthrough in
`proposal.md`), the owner decided to close it after all. This change puts the token back, close to the
form it had then.

## Decisions

### 1. A sealed token, not a flag on the session

What the set-up needs to know is "this session proved the mailbox, lately". Two ways to carry that:

| | Where it lives | Cost |
|---|---|---|
| a column `sessions.mail_proved_at` | the session row | a migration in three dialects, a column read by one call |
| **a sealed token** (chosen) | the app's memory, sent back with the set-up | nothing stored; the keyring (`kek`) already seals the set-up states |

The token is `Keys.Seal("profile-mail-proof", {s: <session id>, u: <user id>}, 5m)`: the same envelope
the set-up states (`totp-enrol`, `registerState`) use, with its own purpose so no other sealed value can
stand in for it, and the same 5-minute lifetime as the proof. `profileAdd` opens it and checks both ids
against the caller's session. A proof made in bob's session is useless in carol's, and useless in bob's
other browser.

Rejected: reusing `proved_at` and asking "was the last proof a mail code?" That needs the kind of proof
stored somewhere, which is the column again.

### 2. Only for a user holding no second factor

`profileAdd` checks `HasSecondFactor` at the set-up. Holding a factor, the proof was that factor (a
mailed code is refused to such a user anyway, `has_second_factor`), and a second one is as strong as the
first. Holding none, only the mailbox stands between a password and the account's recovery, so the
mailbox is asked.

The add (`POST /api/me/mfa/totp`, `…/passkeys`) is not checked again: its set-up state is sealed for the
session and valid 5 minutes, so it could only have come from a set-up that passed.

### 3. The set-up body is optional

`POST /api/me/mfa/totp/setup` had no body. It now takes `{"mail_proof": …}` or nothing (an empty body is
read as none), so the profile app sends the body only when it has a mail proof, and every call that
worked before for a user holding a factor still works unchanged.

### 4. The app keeps the token in memory

`Mfa` holds the last mail proof in a field, cleared when a proof has to be asked again (`reprove`). A
reload loses it, and the next **+** asks for a new code: rare, and harmless. The form shows one muted
line under "Confirm it's you" while it asks a mailed code for an add, "The first second factor is
confirmed with a code sent to your email, even right after signing in.", because otherwise a user who
signed in seconds ago would wonder why they are asked again.

Rejected: storing the token in `sessionStorage`, to survive a reload. It would outlive the form for no
gain the 5-minute lifetime leaves room for.
