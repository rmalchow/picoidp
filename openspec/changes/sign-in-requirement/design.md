## Context

This is change S1 of the shaping proposal `docs/proposals/sign-in-redesign` (`changes.html`). It carries
§1 (factors and the server floor), §2 (applications: stricter, never looser), §3 (one held second factor
is always asked), the §6 rows for the setting and the clients, and the integration task. The flows it
implements are drawn in that proposal's `flows.html`: 1 (an authorization request end to end, the
"effective requirement" and "meets?" boxes), 2 (sign-in: one held factor, then "flow's factors meet the
target's requirement?"), 3 (forgot password: one held factor before the new password), 4 (the effective
requirement, with its table), 6 (step-up and "Confirm it's you") and 7 (enrolment, with "Email me a code
instead" only as fallback). Per-application sign-ins, "Remember me", account choice and consent are later
changes (S2–S6) and are not touched here: sessions stay browser-wide in this change.

What exists today, in the words of the code:

- `directory.Policy` is the second group of columns on the default's `settings` row
  (`second_factors TEXT`, `passkey_sign_in BOOLEAN`, plus the sign-up fields), every column nullable,
  `NULL` meaning "built-in". `directory.EffectivePolicy` turns it into a `SignInPolicy` with nothing
  unset. Configured values (`IDP_SETTINGS_FILE`, `IDP_SETTING_*`, read by `internal/config/settings.go`)
  are laid over the stored ones at every read (`configured.go`, `ConfiguredScope.apply`).
- `directory.Need` is what a return target asks: `NeedNone` (My profile and every non-authorization
  target: any session), `NeedSetting` (an authorization: the switches), `NeedMFA` (an authorization with
  `mfa` in `acr_values`). `SignInPolicy.Meets(factors, need)` is the one judgement, called from
  `oidc/authorize.go`, `oidc/grants.go` (`grantAlive`, used by code exchange, refresh, introspection),
  `oidc/admin.go` (the admin session), `web/mfa.go` (step-up), `auth/enrol.go` (the enrolment plan) and
  `web/admin_policy.go` (the self-lockout check). `web/policy.go`'s `needOf(ret)` derives the need from
  the return target's text alone.

## Goals / Non-Goals

**Goals**: the four server fields; the five client columns; one effective requirement judged everywhere
`Meets` is judged today; the admin app always requiring a second factor, configurable stricter; My
profile judged by the server setting; mail code only as fallback; migration of stored values without
ending any session.

**Non-goals**: per-application sessions (S2), remember me (S3), page wording (S4), account choice (S5),
consent (S6). No new table. No change to how factors are proved.

## Decisions

### Decision 1: five nullable columns replace `second_factors` and `passkey_sign_in`

The settings row gets `passkey_first_factor`, `second_factor_required`,
`second_factor_user_verification`, `mail_fallback` (booleans, `INTEGER` holding 0 or 1 in SQLite,
`BOOLEAN` in PostgreSQL and MariaDB) and `second_factor_methods` (text, the same comma-separated
canonical form `second_factors` used, now only `totp` and `passkey`). `NULL` keeps meaning "built-in",
so `GET /api/policy` keeps its shape: stored value (or `null`), effective value, configured source.

`second_factor_user_verification` is the server-level form of the client's `require_user_verification`:
"a passkey counts as second factor only when it answered with PIN or biometric". It is built-in false
(today's behaviour: a touched security key counts). Clients and the admin app can switch it on for
themselves, never off where the server has it on.

Built-ins are chosen so that a fresh install, and every row that stored nothing, behaves exactly as
today's built-in `second_factors` unset: required, `[totp, passkey]`, any passkey answer, no mail, no
passkey alone.

Rejected:

- **Keep `second_factors` and add `second_factor_required`.** Then `mail` stays a method beside `totp`
  and `passkey`, and "required: false, methods: [totp, mail]" means… what, exactly? The owner wants the
  mail code to be a different kind of thing (a fallback where nothing else is available), not a third
  method; a separate boolean says so.
- **Keep "any method on = required" (no `second_factor_required`).** Today "no second factor" is the
  empty list, which also means "nobody can enrol one". The redesign needs "not required, but users may
  enrol TOTP or a passkey, and once they do it is asked" (§3). That needs required and methods apart.
- **Translate the old variables** (`IDP_SETTING_SECOND_FACTORS=totp,mail` → three new fields) at start.
  Two spellings of one setting forever. Instead the start is refused, as the earlier removed variables
  do (`deployment/README.md`, "removed sign-in variables … stop it the same way"), and the message spells
  out the replacement **of the value given**, so the operator copies it rather than works it out:

  | Given | Message says to set |
  |---|---|
  | `IDP_SETTING_SECOND_FACTORS=none` (file: `[]`) | `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` |
  | `IDP_SETTING_SECOND_FACTORS=totp,passkey` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` |
  | `IDP_SETTING_SECOND_FACTORS=totp,mail` | `…_REQUIRED=true`, `…_METHODS=totp`, `IDP_SETTING_MAIL_FALLBACK=true` |
  | `IDP_SETTING_SECOND_FACTORS=mail` | `…_REQUIRED=true`, `…_METHODS=none`, `…_MAIL_FALLBACK=true` |
  | `IDP_SETTING_PASSKEY_SIGN_IN=x` | `IDP_SETTING_PASSKEY_FIRST_FACTOR=x` |

**An unmeetable configuration refuses the start.** A requirement is unmeetable when it requires a
second factor and nothing can satisfy it (Decision 4). Through the API that state cannot be reached for
the server or the admin app (the self-lockout check, Decision 9), but configured values bypass the API.
So at start, after `Configure` lays the configured values over the stored ones, the binary checks
`pol.Floor()` and `pol.Admin()` and refuses to start when either is unmeetable, naming the configured
sign-in fields. Better a clear refusal than an idp that starts and lets nobody in.

### Decision 2: the migration translates stored rows in SQL, re-runnable, and drops later

`second_factors` is only ever written in canonical order (`ParseSecondFactors`), so it is `NULL` or one
of eight texts: `''`, `totp`, `passkey`, `mail`, `totp,passkey`, `totp,mail`, `passkey,mail`,
`totp,passkey,mail`. Migration `00003_sign_in_requirement.sql` (same name in `sqlite/`, `postgres/`,
`mysql/`) adds the new columns and fills them with `CASE` expressions over those values:

| `second_factors` | `second_factor_required` | `second_factor_methods` | `mail_fallback` |
|---|---|---|---|
| `NULL` | `NULL` | `NULL` | `NULL` |
| `''` | false | `totp,passkey` | false |
| `totp` / `passkey` / `totp,passkey` | true | same | false |
| `totp,mail` / `passkey,mail` / `totp,passkey,mail` | true | without `,mail` | true |
| `mail` | true | `''` | true |
| anything else (cannot occur) | `NULL` | `NULL` | `NULL` |

Every `CASE` ends in `ELSE NULL`: a value the code never writes falls back to the built-in, which is
strict (required), rather than to something looser. `passkey_first_factor = passkey_sign_in`;
`second_factor_user_verification` and the `admin_*` columns stay `NULL`. In SQLite the booleans are
written as `0`/`1`.

The `''` row follows the owner's rule ("no second factor" becomes required: false, methods
[totp, passkey]): an administrator who switched second factors off did not mean "nobody may ever enrol
one".

The `mail`-only row becomes "required, no method, fallback on". Users holding nothing pass by mail, as
today. A user holding only a TOTP secret is asked for it (it is all they hold, Decision 7), it does not
count (no method), so they hold no factor that counts and are offered the mail code (Decision 8): they
still get in, the admin app included (its requirement is meetable through the fallback). A store/flow
test covers exactly this case (tasks 1.4, 4.9).

**Re-run safety.** MariaDB DDL is not transactional: a migration that fails half way leaves the columns
it added. So the MariaDB and PostgreSQL files use `ADD COLUMN IF NOT EXISTS`, the `UPDATE`s read only
the old columns and are idempotent, and the old columns are dropped in a **separate, later migration**
`00004_drop_second_factors.sql` (all three dialects, `DROP COLUMN IF EXISTS` where the dialect has it).
A failed 00003 can simply run again; 00004 runs only after 00003 is recorded. SQLite runs each
migration in a transaction and needs neither. A test runs 00003 twice on MariaDB (tasks 1.5).

Sessions and grants are **not** ended. Their stored kinds are judged against the new rules from the
first request on; that is what "store kinds, judge now" (sign-in-methods Decision 2) buys. The only
kind that changes meaning is `mail`, which now counts only while `mail_fallback` is on, and the
migration turns that on exactly where `mail` was on.

### Decision 3: the client's requirement lives on `clients`, not on the client's settings row

A client already has an optional `settings` row (its theme, inheriting field by field from the
default's, configurable from `IDP_SETTINGS_FILE` under `clients.<id>`). Putting the requirement there
looked symmetrical with the server fields, but:

- the settings row is optional and inherits; a requirement must not "inherit" (it tightens) and must
  exist for every client;
- the settings file may configure a client's theme, and the platform spec says configuration never
  changes clients; a security requirement configured from a file nobody sees in the admin app is a trap;
- the client editor already edits `clients` columns and audits them as `client.update`.

So five columns on `clients`: `require_second_factor`, `require_user_verification`,
`refuse_passkey_alone`, `refuse_mail_fallback` (booleans `NOT NULL DEFAULT` false) and
`second_factor_methods` (text `NOT NULL DEFAULT ''`, `''` meaning "the server's"). They join
`directory.Client` and `ClientInput`/`ClientPatch`, are validated in `validateClient` (a method not in the
server's effective `second_factor_methods` is refused, which needs the policy read inside the write's
transaction), and appear in `clientAttrs` so `client.update` records them.

A stored list that cannot be read (say `sms,totp` written by hand into the database) is read
**strictly**: it names a method no server offers, so Harbor's requirement becomes disjoint and
unmeetable, and the read logs a warning naming the column and the client (never the text). The same
for the admin app's `admin_second_factor_methods` on the settings row; a start with it unreadable is
refused like any other unmeetable admin requirement. Rejected: reading it as `''`, "the server's",
which would quietly turn a client that tightened to passkeys into one accepting the authenticator app.
A write of a readable list repairs it; the admin app drops the unknown value on the first change.

A server write that later removes a method a client names is **not** refused and does not rewrite the
client: the client's list is intersected with the server's at judgement time (Decision 4). Refusing the
server change would make an administrator edit every client before changing one switch. The client
editor warns about a stored method that no longer counts.

### Decision 4: `Need` becomes `Requirement`, a value computed per target

Today's three-valued `Need` cannot say "passkey only, with PIN, no mail". It becomes a struct in
`directory`:

```go
// Requirement is what a sign-in must hold for one target: the server floor tightened by the
// application and, for one request, by acr_values=mfa.
type Requirement struct {
	SecondFactor bool     // a second factor is required
	Methods      []string // methods whose factors count: server's ∩ application's
	UV           bool     // a passkey counts only with passkey_uv: server's OR application's
	Disjoint     bool     // the application named methods, none of which the server offers
	PasskeyAlone bool     // passkey_alone counts as both factors
	MailFallback bool     // mail counts
}

func (p SignInPolicy) Floor() Requirement                    // My profile and every non-authorization target
func (p SignInPolicy) For(c ClientRequirement) Requirement   // a directory client
func (p SignInPolicy) Admin() Requirement                    // idp-admin: For(p.AdminRequirement), SecondFactor on unless admin_require_second_factor=false
func (r Requirement) WithMFA() Requirement                   // acr_values=mfa: SecondFactor = true
func (r Requirement) Counts(f Factors) bool
func (r Requirement) Meets(f Factors) bool
func (r Requirement) Unmeetable() bool
func (r Requirement) ACR(f Factors) string
```

How the old values map:

| Old | New |
|---|---|
| `NeedNone` (My profile) | `pol.Floor()`; `NeedNone` disappears |
| `NeedSetting` for client crm | `pol.For(crm.Requirement)` |
| `NeedMFA` for client crm | `pol.For(crm.Requirement).WithMFA()` |
| `NeedSetting` for idp-admin | `pol.Admin()` |
| `pol.Meets(f, need)` | `req.Meets(f)` |
| `pol.Unmeetable(NeedMFA)` | `req.Unmeetable()`, now for any requirement |
| `pol.ACR(f)` | `pol.For(client).ACR(f)`: `acr` is per client |

The rule inside `Meets` is today's, generalised:

1. `passkey_alone` meets exactly when `r.PasskeyAlone` (it never comes with `password`);
2. without `password`, nothing else meets anything;
3. without `r.SecondFactor`, `password` alone meets;
4. otherwise a kind must count: `totp` or `recovery` with `totp` in `r.Methods`; `passkey` with
   `passkey` in `r.Methods` and, under `r.UV`, `passkey_uv` too; `mail` under `r.MailFallback`.

`Unmeetable` is true in two cases. (a) A second factor is required and there is no method, no passkey
alone and no mail fallback. (b) The application named methods of its own (a non-empty list) and none of
them is among the server's (`Disjoint`), whatever the fallback, passkey alone or "required" say: the
administrator asked for "passkeys only here", the server no longer offers passkeys, and quietly letting
a mail code or a password through instead would loosen what the application asked for. The
authorization answers `access_denied` before any page, as for today's unmeetable `mfa`.

A client that narrows methods **without** requiring a second factor still gets only its methods offered
at the second-factor step and counted for `acr`: Harbor with `second_factor_methods: [passkey]` and no
`require_second_factor` asks alice her passkey, not her TOTP code, and lets bob, who holds nothing, in
on his password.

Where each judgement gets its requirement. One helper in `oidc`, `requirementFor(pol, c)`, returns
`pol.Admin()` when `c.ID == directory.AdminClientID` and `pol.For(c.Req)` otherwise, so that no caller
can forget the admin case:

- `oidc.Authorize`: it already holds the client `c` and reads the policy; `requirementFor(pol, c)`,
  then `WithMFA()` when `r.mfa`. No extra query.
- `oidc.grantAlive` (code exchange, refresh, introspection, and `AdminSignIn`'s code redemption):
  `requirementFor(pol, c)`. The request's `mfa` is still not stored on the grant: it was checked when
  the code was issued, and `acr` tells the relying party (sign-in-methods Decision 3, unchanged).
- `acr` in `userTokens` (every token issue, refreshes included):
  `requirementFor(pol, c).ACR(g.Factors)`, so a refreshed token carries the `acr` of the client's
  requirement at that time (oidc › Refresh tokens and Token format say the same). Introspection does
  not compute an `acr`; it answers whether the token is alive, through `grantAlive` above.
- `oidc.AdminSession` and the one-host admin gate: `pol.Admin()`.
- A unit test pins `requirementFor` on the admin client id, a directory client and an unknown id.
- `auth.Service.Need` (the hook the web layer sets, used by the enrolment plan) becomes
  `Requirement func(ctx, ret) (directory.Requirement, error)`. `web.needOf(ret)` becomes
  `requirementOf(ctx, ret)`: for an authorization request it now looks the client up by `client_id`
  (one indexed query per flow step that judges; an unknown client gets the floor, and the authorization
  endpoint refuses it anyway); for anything else, `pol.Floor()`.
- The step-up (`web/mfa.go`) and the second-factor step's offer (`auth/pending.go`, `offer`) take the
  same requirement; "factors that count" is `req.Methods` (with `req.UV` deciding the user verification
  requested), no longer the server's switches.

Rejected: **keep `Need` and add a `Client` argument** (`pol.Meets(f, need, client)`). Every caller
would then repeat the tightening rule; computing the requirement once and handing it around keeps the
rule in one place (`For`), the way `Meets` was the one place before.

### Decision 5: the admin app's stricter settings are four fields of the sign-in setting

The proposal says the admin app requires a second factor and that "an administrator can make it
stricter, not looser". The admin client is not a directory client: `oidc.New` builds it in memory
(`s.admin`), it has a reserved row in `clients` only so that grants can reference it, and no listing,
editor or ACL reaches it (admin-api › Built-in admin client).

Chosen: four nullable columns on the default's settings row, next to the server fields, named
`admin_second_factor_methods`, `admin_require_user_verification`, `admin_refuse_passkey_alone`,
`admin_refuse_mail_fallback`; built-in "the server's methods" and false. `SignInPolicy.Admin()` builds
the requirement from them with `SecondFactor` on.

**Break-glass: `admin_require_second_factor`.** Built-in true, and settable **only by configuration**
(`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` or `admin_require_second_factor: false` in the
settings file), never stored, never written through the API (409 "set only by configuration") or the
app (shown locked). It exists for one situation: every administrator lost their second factor. Set it
to false (and, if needed, `IDP_SETTING_SECOND_FACTOR_REQUIRED=false`), restart, enter the admin app on a
password, repair, remove the variable, restart. It is the documented way back in
(`deployment/README.md`, `docs/admin/troubleshooting.md`). An API-writable "off" switch would let any
administrator, or anyone holding one admin session, loosen the administration; a variable needs the
deployment. They ride on everything the sign-in setting already has: one read per request
(the same row `Policy` already reads, so the admin judgement costs no query), `policy.update` audit,
`IDP_SETTING_ADMIN_…` configuration with lock pills and 409, and the self-lockout check (Decision 9).
That last point matters most: an administrator who tightens the admin app to "passkey only" and then
loses the passkey gets back in with `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS=totp`, or, holding nothing
at all, with the break-glass variable above.

Rejected:

- **Hard-coded, not configurable.** Simplest, but drops "an administrator can make it stricter", and a
  shaping proposal transitions completely.
- **Columns on the admin client's reserved `clients` row.** The same five columns exist there anyway
  after the migration. But nothing can edit that row (the client editor never sees `idp-admin`), so it
  would need its own endpoint and page; the authorization would read one more row per admin entry;
  and configuration does not reach `clients` rows, so there would be no way back from a lock-out
  except SQL.
- **A virtual client row for My profile too.** My profile takes the server floor by definition (§2);
  a row of its own would be a second place to configure the floor.

The admin app's fields are shown in their own section of Settings › Sign-in ("Admin app"), so that it is
obvious they apply to the administration only.

### Decision 6: My profile is judged by the server setting

Today My profile and `/api/me/…` accept any valid session (`NeedNone`). The proposal makes My profile a
built-in application with the server floor as its requirement. Two consequences:

- **Sign-in to `/profile/`** now enrols where the floor requires a second factor. With today's built-in
  (required), bob without a factor who opens My profile is asked to add one. With
  `second_factor_required` off, nothing changes for him.
- **A session short of the floor** (made before the floor was raised) gets 401 from `/api/me/…`, and the
  profile app already sends the browser to `/login` with the current path on a 401 (profile › Profile
  app). The session is not ended, so the user's applications keep working until they are judged
  themselves.

Since every client requirement is the floor tightened, any session made by a sign-in meets the floor
unless the floor was raised afterwards; the check bites only then.

Rejected: **redirect the profile page to the step-up** (`/login/mfa?return=/profile/`). The step-up
redirects back when the user holds nothing that counts, which would loop; a fresh sign-in handles both
"has a factor" (asked) and "has none" (enrolment) already.

Every other non-authorization return target (`/admin/`, `/logout`, …) also gets the floor, so that
`NeedNone` can disappear. `/admin/` itself redirects to `/admin/login`, whose authorization judges
`pol.Admin()`, so nothing is weaker for it.

### Decision 7: one held factor, from the requirement's methods

The second-factor step (`/login/mfa`) already asks a held factor at every sign-in of a user who holds
one, also where nothing is required (authentication › Sign-in: "A successful password check of a user
with a second factor SHALL … continue with the second-factor step"). What changes is *which* factors it
offers: the target's `req.Methods` instead of the server's switches. A user who holds none of those is
offered every factor they hold, so that switching a method off, or a client narrowing it, never lets a
holder skip what they enrolled; the enrolment step then adds one that counts.

Worked example, Harbor `second_factor_methods: [passkey]`, server `[totp, passkey]`:

| User | Offered at `/login/mfa` for Harbor | Session | Then |
|---|---|---|---|
| alice (TOTP, passkey) | passkey, recovery codes | `password passkey` | in |
| bob (TOTP) | TOTP, recovery codes | `password totp` | enrolment: "Add a passkey" |
| alice, for wiki | TOTP or passkey, her pick | `password totp` | in |

The second-factor step requests passkeys with `userVerification: "preferred"` (today `discouraged`):
a passkey with a PIN or fingerprint then usually verifies, and its answer gets `passkey_uv`; a security
key without a PIN still answers by touch and is accepted as the held factor, without `passkey_uv`.
Where the requirement asks user verification, such an answer does not count, and the sign-in continues
with the enrolment step, which offers adding a passkey that verifies (registration then requests
`required` and refuses an answer without it) or an authenticator app where `totp` counts. Rejected:
`required` at this step: a user whose only factor is a PIN-less key would be stuck at the browser's
"set a PIN" prompt instead of being led to add something that counts. The step-up keeps `required`
where verification is asked, since its whole purpose is to produce a factor that counts.

**Nothing to offer.** If, after the held factor, the flow does not meet the requirement and the
enrolment step has nothing to offer (no method the user may add, no mail fallback for them), the sign-in
must not fall through to creating a session anyway, which `auth/signin.go`'s `finish()` does today when
the enrolment plan comes back empty. It shows a short page instead, saying that this account cannot sign
in to the application (the owner's rule: the situation says it, few words), with a way back to
`/login`, and creates no session.

### Decision 8: the mail fallback is offered when nothing that counts is held, judged by switches

"Email me a code instead" is offered to a user who holds **no factor that counts for the target's
requirement**: the owner's "only if nothing else is available". A user whose only factor belongs to a
switched-off or excluded method has nothing else available, so they may use the mail code; a user who
holds a factor that counts is asked for it and never offered the mail code. The enrolment page still
offers enrolment first, with "Email me a code instead" beside it. Worked example, crm counts only
passkeys, `mail_fallback` on:

| User | Holds | Mail code offered? |
|---|---|---|
| carl | nothing | yes, beside "Add a passkey" |
| bob | TOTP only (does not count for crm) | yes, beside "Add a passkey"; session `password totp mail` |
| alice | TOTP and a passkey | no: her passkey is asked and counts |

A factor counts only if it meets the requirement, **user verification included**. Where the target
requires user verification, a passkey that has never answered with it (dave's security key without a
PIN) does not count: dave, touching it, is accepted without `passkey_uv`, and the enrolment offers
adding a passkey that verifies and, with `mail_fallback` on, "Email me a code instead". Rejected:
counting any passkey where `passkey` is a method, which would leave dave without the fallback a user
holding nothing gets, though his key can no more meet GitLab's requirement than nothing can.

The same holds on the page an application shows when a passkey is its only method ("Harbor requires a
passkey. Add one."): with the fallback on, its link goes to the enrolment choice
(`enrol=second-factor`) rather than straight to adding a passkey, so bob (TOTP only) is offered the
mail code there just as a fresh sign-in would offer it.

This keeps today's rule ("no factor of a method switched on", scenario "Code by mail offered to a holder
of a factor switched off") and generalises "switched on" to "counts for this target". Rejected: "no
TOTP and no passkey of any method", which would strand bob on a server or client that no longer counts
his only factor, and which made the stored `mail`-only setting (Decision 2) lock TOTP holders out.

At judgement time (refresh, admin requests), `mail` counts while `r.MailFallback`, without asking what
the user holds now. Rejected: **re-checking holdings at every refresh**. One more query on the hottest
path, for a case already covered: adding a factor ends the user's offline grants and other sessions
(authentication › Password set ends other sign-ins), and the next sign-in asks the held factor.

### Decision 9: the self-lockout check judges the admin requirement

`PATCH /api/policy` today refuses with 403 a change after which the caller's own admin session would not
meet the setting. The caller is always an admin session, so the check becomes: compute `pol.Admin()`
after the change; refuse if the caller's stored kinds do not meet it. This covers the server fields
(narrowing `second_factor_methods`, switching `second_factor_user_verification` on, switching
`mail_fallback` or `passkey_first_factor` off) and the four `admin_*` fields with one rule. Because the
caller's session must meet the admin requirement afterwards, the API can never make the floor or the
admin requirement unmeetable; only configuration can, and that refuses the start (Decision 1). The field named is `passkey_first_factor` or
`admin_refuse_passkey_alone` when the caller signed in with a passkey alone and that would stop
counting, otherwise the first changed second-factor field in API order, so that the editor can show the
refusal at a field that was actually changed.

`second_factor_required` cannot lock the caller out: the admin app requires a second factor anyway
(unless the break-glass variable says otherwise, in which case nothing is tighter for the caller).

### Decision 10: `passkey_uv`, stored besides `passkey`

`require_user_verification` must hold at refresh time, so the grant must remember whether the passkey
answered with PIN or biometric. Options:

- **A new kind `passkey_uv` stored besides `passkey`** (`password passkey passkey_uv`). Chosen. Every
  existing `f.Has(FactorPasskey)` keeps working; only the UV rule reads the new kind. It joins
  `factorOrder` after `passkey`. A step-up that adds a verified passkey to a session holding an
  unverified one adds just `passkey_uv`.
- Replace `passkey` by `passkey_uv` when verified. Rejected: every reader of `passkey` would have to
  check two kinds.
- Read the passkey's stored "ever answered with user verification" flag. Rejected: it is per passkey,
  not per answer (a security key with a PIN can still be touched without it), and the spec says it is
  "shown only, never judged".

`amr` is unchanged (`hwk`): relying parties already see `mfa` there; the UV distinction is the idp's own
rule. Rows written before the upgrade lack `passkey_uv` and count as unverified; no client requires
verification at the upgrade, so nothing breaks.

### Decision 11: a refused passkey alone means "sign in again with the password"

`refuse_passkey_alone` on Harbor and a session of `passkey_alone`: the proposal says the password must
be added there. Chosen: the authorization treats such a session like `prompt=login`, sending the browser
to `/login`, whose passkey sign-in is not offered for that return target. The new sign-in is password,
then the held factor (which may be the same passkey, touched), giving `password passkey`. A user who
has no password at all is, for that target, an account without a first factor: the name step mails a
`sign-in` code and the flow asks for a new password, as for carl today.

Rejected: **a password step-up** (adding `password` to a `passkey_alone` session). A new kind of
step-up page and code path (today's step-up requires `password` in the old session), for an edge case a
fresh sign-in already handles.

### Decision 12: the client answer carries `server_requirement`

The client editor must show, beside each toggle, whether the server already enforces it ("Require a
second factor: on, required by the server") and which methods it offers. `GET /api/policy` needs `read`
on the root folder, which a delegated administrator editing a client below `staff` does not have. So
every client answer gets a read-only `server_requirement` with the four effective server fields. They
are not secret: every sign-in page reveals them to anyone who tries.

Rejected: a separate endpoint (one more route and request for four values); requiring root `read` to
edit a client's requirement (delegated administrators could not use the group at all).

### Decision 13: what the pages and texts say

The second-factor and step-up pages' "the server accepts only a passkey there" becomes "only a passkey
is accepted there", since the narrowing may come from the application. The "needs a second factor"
page of the authorization names the application (it already does, through the client band and its
text). Wording beyond that is change S4's.

## Risks / Trade-offs

- **My profile now enrols** under the built-in floor. A deployment that relied on "My profile never
  asks for a factor" sees users asked to add one on their next profile sign-in. That is the proposal's
  intent; CHANGELOG and `docs/users/sign-in-policy.md` say it.
- **The admin app now requires a second factor even with `second_factor_required` off.** Administrators
  of such a deployment are asked to add one at their next admin entry. An administrator holding nothing
  at all gets back in with `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (Decision 5). A configuration
  that makes the floor or the admin app unmeetable refuses the start (Decision 1); the API cannot reach
  that state (Decision 9).
- **Old variables refuse the start**, with the replacement spelled out. Deployments that set them must
  update their environment before upgrading. (id.rand0m.me sets none: its setting is stored.)
- One more indexed query (client by `client_id`) in flow steps that judge a return target.

## Migration Plan

1. Back up the database. Deploy: migrations 00003 (add and fill) and 00004 (drop the old columns) run
   at start (goose, up only); 00003 is safe to re-run on MariaDB (Decision 2).
2. Operator: replace `IDP_SETTING_SECOND_FACTORS` / `IDP_SETTING_PASSKEY_SIGN_IN` (and file keys) by the
   new fields before starting, if any are set; the binary spells out the replacement if forgotten.
3. Operator: make sure every administrator holds a factor that counts for the admin app.
4. Operator: set `require_second_factor` on the clients that should insist on one.
5. No rollback migration (house rule: up only); rolling back means restoring the database backup.

## Open Questions

None from the owner. Reviewer attention is asked for Decision 6 (My profile judged, with its effect on
the built-in floor) and Decision 5 (the configuration-only break-glass field).
