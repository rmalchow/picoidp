## Context

Passkeys came with the `mfa` change (archived as `openspec/changes/archive/2026-12-03-mfa/`). Its
Decision 8 configured go-webauthn (`github.com/go-webauthn/webauthn` v0.18.2) once, in
`backend/internal/auth/passkeys.go` `newWebAuthn`, with `UserVerification: protocol.VerificationRequired`,
and both assertion entry points pass `webauthn.WithUserVerification(protocol.VerificationRequired)`:

| ceremony | where | today |
|---|---|---|
| registration (My profile → Security → Add passkey) | `BeginPasskeyRegistration` / `FinishPasskeyRegistration` | `required` |
| second-factor step, `/login/mfa` | `PendingSignIn` (options) / `checkPasskey` (answer) | `required` |
| passwordless, "Sign in with a passkey" on `/login` | `LoginPasskeyOptions` / `PasskeyLogin` | `required` |

**Worked example: the owner's key.** A USB security key without a PIN. At registration the browser
passes `userVerification: "required"` to the key; the key can only offer a touch, so its answer has
UP=1, UV=0 in the flags byte of the signed authenticator data. go-webauthn's `CreateCredential`
computes `shouldVerifyUser := session.UserVerification == protocol.VerificationRequired` (true) and
refuses with "User verification required but flag not set by authenticator". With a PIN set, the
same key would register, and then the browser would show the PIN dialog at every `/login/mfa`.

UP / UV, briefly: UP (user present) is the touch; UV (user verified) means the key itself checked a
PIN or a biometric. Both are single bits inside the authenticator data, which the key signs. So the
idp can trust the bit of each answer as much as it trusts the authenticator that holds the key, no
more: with no attestation (the idp never checks who made the key), a software authenticator or a
synced passkey copied out of a password manager can set UV=1 at will. That is the same trust as
today, where `required` also only means "the authenticator claims it verified".

**What go-webauthn v0.18.2 does with `userVerification`**, verified in its source, because the whole
design leans on it:

- Registration (`CreateCredential`, `webauthn/registration.go`) and every assertion (`validateLogin`,
  `webauthn/login.go`, behind `ValidateLogin`, `ValidateDiscoverableLogin`, `ValidatePasskeyLogin`)
  refuse a UV=0 answer **only** when the sealed ceremony state says `required`. With `preferred` or
  `discouraged` the library never looks at UV.
- "Sealed ceremony state" is go-webauthn's `SessionData` (challenge, allowed credentials, the
  `userVerification` that was requested), which the idp seals with `Keys.Seal` (purposes
  `passkey-register`, `passkey-mfa`, `passkey-login`) into a hidden field or the pending sign-in, and
  which lives five minutes (`stateTTL`, `backend/internal/auth/totp.go`). The browser cannot change
  it, but it carries the setting **as it was when the challenge was issued**.

**Existing users and passkeys.** A passkey-only user (no password) cannot exist today: there is no way
to remove a password, and a passkey can only be registered from a signed-in session. So even at
`none`, where passwordless sign-in is gone, every user still has a password and the email reset.

## Goals / Non-Goals

**Goals:**
- PIN-less keys usable as a second factor by default, without a PIN prompt at `/login/mfa`.
- One setting with three values, the owner's "a PIN moves the key up one level".
- Truthful `amr`/`acr`: a session never claims more than the answer proved.
- The level is decided by the idp on every answer, with the setting in force at that moment.
- No migration, no new endpoint, no new API field.

**Non-Goals:**
- A per-user or per-passkey level, or a UI showing a passkey's capability.
- Attestation or an allow-list of authenticator models.
- Re-checking or re-classifying existing sessions when the setting changes.
- Gating the idp's own sensitive pages (second-factor management, admin app) on `acr` `mfa`: today
  they are gated on a recent sign-in only; see Risks.

## Decisions

### 1. A level per answer: `rank(setting) + (UV ? 1 : 0) ≥ need(ceremony)`

`IDP_PASSKEY_LEVEL` names the level of an answer **without** UV: `none` = 0, `second-factor` = 1,
`sign-in` = 2. An answer with UV counts one more. There is no level above 2: `sign-in` with UV sums
to 3, which is only ever compared against needs of 1 or 2, so it behaves exactly like 2 (the
proposal says the same thing in words).

