## Context

A **session's proof** is the column `sessions.proved_at`: when the session last proved a factor the
user holds (a TOTP code, a passkey, a recovery code followed by a mailed `confirm` code) or enrolled
one. `auth.Proved` accepts it for `ProofWindow` = 5 minutes. Removals and new recovery codes in My
profile already required it. Two details matter here:

- A **password sign-in of a user holding no second factor** sets `proved_at` too (admin-session
  design.md Decision 2: there is nothing more to prove). So bob, who has only a password, signs in and
  has a proof for 5 minutes.
- The sign-in flow's enrolment link `proof` (`/login?enrol=proof&return=/profile/security`) was the
  only way to *renew* a proof from My profile.

## Decisions

### 1. The proof is a write to the session as it is, nothing else

`POST /api/me/proof` checks the factor and runs
`UPDATE sessions SET proved_at = now WHERE id = <this session> AND user_id = <its user>`. It issues no
new browser token, changes no `amr`, no factor kinds, no remembered sign-in.

Rejected: reusing the **step-up** (`auth.StepUp`, `/login/mfa` for a session short of a
requirement). A step-up goes through `completeLogin`, rotates the browser token and records
`signin.success`. That is right for a sign-in that gains a factor, but a proof only says "this person
is still at the keyboard"; rotating the cookie under a running single-page app gains nothing.
StepUp also refuses a session without the password (a passkey-alone session), which may still prove.

Worked example: alice (authenticator app and passkey `nitro`) opens Security 20 minutes after signing
in and presses the trash can beside her authenticator app.

| step | request | effect |
|---|---|---|
| form opens | — | asks for `nitro` (the factor the action is not about) |
| Confirm | `POST /api/me/proof/passkey` | request options bound to her session id |
| browser answers | `POST /api/me/proof` `{"method":"passkey","state":…,"credential":…}` | `proved_at` = now, answer `{"proved_until":"…+5m"}` |
| Delete | `DELETE /api/me/mfa/totp` | passes `auth.Proved` as before |

### 2. Which proofs count

- TOTP: `checkTOTP`, which records the matched step, so a code is never accepted twice.
- Passkey: `checkPasskey` with purpose `passkey-proof` and `assertState{Session: <id>}`, so options
  issued for one session cannot be answered in another.
- A mailed `confirm` code, **only for a user holding no second factor**: there is nothing else to prove.
  It is stored as a mail code whose id is the session id (mail codes are keyed by a flow id; a session
  id is just as unique), checked by the same `checkCode` (wrong-entry limit, send limits, address and
  credential stamp still matching). A user holding a factor is refused it (`has_second_factor`):
  otherwise anyone with the mailbox could remove the second factor.
- A recovery code is **not** a proof here. In the sign-in a recovery code is followed by a mailed code;
  in My profile there is no reason to spend one, and someone who lost their factor recovers in the
  sign-in.

Wrong answers count on the same throttle keys as the second-factor step (`mfa:<user>` for codes, the
client address for passkeys) and are audited as `signin.failure` of that step.

### 3. Adding: set-up, then add, the state is the capability

Adding is two calls, as in the sign-in flow: a set-up (`…/setup`) that returns the key or the
registration options with a sealed **state**, and the add that posts the code or the browser's answer
with that state. The proof is checked at the set-up; the state (sealed with the session id, valid
5 minutes, the same `stateTTL` as the sign-in's) is what lets the add through.

`totpState` and `registerState` gain a `Session` field beside `Flow`. A state made for a sign-in flow
has `Flow` set and `Session` zero; one made for My profile the other way round; each side checks both,
so neither can be posted to the other.

The add reuses the sign-in's side effects (`factorAdded`): the other sessions, remembered sign-ins but
this browser's, offline sign-ins and mail codes end; a first second factor brings ten recovery codes;
the user is mailed (`SettingsChanged`). Adding also sets `proved_at` (enrolling proves the factor), so
the app can go on to, say, remove an old passkey without asking again.

Rejected: requiring the mailed code for a **first** factor even right after a sign-in. It was built
(a sealed "mail proof" token for the set-up) and taken out the same hour: the owner prefers that a
fresh sign-in counts. The consequence, stated: someone who signs in with only a password can add a
first factor for 5 minutes without a mailed code, exactly as the sign-in flow's enrolment after a
password would have, minus the confirm code it asks there.

### 4. The app: bands, one form, the factor not concerned first

"How you sign in" is four bands with icon buttons in the header (`+` add, recycle for new codes, a
pencil for the password link) and a trash can per item. Every action opens the same form under its
band or item:

1. "Confirm it's you" unless `proved_until` is still in the future: the code field (or "With your
   passkey") and Cancel / Confirm on one line, "Use a passkey instead" / "Use your authenticator app
   instead" / "Send a new code" as a link under it.
2. The action: Cancel / Delete, Cancel / New set, or the set-up (QR code with the key under it, the
   code field and Cancel / Enrol; or the passkey's name and Cancel / Enrol).

The row's own button stays in place (hidden) while its form is open, so nothing moves. New recovery
codes appear inside the Recovery codes band. Renaming passkeys was dropped from the app on the owner's
word: the name is chosen when adding.

`defaultProof` picks the first proof: both kinds held → the one the action is not about; one kind →
that one; none → a mailed code. Passkeys count only where the browser can use them
(`PublicKeyCredential.parseRequestOptionsFromJSON`).

### 5. The passkey hand-over panel

`navigator.credentials.get/create` opens a browser-owned dialog, often away from where the user
clicked. Every caller now opens a native `<dialog>` with `showModal()` first ("Use your passkey" /
"Create your passkey", "Your browser asks for it now.", Cancel), passes an `AbortController` signal to
the browser call, and closes it when the browser answers. Cancel and Escape abort the browser's
request; the page then says "No passkey was used."

Rejected: a spinner on the button only. It is easy to miss behind the browser's dialog, and it gives no
way to cancel a prompt the browser put out of sight.

## Risks

- The mailed proof code shares the confirm code's send limits (1 a minute, 10 a day per user).
- A remembered browser's session for My profile keeps its proof time across a proof; nothing else of
  the remembered sign-in changes (remember-me design.md Decision 10 is about factor kinds, not proofs).
