## Context

Paths are under `backend/internal/` unless written out. "passkey-matrix Dn" is Decision n of
`openspec/changes/archive/2026-12-05-passkey-matrix/design.md`, which introduced the four passkey kinds,
the passkey uses and the step-up this change builds on.

### The loop, step by step, with the owner's values

The owner's user `admin` has one passkey, a security key (`backup_eligible = 0`). wiki's effective
policy: `require_mfa = 1`, `require_passkey = 1`, `passkey_key = sign-in`, `passkey_key_uv = sign-in`;
the synced cells are unset, so they take the built-ins (`passkey_synced_uv = sign-in`,
`passkey_synced = second-factor`).

1. **`GET /login?return=/oauth2/authorize?client_id=wiki&…`** — `web.renderLogin` asks
   `h.passkeyPolicy(ret)` for the table that governs the ceremony (wiki's) and calls
   `auth.LoginPasskeyOptions(pol)`, which calls `verification(pol, anyKind, ceremonyPasswordless)`.
   No user is known yet, so the candidates are "a security key" and "a synced passkey":

   | candidate | with UV reaches `sign-in`? | without UV reaches `sign-in`? |
   |---|---|---|
   | security key | `key-uv` → `sign-in`: yes, offered | `key` → `sign-in`: **yes** |
   | synced passkey | `synced-uv` → `sign-in`: yes, offered | `synced` → `second-factor`: no |

   Some candidate reaches the need without UV, not all do → `userVerification: "preferred"`. The
   function never looks at `require_mfa`: the "need" of the passwordless ceremony is the *use*
   `sign-in`, nothing more.

2. **The key answers without UV.** With `preferred`, whether the authenticator verifies is its and the
   browser's choice. The owner's answer carried `UV = 0` (most likely the key has no PIN set; a key with
   a PIN set is normally asked for it even under `preferred` — see Open questions).

3. **`POST /login/passkey` → 303** — `auth.PasskeyLogin` verifies the signature, takes the kind `key`,
   checks `accepts(wiki, key, ceremonyPasswordless)`: `Use(key) = sign-in ≥ sign-in`, accepted. Session:
   `amr = "hwk"`, `passkeys = "key"`. Redirect to the return target.

4. **`GET /oauth2/authorize` → 303** — `oidc.Authorize` step 3: `auth.Meets("hwk", "key", wiki, false)`
   → `proofs`: no `pwd`; `key` is `sign-in` under wiki → first factor yes, factors **1**, passkey yes.
   wiki demands a second factor (`pol.MFA()`), 1 < 2 → not met. `HasPassword("hwk")` is false, so no
   step-up is possible → `signIn = true` → `/login?return=…` (`authorize.go`, the `if
   !auth.HasPassword(sess.AMR) { signIn = true }` branch). This is exactly what the `oidc` spec asks
   ("Second factor demanded after a touch-only passkey sign-in → redirects to `/login`").

5. **`GET /login` → 200** — the page of step 1, unchanged, with no message. Back to step 2.

So the authorization endpoint is right; **the defect is at `/login`**: its passkey ceremony hands out
a session that cannot satisfy the target the page was opened for, and the page does not say why a
signed-in user is looking at it. The owner's root-cause point 1 is confirmed (with the nuance that the
request is `preferred`, not "no UV"); point 2 is a contributing cause (silence), not the defect —
`Authorize` keeps its decision.

### Symptom (b), the same defect behind another door

The local stack has no `IDP_ADMIN_URL`: the admin app is `/admin` on the base host, guarded by
`web.adminGateOneHost`.

1. `/login?return=/profile/` — the profile is governed by *no* policy (`web.returnPolicy` →
   `governed = false`); the passkey uses fall back to the default's (`passkeyPolicy`). Same table as
   above for keys → `preferred` → the key answers without UV → session `hwk` / `key`.
2. `/profile/` — `web.profileSession` asks only `auth.FirstFactor` under the default (passkey-matrix
   D5: the profile is exempt from Require MFA so that users can enrol a factor). `key` is `sign-in`
   → admitted. Correct.