Each ceremony needs a level:

| ceremony | need |
|---|---|
| registration | 1: a passkey that could never be used is not worth storing |
| `/login/mfa` | 1 |
| `/login` passwordless | 2 |

All nine combinations, which is the owner's table:

| setting \ answer | without UV | with UV |
|---|---|---|
| `none` (0) | 0: registration, mfa, passwordless refused | 1: registration and mfa accepted, passwordless refused |
| `second-factor` (1) | 1: registration and mfa accepted, passwordless refused | 2: all accepted |
| `sign-in` (2) | 2: all accepted | 2: all accepted |

In code this is `PasskeyLevel.accepts(ceremony, uv bool) bool`, one comparison, with a table test.

### 2. The options ask for the least UV that can still succeed, and here is exactly how

`PasskeyLevel.verification(ceremony)` picks the `userVerification` of the options. The rule, in the
order it is applied:

1. no answer can reach the need (setting + 1 < need) → the ceremony is not offered;
2. only an answer with UV reaches it (setting < need) → `required`, so the browser asks for the PIN,
   and a key without one fails in the browser instead of at the idp;
3. the setting alone reaches it → the ceremony's own choice: `discouraged` for `/login/mfa` (the
   password was just typed; no PIN dialog), `preferred` for registration and passwordless.

Case 1 occurs exactly once: passwordless at `none`. `LoginPasskeyOptions` returns `ErrPasskeyOff` and
`/login` renders no passkey button (Decision 6).

The calls in go-webauthn v0.18.2, with `v := level.verification(ceremony)`:

| ceremony | call | `none` | `second-factor` | `sign-in` |
|---|---|---|---|---|
| registration, `BeginPasskeyRegistration` | `BeginRegistration(user, webauthn.WithAuthenticatorSelection(sel))` | `required` | `preferred` | `preferred` |
| `/login/mfa`, `PendingSignIn` | `BeginLogin(user, webauthn.WithUserVerification(v))` | `required` | `discouraged` | `discouraged` |
| `/login`, `LoginPasskeyOptions` | `BeginDiscoverableLogin(webauthn.WithUserVerification(v))` | not offered | `required` | `preferred` |

The registration row has a trap. go-webauthn has no UV-only option for registration;
`WithAuthenticatorSelection` **replaces the whole `AuthenticatorSelection` struct**, including
`ResidentKey` and `RequireResidentKey`. Passing `protocol.AuthenticatorSelection{UserVerification: v}`
would quietly make every new passkey non-discoverable, and passwordless sign-in would stop finding
them. So the code copies the configured struct and changes only the one field:

```go
sel := s.wa.Config.AuthenticatorSelection // RequireResidentKey, ResidentKey: required
sel.UserVerification = s.level.verification(ceremonyRegister)
opts, sd, err := s.wa.BeginRegistration(u, webauthn.WithAuthenticatorSelection(sel))
```

and a test asserts that the registration options still say `residentKey: "required"`.

`newWebAuthn` keeps `UserVerification: protocol.VerificationRequired` in the configuration, as the
fail-closed default: a ceremony that forgets its option then demands UV and refuses, rather than
accepting. Its doc comment, which today says user verification is always required, is rewritten to
say that the configured value is only a default every ceremony overrides.

Rejected: **always `preferred`, with the per-answer check alone**. It would let a PIN-less key go
through the browser dialog at `/login` under the default, only to be refused afterwards with the
generic failure message; `required` makes the browser say what is missing.

Considered and rejected (review nit N1): **`discouraged` for registration** whenever the setting
alone reaches level 1, since the registration's UV is not trusted anyway (Decision 3) and `preferred`
can cost a PIN prompt. Kept `preferred` because the prompt it would save mostly does not exist: a
CTAP2 security key with a PIN set demands the PIN for creating a discoverable credential whatever
the request says, and platform authenticators (Touch ID, Windows Hello) verify at creation anyway. So
`discouraged` would change little in practice, while making registration differ from the passwordless
options for no gain. If the hand check (task 5.1) shows a real extra prompt, this is a one-line change.

### 3. The idp decides on every answer, from the answer's own flag and the current setting

go-webauthn enforces UV only where the sealed state says `required`. That is not enough, for two
reasons, so the idp runs its own check **on every answer**, also in the cells where go-webauthn
already enforced UV:

**a) The sealed state carries the old setting.** Two-client walkthrough:

1. `IDP_PASSKEY_LEVEL=sign-in`. Mallory opens `/login`; the page carries passkey options with
   `userVerification: "preferred"`, sealed into the state.
2. Within the next five minutes the operator restarts the idp with `IDP_PASSKEY_LEVEL=second-factor`.
3. Mallory, holding alice's stolen PIN-less key, posts the answer to `/login/passkey`. The state is
   still valid; go-webauthn sees `preferred` and accepts UV=0.
4. The idp's check, with the level now in force: 1 + 0 < 2 → refused, `ErrWrongCode`, no session.

The same happens at `/login/mfa` when the level drops from `second-factor` to `none` while a
pending sign-in (sealed `discouraged`) is open. So `accepts(ceremony, uv)` always uses the level the
running binary was started with, and **never reads `SessionData.UserVerification`**.

**b) Order matters.** In `PasskeyLogin` today the steps after `ValidatePasskeyLogin` are `s.used()`
(stores the new signature counter and last use), then `s.throttle.Succeeded(...)` (forgets the
failures counted for this address), then the session. The level check goes **between** validation
and `used()`:

```
ValidatePasskeyLogin  →  accepts(passwordless, uv)?  →  used()  →  throttle.Succeeded  →  session
                              no: ErrWrongCode, counted as a failure, nothing recorded
```

A refusal is the same `ErrWrongCode` as every other failure at `/login/passkey` (the spec demands one
response for every failure), and `ok=false` in `checkPasskey` at `/login/mfa`, which the second-factor
step already treats as a wrong answer. At registration, a refusal goes through `passkeyRefused` like
any other verification failure, and no passkey is stored.

**Where `uv` comes from.** The bit of *this* answer:
`parsed.Response.AuthenticatorData.Flags.UserVerified()` for assertions, `cred.Flags.UserVerified`
for registration (there the credential is built from the answer).

Why not `cred.Flags.UserVerified` after `ValidateLogin`? go-webauthn's `validateLogin` returns
`credential.Flags.Update(answerFlags)`, which keeps the **stored** UV bit and drops the answer's (its
own doc comment says a relying party wanting to know whether a ceremony verified the user must read
the UV flag of that ceremony's authenticator data). The stored credential comes from `credentialOf`,
which today sets `UserVerified: true` for every passkey (there is no column for it). So the returned
credential would always say UV, and a PIN-less answer would be counted one level too high: at the
default, a touch would sign in alone with `hwk mfa`. This is the one mistake the unit test of
`accepts` cannot catch, which is why task 3 tests every cell end to end with a software authenticator.

**`credentialOf` fails closed.** It now sets `UserVerified: false`. `Update` keeps that `false`, so if
any later code, or a go-webauthn upgrade, reads the returned credential's UV bit, it undercounts
(refuses, omits `mfa`) instead of overcounting. Verified in v0.18.2: the stored UV bit is read nowhere
else (only by `Update` / `UpdateWithUVInitialization`, and the idp does not set
`AuthorizeUVInitialization`), so `false` changes no current behaviour.

**The registration check is a courtesy.** With attestation `none`, the registration answer's
authenticator data is signed by nothing the idp trusts: a script can make up a registration with UV=1
and a key pair of its own. Refusing a UV=0 registration at `none` therefore stops honest mistakes
(registering a key that will never work), not attackers. That is fine, because nothing is decided from
the registration's flag later: every sign-in decision is made from the assertion in front of the idp.
Nobody should start storing or trusting the registration's flag (see the rejected per-passkey flag).

### 4. `amr` follows the answer

| how | UV | `amr` | `acr` |
|---|---|---|---|
| password, then passkey at `/login/mfa` | either | `pwd hwk mfa` | `mfa` |
| passkey alone on `/login` | yes | `hwk mfa` | `mfa` |
| passkey alone on `/login` (only at `sign-in`) | no | `hwk` | `pwd` |