3. `/admin/` — `adminGateOneHost`: `Meets(…, default, false)` → 1 factor, default requires MFA → not
   met; no `pwd` → `redirect /login?return=/admin/`. Same branch as `Authorize`'s.
4. `/login?return=/admin/` — governed by the default (`returnPolicy`: admin path on this host) → same
   `preferred` ceremony → same one-factor session → `/admin/` → `/login` … loop again.

On the separate-admin-host layout the admin app signs in through
`/oauth2/authorize?client_id=idp-admin`, whose policy is the default's (`PolicyBySlug("idp-admin")`), so
the path is (a)'s with the default in wiki's place. Same defect, same fix.

### The factor model, for reference

`auth.proofs(amr, passkeys, pol)` (passkey-matrix D9), the rows that matter here:

| session | under wiki | counts |
|---|---|---|
| `hwk` / `key` (key alone, no UV) | `key` is `sign-in` | first factor, **1** factor, passkey |
| `hwk mfa` / `key-uv` (key alone, PIN) | `key-uv` is `sign-in` | first factor, **2** factors, passkey → meets wiki |
| `pwd hwk mfa` / `key` (password, then key touch) | `key` ≥ `second-factor` | first factor, **2** factors, passkey → meets wiki |

The third row is why "password + passkey" worked for the owner. Nothing in this table changes.

## Goals / Non-Goals

**Goals**

- A passwordless sign-in for a target that demands a second factor either produces a session that
  meets it, or fails at once with a reason. Never a session that the target then bounces.
- A user who reaches `/login` while signed in with a session that falls short learns why.
- The same for clients, for the admin app on one host and on two, and for `acr_values=mfa`.
- My profile keeps working with a PIN-less security key where the default lets it sign in.

**Non-Goals**

- Changing which proofs count (`proofs`, `Meets`), the `Authorize` outcomes, or the admin gates.
- A step-up for sessions without the password (see Decision 3).
- Warning administrators about tables where a "without PIN" kind is `sign-in` while Require MFA is on
  (see Rejected alternatives at Decision 1).

## Decisions

### Decision 1: The passwordless ceremony is judged against the return target's *demand*

Today the passwordless ceremony has a fixed **need** (`ceremony.need()` = `UseSignIn`): "the answer's
kind may sign in alone". It now also has the target's **demand**: what the target requires of the
session the sign-in will create. The demand already exists as `auth.Demand{Policy, MFA}` (the step-up
uses it, `web.demand(ret)`: the governing policy plus `acr_values=mfa`).

**Which demand.** A new `web.passkeyDemand(ctx, ret) (auth.Demand, error)`:

| return target | `Demand.Policy` | `Demand.MFA` |
|---|---|---|
| `/oauth2/authorize?client_id=wiki&…` | wiki's effective policy | `acr_values` contains `mfa` |
| `/oauth2/authorize?client_id=idp-admin&…` (separate admin host) | the default's | as above |
| `/admin/…` on one host | the default's | false |
| anything else (`/profile/…`, no return) | the default's passkey uses, **with `RequireMFA` and `RequirePasskey` cleared** | false |

The last row keeps passkey-matrix D5 intact: the default's *table* still decides which kinds may sign in
to My profile, but the default's *requirements* do not apply there (profile exemption). Clearing the two
booleans in a copy is the whole trick; `Demand.Met` then asks exactly "does the first factor count".

**Options.** `verification(pol, candidates, c, twoFactors bool)` gains one parameter; for the
passwordless ceremony `twoFactors = d.MFA || d.Policy.MFA()` (a new `Demand.TwoFactors()`), for every
other ceremony `false`. When `twoFactors` is true, an answer *without* UV is treated as not reaching the
need (it would count one factor) — so `anyWithout` is false and the request becomes `required`. The
offer itself is unchanged: offered when some kind *with* UV may sign in.

Worked through with wiki (as in Context step 1, now `twoFactors = true`):