`mfa` (RFC 8176: "multiple-factor authentication") is true for password + key, and for a key whose
PIN or biometric was checked (possession + knowledge or inherence). A touch alone proves possession
only, so the session gets `hwk` without `mfa`. Its level is then `pwd` by the existing rule ("`mfa`
when the methods contain `mfa`, `pwd` otherwise"): the name is historical, it means "single factor".

**What `acr_values=mfa` then does, honestly.** `backend/internal/oidc/authorize.go` sends a `pwd`
session of a user who has a second factor back to `/login`. Walkthrough at `IDP_PASSKEY_LEVEL=sign-in`,
alice with a PIN-less key and no PIN:

1. Grafana sends alice to `/oauth2/authorize?…&acr_values=mfa`. She has no session → `/login`.
2. She clicks "Sign in with a passkey" and touches the key. Session `amr` `hwk`, `acr` `pwd`; the idp
   redirects to the return target, `/oauth2/authorize?…&acr_values=mfa`.
3. The session is `pwd` and alice has a second factor → redirect to `/login` again. She sees the same
   sign-in page as in step 1, with no message.
4. If she touches the key again, steps 2 and 3 repeat. If she types her password instead, `/login/mfa`
   asks for a touch of the same key, the session is `pwd hwk mfa`, and Grafana gets its code.

So it is not a hole (a code with `acr` `mfa` is never issued for a touch alone), but the user sees an
unexplained loop until she uses the password. It only arises at the opt-in `sign-in` level, with a
key without UV, and a client demanding `mfa`. `deployment/README.md` says so next to `sign-in`, and
the oidc delta pins the redirect in a scenario.

Rejected: **a notice on `/login` when the return target carries `acr_values=mfa`** ("This application
needs two-step sign-in"). Cheap, but it makes the sign-in page parse OAuth request parameters out of
its return target, coupling `web` to `oidc`'s query format, for a case that needs an opt-in setting
plus a PIN-less key plus an `mfa`-demanding client. A follow-up if it ever bites.

Rejected: **a new `acr` value** (`hwk` or `1fa`) for the touch-only case. The `acr` vocabulary is two
values today, clients compare against `mfa`; a third value would add surface for no client.

Rejected: **RFC 8176 `pin` or `user` in `amr` for answers with UV** (review nit N4 suggested
recording this). They would say how the key verified the user, but no client reads them, the idp
cannot tell a PIN from a fingerprint anyway (the UV bit does not say), and every extra value is
surface. `mfa` already carries what clients use.

### 5. The setting lives in `auth.Config`, validated in `internal/config`

`auth.PasskeyLevel` is a string type with the three constants; its zero value `""` behaves as
`second-factor`, so the test fixtures that build `auth.Config{…}` without it get the default. Any other
value that is not one of the three makes `auth.New` panic, as an unparsable `BaseURL` does: a typo in
code must not fall through to a default. `internal/config` validates `IDP_PASSKEY_LEVEL` against the
three names, with `"IDP_PASSKEY_LEVEL": "second-factor"` in its `known` map (the map that lists every
setting with its default; a setting missing there is reported as unknown), and stores it in
`Config.PasskeyLevel`; `cmd/idp/main.go` passes it on. `internal/config` already imports `directory`;
importing `auth` only for the type is avoided by storing the validated string and converting in
`main.go`.

### 6. Where the level offers nothing: `/login` at `none`

Two places would misbehave if only `LoginPasskeyOptions` changed:

- `renderLogin` (`backend/internal/web/pages.go`) logs any `LoginPasskeyOptions` error at ERROR. At
  `none` that would be one error line per sign-in page view. It treats
  `errors.Is(err, auth.ErrPasskeyOff)` as "no button, no log"; other errors are still logged.
- `POST /login/passkey` (`backend/internal/web/mfa.go`) answers 500 for any error other than
  `ErrWrongCode` or the throttle. A form posted at `none` (an old page, or a script) must look like
  every other failure. Decision 3's check does this naturally: at `none` no answer reaches 2, so
  `PasskeyLogin` returns `ErrWrongCode`. `PasskeyLogin` itself never returns `ErrPasskeyOff`.

At `none` the `/login` page then carries no `action="/login/passkey"` form and no `passkey.js` script
tag, and `POST /login/passkey` answers exactly like a garbage credential (401, same body).

### 7. Profile app: wording, no new field

At `none` a PIN-less key fails in the browser and My profile says "No passkey was created."
(`frontend/projects/profile/src/app/mfa.ts`), which does not hint at the PIN. At the default nothing
says that a PIN-less key will not sign in alone. Two wording changes, no API change:

- The failure message becomes "No passkey was created. Some security keys need a PIN set first." True
  at every level as a hint.
- Under "Passkeys", one muted line: "Security keys without a PIN may be limited to the second step, or
  refused, depending on this server's settings." True at every level, since it says "may".

Rejected: **the level as a field in `GET /api/me/mfa`**, so the profile could say exactly what a
PIN-less key does here. It would be precise, but it is new API surface and a three-way wording table
in the frontend for a hint that the owner, who sets the level, does not need, and other users rarely
read. Rejected also: a static line that is right only at the default ("A security key without a PIN
works as a second step; with a PIN it can also sign you in alone"): it would be false at `none`.

### 8. Tests: a software authenticator

Nothing in the test suite can produce a valid WebAuthn answer today (`mfa_test.go` inserts passkey
rows directly, `web/mfa_test.go` posts garbage). Without one, Decision 3's trap is untestable. So a
test-only helper in `backend/internal/auth` (a `_test.go` file), standard library only:

- a P-256 key from `crypto/ecdsa`;
- `clientDataJSON` with the type (`webauthn.create` / `webauthn.get`), the challenge from the
  options, and the idp's origin;
- authenticator data: SHA-256 of the RP ID, the flags byte (UP, plus UV when the test says so, plus
  AT on registration), a counter, and on registration the attested credential data;
- for registration, a `none` attestation object and the COSE public key, both hand-encoded CBOR
  (a few fixed bytes: two small maps), so the test needs no CBOR library;
- for assertions, the signature over `authData || SHA-256(clientDataJSON)`.

With it, every cell of level × UV × ceremony (3 × 2 × 3 = 18) runs end to end through
`FinishPasskeyRegistration`, `SecondFactor(MethodPasskey)` and `PasskeyLogin`, asserting acceptance
and, where a session is created, its `amr`. Decision 3's walkthrough becomes a test too: a challenge
issued by a service at one level is answered to a service at a lower level sharing the same keys and
database, and is refused without the passkey's counter being updated or the throttle being reset.

## Rejected alternatives (summary)

- **Keep strict UV** everywhere: rejected by the owner (PIN-less keys refused, PIN prompt at every
  second-factor step).
- **Store a per-passkey UV flag** at registration (a `user_verified` column, as go-webauthn's
  `CredentialFlags.UserVerified` suggests): rejected because UV is a property of each answer, the
  answer already carries the signed bit, a column needs a migration in all three dialects for a value
  that would be stale, and the registration's flag is unverified anyway (Decision 3).
- **Boolean `IDP_PASSKEY_REQUIRE_UV`**: cannot express the default (PIN-less as second factor, PIN key
  also alone).
- **Trust go-webauthn's enforcement where it applies**, checking only in the non-`required` cells:
  the sealed state carries the setting of five minutes ago (Decision 3).
- **`discouraged` for registration** (Decision 2), **a notice for the `mfa` loop**, **a third `acr`
  value**, **`pin`/`user` in `amr`** (Decision 4), **the level in the profile API** (Decision 7).

## Risks / Trade-offs

- [`sign-in` lets a stolen PIN-less key sign in alone] → it is opt-in and documented as such. Such a
  session is `acr` `pwd`, so clients demanding `mfa` still ask for more. But inside the idp nothing is
  gated on `acr`: the `recent` wrapper of `/api/me/mfa` (`backend/internal/web/me_mfa.go`) only checks
  that the sign-in is less than 15 minutes old, so within that window such a session may add a TOTP
  secret or passkeys, remove second factors and issue recovery codes (and so keep access), and an
  administrator's session may use the admin app. Gating those on `mfa` is out of scope; a follow-up if
  `sign-in` is ever used for more than a personal deployment. `deployment/README.md` says so.
- [Lowering to `none` makes passkeys without UV unusable at `/login/mfa`] → their owners use TOTP or a
  recovery code, or an administrator removes their second factors. The profile app keeps listing such a
  passkey as a normal one. `deployment/README.md` says so next to the setting.
- [At `sign-in`, a client demanding `mfa` loops a touch-only user back to `/login` with no message]
  → Decision 4; documented, not fixed.
- [Under the default a PIN key no longer asks for the PIN at `/login/mfa`] → intended; the password
  is the knowledge factor there.
- [A browser may still ask for a PIN when `discouraged` (some platform authenticators do)] → harmless:
  the answer then carries UV and is accepted all the same.
- [Browsers may treat PIN-less discoverable keys differently] → not verified: Chromium may ask a
  security key for `credProtect` level 2 on discoverable credentials, which hides the credential from
  a passwordless assertion without UV, or may insist on setting a PIN before creating one. Then
  `sign-in` with a PIN-less key would work in Firefox and never in Chromium. The hand check (task 5.1)
  answers this; no `credProtect` option is added unless it shows a need.
- [Lowering the setting does not end sessions created under a higher one] → sessions end by their
  timeouts; acceptable for a deployment-time setting. Challenges issued under the higher one are
  refused (Decision 3).

## Migration Plan

None in the database. Deploying the default changes behaviour only in the permissive direction
(PIN-less keys can register; no PIN prompt at `/login/mfa`); `none` restores something stricter than
today (no passwordless at all). Rollback: deploy the previous image; passkeys registered meanwhile
without UV then fail at `/login/mfa` (UV `required` again) and need TOTP or a recovery code.

## Open Questions

None for the design. The hand check (task 5.1) records here how Firefox and Chromium behave with a
PIN-less key at each level.

## Implementation notes

- **Rebase on current specs (2026-12-04).** client-admission, flat-groups, read-upwards and admin-ux
  were archived after this change was written. None of them touched the text or scenarios of the
  requirements modified here ("Passkeys", "Passkey sign-in", "Authentication methods", "Sign-in for
  authorization", "Token format"); each delta was compared word by word with `openspec/specs/` and
  carries the full current text plus only this change's edits. The function that builds the
  second-factor page's passkey options is `PendingSignIn` (`backend/internal/auth/pending.go`), not
  `PendingFor` as first written; the profile app's Security page after admin-ux still raises
  "No passkey was created." in `addPasskey` (`frontend/projects/profile/src/app/mfa.ts`) and still
  has the "Passkeys" block with its muted lines, so Decision 7 applies unchanged.
- **`passkey.js` on `/login`.** The script tag in `backend/internal/web/templates/login.html` stood
  outside `{{with .Passkey}}`, so it was loaded even without a passkey form. It moved inside, so at
  `none` the page carries neither the form nor the script (task 3.4).
- **Where `none` refuses a registration.** At `none` the registration options ask `required`, and
  go-webauthn refuses a UV=0 answer first (`step=verify` in the log). The idp's own registration check
  (`step=level`) is reached only when the level was lowered after the options were issued; the
  lowered-level test covers that case (options at `second-factor`, answer at `none`).
- **How the tests "restart" the idp.** Decision 8 described a second service at a lower level sharing
  keys and database. The auth tests instead change the level of the one service in place: a second
  `Service` has its own in-memory throttle, so "the throttle was not reset" could not be observed. The
  web test at `none` uses a second service only to seal a valid `passkey-login` state (same keys),
  posted with a garbage credential; the case of a valid answer at `none` is covered end to end in
  `backend/internal/auth/passkeylevel_test.go`.
- **oidc scenarios.** No test sent `acr_values=mfa` so far; `TestTouchOnlyPasskeySession`
  (`backend/internal/oidc/store_test.go`) pins both new oidc scenarios (ID token `amr` `["hwk"]`,
  `acr` `pwd`; `acr_values=mfa` sends such a session to sign-in).
- **Dev stack.** `development/.env.example` and `development/docker-compose.yml` pass
  `IDP_PASSKEY_LEVEL` to the idp service (default `second-factor`), so the hand check (task 5.1) can
  switch levels with `development/dev up`. Not in the task list; one line each.
- `TestMeMFA` (`backend/internal/web/me_mfa_test.go`) expected `userVerification: "required"` in the
  registration options; at the default it is now `preferred`.