| candidate | with UV | without UV (now) |
|---|---|---|
| security key | `key-uv` sign-in → offered | `key` would be 1 factor → **does not count** |
| synced passkey | `synced-uv` sign-in → offered | `synced` → no |

No candidate reaches it without UV → `userVerification: "required"`. A security key with a PIN asks
for the PIN; one without a PIN cannot produce an answer (the browser refuses or offers to set a PIN).
For `/login?return=/profile/` under the same default nothing changes: `twoFactors = false` → `preferred`.

**Acceptance.** `PasskeyLogin` takes a `DemandOf func(ctx, ret) (Demand, error)` instead of a
`PolicyOf`, and after the signature checks, **before** recording any use (the passkey-matrix D5 order),
accepts only when

```
accepts(d.Policy, kind, ceremonyPasswordless) && d.Met(Session{AMR: m.AMR, Passkeys: kind.String()})
```

i.e. the session it is about to create meets the demand, with the demand **in force when the answer
arrives** (the policy may have been tightened since the options were sealed). For the profile row,
`Met` is "first factor counts", which `accepts` already is; nothing changes there.

Why enforce on arrival and not rely on the `required` in the options: the options are sealed with the
policy of the moment the page was served (up to five minutes earlier), and go-webauthn enforces UV only
against the *sealed* requirement. A page served with `preferred` before an administrator turned on
Require MFA would otherwise still create a one-factor session — the loop again, just rarer.

**Is the return target bound into the challenge? No, and it needs not be.** The passwordless state
is sealed as `assertState{}` (`sealAssertion("passkey-login", …)`): it carries go-webauthn's session
data, not the return target. The target arrives again as the form field `return` of
`POST /login/passkey`, through `safeReturn`, and `PasskeyLogin` computes the demand from **that** value
— the very value `web.passkeyLogin` then redirects to. The check and the redirect therefore always
concern the same target. What can a browser gain by posting another `return` than the page was opened
with? Take the owner's wiki page (options sealed `required`) and a PIN-less key:

| posted `return` | what happens |
|---|---|
| wiki's request (unchanged) | go-webauthn refuses `UV = 0` against the sealed `required`; refused anyway by the demand |
| `/profile/` (demand lowered) | go-webauthn still refuses `UV = 0` against the sealed `required` |
| `/profile/` on a page served `preferred` | a `hwk` / `key` session for My profile — exactly what `/login?return=/profile/` hands out anyway |

A lowered demand only ever yields a session that the *lowered* target accepts; every other target
judges the session again (`Authorize`, both admin gates, the step-up), so nothing is escalated.
Binding the target into the sealed state would add a state field and a mismatch error for no security
gain. Rejected for that reason.

Rejected alternatives:

- **Count a passkey alone without UV as two factors where the policy says `sign-in`.** It removes the
  symptom by weakening the meaning of Require MFA: a stolen PIN-less key would satisfy an MFA demand
  alone. The factor model of passkey-matrix D9 is right; the ceremony was asking the wrong question.
- **Refuse or warn about tables with `passkey_key: sign-in` together with Require MFA.** The cell is
  not contradictory: it still matters for My profile (exempt) and for every client that does not require
  MFA, and for wiki it means "a PIN-less key may be the *first* factor". The demand decides the rest.
  A hint in the admin UI may come later; it is not needed for correctness.
- **Request `required` for every passwordless ceremony.** My profile would stop accepting PIN-less
  keys that the default lets sign in, reversing passkey-matrix D2's built-ins for the profile.
- **Keep `PolicyOf` and pass `twoFactors` alongside.** Two values that must agree, computed in two
  places. `Demand` already bundles them and has `Met`.

### Decision 2: A refusal says why, with one text per return target

`Passkey sign-in` requires that every failure "produce the same response": an unknown passkey, a
disabled user's, a wrong signature and a refused kind must be indistinguishable, so that the holder of a
key learns nothing about the account behind it. A distinct "your passkey is fine but did not verify you"
response would tell the holder of a found key that it belongs to an *active* account here. So:

- The refusal page (`POST /login/passkey` → 401, the login page again) keeps one text **per return
  target**. Where the target demands two factors, that text is

  > This passkey could not be used to sign in. The administration requires two-step sign-in: use a
  > passkey with its PIN or biometric, or sign in with your password.

  ("This application requires …" for a client's request; see Decision 5 for the name.) Where it
  demands nothing more, today's text, "This passkey could not be used to sign in.", is kept. The text
  depends only on the return target, never on the answer, so the rule "same response" holds per target.
- In practice the more common failure is in the browser: with `required`, a PIN-less key yields no
  answer and `navigator.credentials.get` rejects. `passkey.js` today shows "No passkey was used. Try
  again …". The form gets a `data-passkey-hint` attribute carrying the same requirement sentence when
  `twoFactors` is true, and the script shows "No passkey was used." followed by the hint. No new
  script logic beyond reading one attribute; the CSP is unchanged.

**No new enumeration channel.** The refusal of a non-UV answer of an active user's passkey takes the
path the refusal of a not-accepted kind takes today: after the user lookup and the signature check,
through the same `wrong()`, the same 401 page and the same `signin.failure` event (anonymous actor,
the found user as target, never visible to the browser). An unknown credential is refused earlier and
so slightly faster, but that difference already exists for every policy refusal since passkey-matrix
and does not grow here. With `required` sealed, go-webauthn refuses `UV = 0` even before the kind is
read, which is the same `wrong()`.

Rejected: **a distinct server error for a non-UV answer** (leak above); **peeking at the unverified
flags of an answer that failed verification** to pick a message (deciding anything, even a text, from
unverified input is a habit not worth starting, and the per-target text already says everything).

### Decision 3: A passkey-only session that falls short goes to `/login`, not to a step-up

The step-up (`/login/mfa?return=…`, passkey-matrix D8) tops a session up with the missing factor and
keeps its authentication time. It exists only for sessions that hold the password; passkey-matrix D8
rejected "step-up for passkey-alone sessions" because the only additions would be a password form on
`/login/mfa` or a TOTP code after a passkey (two possession factors, `hwk otp mfa`).

Re-examined for this bug, what could a step-up offer a session `hwk` / `key`?

| addition | counts under `proofs` today? | verdict |
|---|---|---|
| a passkey answer **with UV** | yes: `key` + `key-uv` → `key-uv` is `sign-in` → 2 factors | already what `/login` offers after Decision 1 |
| a TOTP code | no (`otp` counts only beside `pwd`) | would need a factor-model change; two possession factors |
| the password | yes (`pwd` + `key` ≥ second-factor) | a password form on `/login/mfa`: a second `/login` |

The only addition that works without new machinery is the UV passkey answer, and `/login` offers
exactly that (now `required`) **plus** the password route — strictly more. A step-up would keep the old
`auth_time`, which a fresh sign-in on `/login` makes newer; that is not a loss. So the chosen answer is:
`Authorize`, `adminGateOneHost` and `stepUpTarget` keep sending such a session to `/login`, and `/login`
now explains (Decision 4) and can no longer produce the same short session again (Decision 1).

Rejected: **a passkey-only step-up on `/login/mfa`** (a second page doing what `/login` does, with its
own state and template branch, for no gain); **creating the one-factor session anyway and stepping it up
with the password** (a password form on `/login/mfa`, rejected in passkey-matrix D8; and it does not
help a user who has no password, as with a passkey-first account).

### Decision 4: `/login` explains a session that falls short, computed, not carried

`GET /login` (`loginForm`) already knows the browser's session (`st.cur`) and the return target. When

- there is a valid session, **without** the password (a password session that falls short is stepped
  up or gets the "requires two-step sign-in, set it up" page; it does not arrive here), and
- a policy governs the return target (`web.demand` → `governed`), and
- the session does not meet that demand (`Demand.Met`),

the page gets a notice above the form:

| shortfall | notice |
|---|---|
| a second factor is demanded and some passkey kind of the session, **with** user verification, may sign in under the target's table (`d.Policy.Use(withUV(k)) == sign-in`) | "*Requirer* requires two-step sign-in, and you signed in with a passkey without its PIN or biometric. Sign in again with your passkey and its PIN or biometric, or with your password." |
| anything else (the session's passkey may not sign in alone here even with its PIN) | "*Requirer* does not accept a sign-in with this passkey alone. Sign in again." |

*Review change:* the proposal chose the two-step text when the session's first factor counts under the
target's table (`auth.FirstFactor`). That misses a realistic table: the default lets `key` sign in (so
My profile works with a PIN-less key) while wiki sets `passkey_key: second-factor`,
`passkey_key_uv: sign-in` ("a key alone only with its PIN"). A session `hwk` / `key` from My profile
then has no first factor under wiki, the old rule printed "does not accept a sign-in with this passkey
alone", and yet the same key **with** its PIN is exactly what `/login` now requests and accepts. The
question the notice must answer is "would this passkey, verified, do?", so it asks the table about the
kind with user verification (`key` → `key-uv`, `synced` → `synced-uv`). For every table of the bug
report both rules agree.

Worked example, the owner's (b) after the change: `/profile/` with `hwk` / `key` → `/admin/` →
`/login?return=/admin/`, which now shows "The administration requires two-step sign-in, and you signed
in with a passkey without its PIN or biometric. …", and whose passkey button requests `required`.

Prompt and max_age: `Authorize` sends a session to `/login` also for `prompt=login` or an expired
`max_age`, and drops both from the return target (`r.canonical`). Such a session usually *meets* the
demand, so no notice: the page is a plain re-authentication, as today. A session that is both too old
and short gets the notice, which is true. The step-up's own target keeps `max_age`
(passkey-matrix D8); `stepUpTarget` redirects a session without the password to `/login?return=…`
with that target — the notice applies there identically.

**The existing session.** A refused passkey answer creates nothing and ends nothing: `wrong()` returns
before `finish`, so the short session from My profile stays valid (it is still good for My profile).
A later successful sign-in on the same page — the key with its PIN, or the password and then the
second factor — passes the browser's cookie as `prevCookie` (`passkeyLogin`, `login`, and the
pending sign-in's `mfa` all read it) and `completeLogin` deletes that session as it creates the new
one. So there is never a short session and a full one side by side.

Only the `GET` shows the notice; a failed `POST` re-renders with its error (Decision 2) and no notice,
so the page never carries two explanations. The session is kept (it may be valid for other clients).

Rejected: **a reason parameter on the redirect** (`/login?return=…&why=mfa`): state in the URL that
anyone can put on a link to make the page claim things, and three producers (`Authorize`, the admin
gate, the step-up) to keep in step. Computing it from session and target is stateless, like the step-up
(passkey-matrix D8: "the session is the state").

### Decision 5: Who "requires" it

The texts name the requirer through the existing `web.requirer(ret)`: "The administration" for the admin
app, "This application" otherwise (the client band above the card already names the client,
signin-client-chip). Today `requirer` knows the admin app only by its same-host path `/admin…`; on the
separate admin host the return target is `/oauth2/authorize?client_id=idp-admin&…`, for which it says
"This application". `requirer` now also answers "The administration" when the target's `client_id` is
the built-in admin client's slug (`oidc.AdminClientSlug`). The step-up page uses `requirer` too, so its
wording on the separate admin host improves the same way; no other behaviour changes.

Rejected: **the client's display name in the text** ("Company Wiki requires …"): needs a client lookup
in `web` for a text the band already supplies, and a second place where a client name reaches a page.

### Decision 6: My profile stays exempt; what (b) looks like after the fix

The profile's passwordless sign-in keeps `preferred` and keeps accepting a key without UV where the
default's `passkey_key` is `sign-in`. Consequences for (b):

| key | profile sign-in | then `/admin/` (default requires MFA) |
|---|---|---|
| security key **with** a PIN | `preferred` lets the platform verify when it can; the current Chrome, Firefox and Safari collect a set PIN under `preferred` → `hwk mfa` / `key-uv` | **served directly**, no new sign-in |
| security key with a PIN, on a platform that skips it under `preferred` | `hwk` / `key` | `/login` with the notice; the passkey button now requires the PIN → admin. One explained extra step, no loop |
| security key **without** a PIN | `hwk` / `key`, profile works | `/login` with the notice; the passkey button requires UV, which the key cannot give → sign in with password + key, or set a PIN on the key |

The first row is what the owner asked for ("a session that meets the default policy should not be
forced into a new sign-in for admin"); it already holds today and becomes a tested scenario. The second
row is correct given Require MFA: a PIN-less key alone is one factor, and the administration requires two.

Reviewed against the owner's expectation that "(b) opening `/admin` starts a full new sign-in" is a bug.
What (b) needs is that a session which *could* have met the default does, and that one which cannot is
never looped. `preferred` is the WebAuthn value for exactly "verify if this authenticator can": it
costs a PIN-protected key nothing (the PIN is asked, the session meets the admin gate) and keeps a
PIN-less key working for My profile. The remaining case, a platform that skips a set PIN under
`preferred`, costs one explained sign-in, not a loop. The owner's own `UV = 0` under `preferred`
means either a key without a PIN or such a platform; the hand-check records which (Open questions).
**Decision confirmed: `preferred` for My profile.**

Rejected:

- **Requiring UV at the profile sign-in when the default requires MFA**, so that every profile session
  also meets the admin gate. It would lock PIN-less keys out of My profile although the default's
  table lets them sign in, and the profile's exemption exists precisely so that users can get in to fix
  their factors.
- **Two passkey buttons** ("with PIN" → `required`, "without" → `preferred`). Users cannot be expected
  to know which one their key needs; a wrong choice is the same failure in another place.
- **Asking the user first** (username, then options for their passkeys only). That is the second-factor
  flow; the passwordless sign-in is discoverable on purpose, with no username typed.

## Risks / Trade-offs

- **PIN-less security keys lose passwordless access where MFA is demanded.** They never had working
  access there (the loop); now they fail visibly. Users must use the password and the key, or set a PIN.
  Documented in `docs/users/signing-in.md`.
- **Browser behaviour with `required` and a PIN-less key varies** (Chrome may offer to set a PIN,
  others fail outright). Either way no answer reaches the idp and the page shows the hint. Covered by the
  owner's hand-check, not by automated tests (no browser in CI).
- **The refusal text now differs between return targets.** It still never differs between answers for
  one target, which is what the "same response" rule protects.
- **Throttle.** A refused answer counts as a failed passkey attempt on the address, as every refused
  passkey answer does today. A user retrying a PIN-less key a dozen times could be throttled briefly;
  acceptable, and the hint tells them to stop.

## Migration Plan

None: no schema, setting or API change. Existing one-factor passkey sessions keep working where they
met their targets; where they did not, the next visit to `/login` explains.

## Open Questions

- **Does the owner's security key have a PIN set?** If yes, the browser skipped the PIN under
  `preferred`, which would be unusual (Chrome and Firefox ask for a set PIN under `preferred`), and the
  hand-check should note which browser. If no, after this change wiki and the admin app will refuse that
  key alone with the new text; setting a PIN (e.g. `ykman fido access change-pin`) makes it a `key-uv`
  passkey that signs in alone with two factors. No re-registration is needed: the kind is decided per
  answer (passkey-matrix D3).
- **Should the admin UI hint that a "without PIN" cell at Sign-in cannot meet Require MFA alone?**
  Out of scope here; a candidate for a small UI change if the owner wants it.

## Review changes

Adversarial review of the documents before implementation (2026-12-05):

- **Decision 4, notice text:** the two-step text is chosen when the session's passkey *with* user
  verification may sign in under the target's table, not when its first factor counts; otherwise a
  `key: second-factor`, `key-uv: sign-in` target told the user that their key is not accepted alone,
  although the same key with its PIN is. Spec requirement and a scenario adjusted; task 2.4 and a test
  in 4.6.
- **Decision 1, return target not bound:** recorded why the passwordless state needs no return target
  (the demand is computed from the posted target, which is also the redirect; a lowered target only
  yields a session that target accepts). Unchanged code, recorded reasoning.
- **Decision 2, enumeration:** recorded that the new refusal adds no channel beyond those of
  passkey-matrix's policy refusal.
- **Decision 4, existing session:** recorded and tested that a refusal keeps the short session and a
  later sign-in on the same page replaces it (task 4.4).
- **Decision 6, (b):** browser claim softened; the platform that skips a set PIN under `preferred` is
  a listed row (one explained step, no loop); `preferred` for My profile confirmed, two more
  alternatives recorded as rejected.
- **Tasks:** 4.7 named only three of the test files that call `LoginPasskeyOptions` / `PasskeyLogin`;
  it now names all of them.

## Implementation notes

Deviations from the tasks, none from the decisions or the deltas:

- **Refusal text (task 2.3).** The hint is appended in `web.renderLogin`, which computes the demand of
  the return target anyway for the passkey options: when the page is rendered with the error
  `msgPasskeyFailed` and the target demands two factors, the error becomes `msgPasskeyFailed + " " +
  hint`. `passkeyLogin` passes `msgPasskeyFailed` as before. Same outcome (one text per target,
  computed from the posted, `safeReturn`-checked `return` only), one place instead of two.
- **Notice (task 2.4).** The rule lives in a small `web.shortfall(ctx, cur, ret)` beside
  `passkeyDemand` in `web/policy.go`; `loginForm` calls it. The `directory` helper is
  `PasskeyKind.WithUV()` (`key` → `key-uv`, `synced` → `synced-uv`). The `?reset` notice ("Your
  password has been set") keeps precedence; a session with the password never gets the notice, so
  the two cannot meet in practice.
- **Script (task 2.6).** `"No passkey was used. " + (hint || "Try again, or reload the page if this
  keeps happening.")`: the same texts as the task.
- **Tests (section 4).** New files `auth/passkeydemand_test.go` (4.1, 4.2) and
  `web/passkeydemand_test.go` (4.3–4.6). The hr scenario of 4.6 ("not accepted alone") runs on wiki
  with the default's `passkey_synced_uv` lowered to `second-factor`, not on a separate client hr: the
  rule only looks at the governing table. No golden view changed: none renders a target demanding
  two factors. 4.8 (`dev test`, `dev check`) runs in the round's final checks.

## Owner's answers (verification, 2026-12-05)

The owner answered both Open questions during verification; both answers are in this change.

- **The key has no PIN; the browser is Firefox.** So wiki and the administration refuse that key
  alone, as Decision 1 intends. Firefox, asked for `required` with a PIN-less key, fails the ceremony
  outright: no answer reaches the idp, and `passkey.js` shows "No passkey was used." followed by the
  form's `data-passkey-hint`. That hint is the very sentence the server appends to a refused answer
  (Decision 2), now ending with neutral advice:

  > The administration requires two-step sign-in: use a passkey with its PIN or biometric. If your
  > security key has no PIN, set one in your browser's or system's security key settings, or sign in
  > with your password.

  The two-step notice of Decision 4 ends with the same advice sentence (`msgSetPIN` in
  `web/pages.go`). No vendor tool is named (the `ykman` of Open questions stays out of the product).
- **Warn in the admin UI** (formerly rejected as "not needed for correctness", Decision 1, and left
  open). `policy-editor.ts` shows an amber `kit-msg warn` note below the "Which passkeys count" rows
  when Required sign-in demands a second factor (TOTP or Passkey) and `passkey_key` or
  `passkey_synced` is at Sign-in: "Security key, touch only at Sign-in: such a passkey alone can't
  meet two-step sign-in, so users with one must use it with its PIN or biometrics, or sign in with
  their password first." It is computed from the values shown, so it appears in reading and updates
  while editing; on a client it uses what applies there, field by field: the client's own value
  where it sets one and the field is not locked, the default's effective value otherwise. It is a
  warning, not a refusal: the cell still matters for My profile and for clients without Require MFA.

