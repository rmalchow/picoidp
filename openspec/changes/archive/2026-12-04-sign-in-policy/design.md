## Context

### Where things stand

- **The settings row.** `login-theming` (archived 2026-12-04) created the table `settings`
  (`backend/migrations/<dialect>/00014_settings.sql`): one row for the **default**, keyed by the nil UUID
  `00000000-0000-0000-0000-000000000000` (`directory.DefaultSettingsID`), and at most one row per
  **client**, keyed by the client's object id. A *scope* is "the default" or "one client". Today the row
  holds one *group* of columns, the login theme (`wordmark`, `heading`, …). Its Decision 15 reserved the
  row for this change: "`sign-in-policy` adds the policy columns (require MFA, require passkey, the
  'clients may override' list on the default) … by its own migration `ALTER TABLE settings ADD …`, `NULL`
  meaning inherit."
- **One read path.** `backend/internal/directory/settings.go` has exactly one function that reads the
  table, `readSettings(ctx, clientID, slug)`: it returns the default's row and, when asked, one client's
  row (named by object id or by `client_id`), never the hidden admin client's (`AdminClientID`
  `…0002`). Every public read (`Settings`, `PageSettings`, `SettingsPair`) wraps it, so that B3
  (`settings-provisioning`) can lay configured values over the stored ones in one place.
- **`IsZero`.** `Settings.IsZero()` is "every group empty"; `saveSettings` deletes a row that has become
  zero, so "nothing stored" is always "no row".
- **Locking.** A write locks the *owner* first (the tree, i.e. the root folder's row, for the default;
  the client's row for a client: `lockScope`), then reads its own row with `FOR UPDATE`
  (`takeSettings`). `DeleteClient` deletes the client's settings row in its transaction.

### How strongly a session is signed in

`auth.Session.AMR` (`backend/internal/auth/model.go`) records the *authentication methods* of a session
as space-separated tokens. "amr" is the OpenID Connect claim of the same name; the ID token carries it.
Where each value is written:

| `amr` | Written by | How the user signed in |
|---|---|---|
| `pwd` | `Login` (`service.go`), user without a second factor | password only |
| `pwd otp mfa` | `SecondFactor` (`pending.go`), method `totp` or `recovery` | password, then TOTP code or recovery code |
| `pwd hwk mfa` | `SecondFactor`, method `passkey` | password, then passkey |
| `hwk mfa` | `PasskeyLogin` (`passkeys.go`), answer with user verification | passkey alone, with PIN or biometrics |
| `hwk` | `PasskeyLogin`, answer without user verification (only at `IDP_PASSKEY_LEVEL=sign-in`) | passkey alone, touch only |

`Session.ACR()` is `mfa` when the tokens contain `mfa`, else `pwd`. `hwk` ("hardware key") appears exactly
when a passkey was one of the factors. **So the session already records which factor raised it**: no new
column is needed to tell a passkey session from a TOTP one (Decision 4).

### The authorization decision today

`oidc.(*Service).Authorize` (`backend/internal/oidc/authorize.go`), step 3:

```go
signIn := sess == nil || r.promptLogin
if !signIn && r.maxAge >= 0 { signIn = r.maxAge == 0 || age > r.maxAge }
needFactor := false
if !signIn && r.mfa && sess.ACR() == "pwd" {
    has, _ := auth.HasSecondFactor(db, sess.UserID)
    signIn, needFactor = has, !has
}
switch {
case (signIn || needFactor) && r.promptNone: return login_required
case signIn:     return SignIn            // web: 303 /login?return=<canonical request>
case needFactor: return SecondFactorNeeded // web: 403 "CRM requires two-step sign-in…", link /profile/security
}
```

Note what "send to `/login`" means for a user who has a second factor: they type the password again, and
because they have a factor, `Login` does not create a session but seals a **pending sign-in** (an
encrypted, authenticated cookie `__Host-idp_mfa`, valid five minutes, naming user, password-hash
fingerprint and return target) and redirects to `/login/mfa`, which offers every factor the user has.

### The admin app's two layouts

- **Separate admin host** (`IDP_ADMIN_URL` set; the dev stack): the admin host signs in through the
  built-in client `idp-admin` against the base host's `/oauth2/authorize`, and keeps an **admin
  session**, which is a row of the `grants` table for `AdminClientID` carrying the `amr` of the idp
  session it came from (`oidc.AdminSession`, `admin.go`).
- **One host** (`IDP_ADMIN_URL` unset; the *default* in `deployment/README.md`): the admin API's caller
  is simply the user of the idp session cookie (`web.(*handler).caller`), and `/admin/…` is gated by the
  same `h.gate` as `/profile/…`. **No `idp-admin` client exists and no authorization takes place.**

## Goals / Non-Goals

**Goals:**

- `require_mfa` and `require_passkey` on the default and per client, with "Clients may override" per
  field on the default (proposal § 1–2).
- An authorization for a requiring client behaves like `acr_values=mfa`; the passkey variant accepts
  only a passkey; the profile is exempt; the administration follows the default (§ 3).
- Admin API and the two admin-app sections (§ 6, MFA and passkey rows).
- Every read of the effective policy goes through `readSettings` (ready for B3).

**Non-Goals:**

- Sign-up, approval, the sign-up folder (B2, `self-signup`). This change only makes sure B2 can add its
  fields to the same group, the same "overridable" list and the same API objects.
- Configuration by file or environment (B3).
- A passkey-only sign-in (no password at all): that is `IDP_PASSKEY_LEVEL=sign-in`, unchanged here.
- New `acr` values (e.g. one for "passkey"). Applications keep seeing `pwd`/`mfa` and the `amr` list.

## Decisions

### 1. Three columns on `settings`, migration `00015_sign_in_policy.sql`

```sql
-- postgres/00015_sign_in_policy.sql
-- Sign-in policy: the second group of the settings row (openspec/specs/oidc, "Sign-in policy").
-- NULL inherits: on a client, the default's value; on the default, the built-in value (off).
-- overridable is meaningful on the default's row only: the fields clients may set, space-separated
-- in canonical order; '' on every client row.

-- +goose Up
ALTER TABLE settings ADD COLUMN require_mfa     BOOLEAN;
ALTER TABLE settings ADD COLUMN require_passkey BOOLEAN;
ALTER TABLE settings ADD COLUMN overridable     TEXT NOT NULL DEFAULT '';

-- mysql/00015_sign_in_policy.sql  (same header, plus the rerun note of 00013)
-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_mfa     BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_passkey BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS overridable     VARCHAR(255) NOT NULL DEFAULT '';

-- sqlite/00015_sign_in_policy.sql
-- +goose Up
ALTER TABLE settings ADD COLUMN require_mfa     INTEGER;
ALTER TABLE settings ADD COLUMN require_passkey INTEGER;
ALTER TABLE settings ADD COLUMN overridable     TEXT NOT NULL DEFAULT '';
```

- **Nullable booleans** (`BOOLEAN` / `INTEGER` on SQLite, as the conventions table of
  `backend/migrations/README.md` says), `*bool` in Go. Three states are needed (on, off, inherit), and
  `NULL` is the natural third; GORM reads `NULL` into a `nil` pointer on all three drivers.
- **`overridable` as a space-separated list in one `TEXT`**, the way `clients.grant_types` already stores
  its set (`"authorization_code refresh_token"`, canonical order) and `sessions.amr` its methods. Example
  values: `''` (nothing overridable, the state after the migration), `'require_mfa'`,
  `'require_mfa require_passkey'`. `self-signup` extends it by allowing three more names
  (`allow_signup require_approval signup_folder_id`) in Go: **no migration** for the list itself. The
  names are the API's field names, so the stored string, the audit detail and the JSON agree.
  `VARCHAR(255)` on MariaDB holds all five names (76 characters) with room to spare.
- **`NOT NULL DEFAULT ''`** for `overridable`: existing rows (themes stored by `login-theming`) need a
  value when the column appears, and `''` is "nothing overridable". The default is a constant, not a
  generated value, so the conventions' "set by Go, never by `DEFAULT now()`" is not touched: Go writes the
  column on every insert anyway.
- **Each statement re-runnable on MariaDB** (`IF NOT EXISTS`), as `00013_send_groups.sql` does, because
  MariaDB commits each DDL statement at once (README, "MariaDB files with several DDL statements").
  PostgreSQL and SQLite run DDL inside goose's transaction.
- **No default row is inserted.** "No policy" is still "no row, or a row whose policy group is empty".

Rejected:

- **One boolean column per overridable field** (`require_mfa_overridable`, …). Typed, but five columns
  that only the default's row uses, and every new field needs two columns instead of one. The list is
  what the proposal sketched, and validating names in Go is a few lines.
- **A JSON array** (`["require_mfa"]`). The conventions allow JSON for structured data, but a set of
  identifier-like tokens has a precedent that is easier to read in the database (`grant_types`).
- **`NOT NULL` booleans with a separate "is set" flag**, or an enum string `'on'|'off'|''`. More columns or
  string parsing for what `NULL` says directly.
- **A separate `policies` table.** Rejected already by `login-theming` (Decision 1, 15): two tables keyed
  alike, two locks, two deletions in `DeleteClient`.

### 2. The policy group in Go, and the effective rule as one pure function

```go
// directory/policy.go
type Policy struct {
	RequireMFA     *bool  `gorm:"column:require_mfa"`
	RequirePasskey *bool  `gorm:"column:require_passkey"`
	Overridable    string `gorm:"column:overridable"` // the default's only; space-separated, canonical order
}
func (p Policy) IsZero() bool // both nil and Overridable == ""

// PolicyFields are the policy's field names, in canonical order; self-signup appends its three.
var PolicyFields = []string{"require_mfa", "require_passkey"}

// SignInPolicy is what applies to one scope: no "unset" left.
type SignInPolicy struct{ RequireMFA, RequirePasskey bool }
func (p SignInPolicy) MFA() bool { return p.RequireMFA || p.RequirePasskey } // passkey implies MFA

// Effective lays own (a client's row, or empty) over def per the override rule.
func Effective(def, own Settings) SignInPolicy
// Locked lists the fields own may not set: every policy field not in def's overridable list.
func Locked(def Settings) []string
```

`Settings` gains `Policy Policy \`gorm:"embedded"\``, `Settings.IsZero()` becomes
`s.Theme.IsZero() && s.Policy.IsZero()`, and `settingsCols` gains the three columns.

The rule, per field `f`:

```
if f not in def.overridable:  value = def.f            (own.f is ignored, even if set)
else if own.f != nil:         value = own.f
else:                         value = def.f
def.f == nil counts as false
```

The proposal's table, extended with the passkey field and the cases a reviewer would ask about. "–" is
`NULL`; `ovr` is the default's overridable list:

| # | default `require_mfa` | default `require_passkey` | default `ovr` | crm `require_mfa` | crm `require_passkey` | effective crm (mfa / passkey) | demands |
|---|---|---|---|---|---|---|---|
| 1 | – | – | `''` | – | – | off / off | nothing |
| 2 | off | – | `require_mfa` | on | – | on / off | second factor |
| 3 | on | – | `require_mfa` | off | – | off / off | nothing |
| 4 | on | – | `''` | off | – | **on** / off | second factor; crm's off kept, ignored, "Locked by the default" |
| 5 | on | – | `require_mfa` | off | – | off / off | row 4 after the override is given back: crm's stored off applies again |
| 6 | – | – | `require_mfa require_passkey` | – | on | off / on | second factor **that is a passkey** (passkey implies MFA) |
| 7 | – | on | `''` | – | off | off / **on** | passkey; crm's off locked |
| 8 | on | – | `require_passkey` | – | – | on / off | second factor; crm may only add a passkey requirement, not drop MFA |
| 9 | – | – | `require_mfa` | – | – | off / off | crm overridable but sets nothing: the default's (built-in) values |
| idp-admin | on | – | `require_mfa` | (no row ever) | | on / off | second factor; overrides never reach it |

- **Values are stored independently.** `require_passkey` on with `require_mfa` off is a legal row (row 6);
  the implication is applied when the policy is *used* (`MFA()`), not when it is stored. Coupling them in
  the store would make "turn passkey off again" also need "turn MFA off", and the audit trail would show
  two changes for one click.
- **`Effective` is pure and lives in `directory`**, beside the row it reads. The Go tests table-drive
  exactly the rows above; the admin API returns its result (Decision 10) so that the admin app does not
  re-implement it.

### 3. Reading the policy: two thin wrappers of `readSettings`

```go
// directory/policy.go
// PolicyFor returns the effective policy of the client with object id id; AdminClientID and
// DefaultSettingsID give the default's. One query, through readSettings.
func (s *Service) PolicyFor(ctx context.Context, id uuid.UUID) (SignInPolicy, error)
// PolicyBySlug is PolicyFor for a client_id: one that names no directory client (idp-admin
// included) gives the default's. "" demands nothing: no client, no policy (review S4).
func (s *Service) PolicyBySlug(ctx context.Context, clientID string) (SignInPolicy, error)
```

`readSettings` already returns the default's row alone for `AdminClientID` (its `default:` branch), and
the default's row plus nothing for a slug that names no directory client, `idp-admin` included (its
subquery excludes `AdminClientID`). So **"idp-admin follows the default and never an override" falls out
of the existing read path**: `Effective(def, empty)` is the default's values, whatever `ovr` says. No
special case in the policy code.

The table of public reads from `login-theming` Decision 15, extended:

| Public read | Used by | Through |
|---|---|---|
| `Settings(id)` | admin API `GET /api/theme`, `…/theme`, **`GET /api/policy`, `…/policy`** | `readSettings` |
| `SettingsPair(id)` | `/theme/{key}.css`; **the client policy answer** (needs both rows) | `readSettings` |
| `PageSettings(slug)` | every page | `readSettings` |
| **`PolicyFor(id)`** | `Authorize`, `grantAlive`, `AdminSession`, the one-host admin gate and caller | `readSettings` |
| **`PolicyBySlug(slug)`** | `POST /login` (is the pending sign-in passkey-only?) | `readSettings` |

So B3's overlay, wrapping `readSettings`, governs every policy decision without touching a caller. Writes
read the raw row with `takeSettings`, as theme writes do, so the audit trail records stored values.

- **No cache.** Two rows by primary key; an authorization already runs several queries. Same reasoning
  as `login-theming` Decision 5.

### 4. What "meets the policy" means: `amr` tokens, no new column

```go
// auth/model.go
// Meets reports whether a sign-in with the methods amr satisfies a demand for a second factor
// (mfa) and, if passkey, for a passkey among the factors.
func Meets(amr string, mfa, passkey bool) bool {
	tokens := " " + amr + " "
	if (mfa || passkey) && !strings.Contains(tokens, " mfa ") { return false }
	return !passkey || strings.Contains(tokens, " hwk ")
}
```

| Session `amr` | demands nothing | demands a second factor | demands a passkey |
|---|---|---|---|
| `pwd` | meets | no | no |
| `pwd otp mfa` | meets | meets | **no** (TOTP or recovery code) |
| `pwd hwk mfa` | meets | meets | meets |
| `hwk mfa` | meets | meets | meets |
| `hwk` (touch-only passkey at level `sign-in`) | meets | no | **no**: one factor only |

- **The last row is deliberate.** The binding "Decided" list says "Require passkey: a passkey as the
  required *second* factor", and § 3 "Implies require MFA". A touch-only passkey alone is one factor
  (`acr` `pwd`), exactly as for `acr_values=mfa` today (oidc scenario "Second factor demanded after a
  touch-only passkey sign-in"). How strong a passkey answer must be stays `IDP_PASSKEY_LEVEL`'s
  business: at level `none` a passkey only counts with user verification, at the others also without.
- **Why no column.** The task was to find out whether the session records which factor raised it, and
  to add that minimally if not. It does: `SecondFactor` writes `pwd otp mfa` for TOTP *and* recovery code
  and `pwd hwk mfa` for a passkey; `PasskeyLogin` writes `hwk…`. Grants copy the session's `amr` at code
  issue (`issueCode`), so a refresh can be checked against it too (Decision 9).
- `HasPasskey(tx, userID) (bool, error)` joins `HasSecondFactor` in `auth/model.go` (one `COUNT … LIMIT 1`
  on `passkeys`).

Rejected: **a new `sessions.factor` column** (`totp|recovery|passkey`). Says what `amr` already says, and
grants would need it too.

### 5. Authorize: the policy is one more demand, beside `acr_values`

Step 3 of `Authorize` becomes:

```go
signIn := sess == nil || r.promptLogin
if !signIn && r.maxAge >= 0 { signIn = r.maxAge == 0 || age > r.maxAge }
needFactor, wantPasskey := false, false
if !signIn {
	pol, err := s.dir.PolicyFor(ctx, c.ID)          // the default's for idp-admin
	if err != nil { return Result{}, err }
	wantMFA := r.mfa || pol.MFA()
	wantPasskey = pol.RequirePasskey
	if wantMFA && !auth.Meets(sess.AMR, wantMFA, wantPasskey) {
		has := auth.HasSecondFactor              // one of the two is called, never both
		if wantPasskey { has = auth.HasPasskey }
		ok, err := has(db, sess.UserID)
		if err != nil { return Result{}, err }
		signIn, needFactor = ok, !ok
	}
}
switch { … unchanged …
case needFactor: return Result{Outcome: SecondFactorNeeded, ClientName: c.Name, Passkey: wantPasskey}, nil
}
```

and `web.authorize` renders, for `Passkey`:

> CRM requires a passkey. Add a passkey in your profile. **[Add a passkey]** → `/profile/security`

(the existing text "CRM requires two-step sign-in. Set up an authenticator app or a passkey in your
profile." stays for the MFA case).

- **The policy is read only when it can matter**: when a session exists and no sign-in is forced
  anyway. A signed-out browser goes to `/login` without a settings query; the policy is checked when it
  comes back with a session (the canonical request is the return target).
- **`max_age` and `prompt=login`** are checked first, as now. They force a fresh sign-in, and the return
  target carries neither (oidc "Sign-in for authorization"), so after the sign-in the request comes back
  with a fresh session, which the policy then checks. Example: crm requires a passkey, the request has
  `max_age=0`: `/login` → password → pending sign-in that only a passkey completes (Decision 6) →
  `pwd hwk mfa` → back at authorize, `max_age` gone, policy met → code.
- **`prompt=none`**: every case above that needs the browser answers `error=login_required`, as the
  current requirement says ("With `prompt=none`, every case that would need the browser SHALL instead
  redirect with `error=login_required`"), including "the user has no factor". Rejected:
  `interaction_required` for the policy cases. OpenID Connect allows it for "needs some interaction other
  than login", but this idp answers `login_required` for the very same situation under `acr_values=mfa`
  today, and a client reacts to both by sending an interactive request, which then shows the step-up or
  the page. Two codes for one situation would only differ by where the demand came from.
- **Order with the gate (client admission).** Unchanged: the gate runs after the sign-in decisions, so a
  user who is not admitted is first asked for the factor and then refused. The alternative (gate first)
  would tell a stranger "no access" without them proving the factor; the current order reveals nothing
  more than today's `acr_values=mfa` flow.

Worked trace, **crm with `require_passkey`** (row 6 of Decision 2), alice has a passkey and a TOTP secret,
her browser holds a session from this morning with `amr` `pwd otp mfa`:

```
1. GET /oauth2/authorize?client_id=crm&redirect_uri=…&scope=openid&code_challenge=…&state=s1
   Authorize: session valid, no max_age → PolicyFor(crm) = {mfa: off, passkey: on}
              wantMFA (passkey implies it), Meets("pwd otp mfa", mfa, passkey) = false (no hwk)
              HasPasskey(alice) = true → signIn
   303 /login?return=/oauth2/authorize?client_id%3Dcrm…
2. GET /login?return=…          crm's theme (unchanged rule), the password form
3. POST /login (alice, password, return=…)
   web: policy of the return target = PolicyBySlug("crm") → passkey required
   auth.Login(…, passkeyOnly=true): password ok, has a factor; has a passkey → seal
        {user: alice, fp: …, return: …, passkey: true}   (5 minutes)
   303 /login/mfa   Set-Cookie: __Host-idp_mfa=<sealed>
4. GET /login/mfa   PendingSignIn: Passkey options only; TOTP and recovery not offered
   "Confirm it's you" · "CRM requires a passkey." · [Use a passkey]
5. POST /login/mfa method=passkey …   SecondFactor: passkey ok → session amr "pwd hwk mfa",
   the old session rotated (its sign-ins move to the new one)
   303 /oauth2/authorize?client_id=crm…
6. Authorize: Meets("pwd hwk mfa", mfa, passkey) = true → gate (sales admits alice) → code
   303 https://crm…/callback?code=…&state=s1&iss=…   (ID token: amr [pwd hwk mfa], acr mfa)
```

Had alice posted `method=totp` at step 5 (a crafted form), `SecondFactor` answers `ErrWrongCode` (401,
"That code or passkey was not accepted."), no session. Had bob (TOTP only) come instead: step 1 sees
`HasPasskey(bob) = false` → `needFactor` → 403 "CRM requires a passkey…". Had bob come signed out: step 1
→ `/login`; step 3 seals `passkey: false` (he has none), `/login/mfa` offers his TOTP, he gets `pwd otp
mfa`, and step 6 shows him the same 403 page, now *signed in*, so the link to `/profile/security` works
at once.

### 6. The passkey-only second-factor step: a flag sealed into the pending sign-in

`pendingState` (`auth/pending.go`) gains `Passkey bool \`json:"passkey,omitempty"\``. `auth.Login` gains a
parameter `passkeyOnly func(context.Context) (bool, error)`, passed by `web.login` from the return target
(below) and called **only after a successful password check** (review nit: a failed or throttled attempt
costs no settings query, and failures keep their timing); `Login` seals `passkeyOnly() &&
HasPasskey(user)`. Then:

- `PendingSignIn` reports `TOTP = Recovery = false` when the flag is set, and `Pending.PasskeyOnly =
  true`; `mfa.html` shows a line "This application requires a passkey." above the passkey button, or
  "The administration requires a passkey." when the return target is a path of the admin app (one-host
  layout). Below it, a link **"Lost your passkey? Sign in to My profile with another factor"** →
  `GET /login/mfa/cancel`, which clears the pending cookie and redirects to
  `/login?return=/profile/security` (review S2): the profile is not governed, so the next sign-in offers
  every factor, a recovery code included, and the user can register a new passkey there.
- **A passkey removed during the five minutes** (from another session, or by an administrator removing
  the user's second factors): `PendingSignIn` then offers nothing but the way out, and `SecondFactor`
  refuses every method. The user starts again from `/login` and gets an ordinary pending sign-in, since
  `HasPasskey` is now false. Accepted: rare, and nothing is weakened.
- `SecondFactor` refuses `MethodTOTP` and `MethodRecovery` as `ErrWrongCode` when the flag is set,
  **before** checking the code, so a recovery code is not consumed by a refused attempt, and the throttle
  counts the attempt as it counts a wrong code.

The **policy of a return target** is computed in `web` (it already parses return targets for theming,
`authorizeClient` in `theme.go`):

| Return target | Policy | Example |
|---|---|---|
| `/oauth2/authorize?client_id=X…` | `PolicyBySlug(X)`: X's effective, the default's when X is no directory client (`idp-admin` included) | `crm` → crm's |
| `/admin` or `/admin/…`, one-host layout | the default's | `/admin/objects/…` |
| anything else | none: the web helper returns `(policy, governed=false)` and asks no store | `/profile/`, `/profile/security` |

On the admin host the admin app signs in through `/oauth2/authorize?client_id=idp-admin`, which the first
row covers. An unknown `client_id` gets the default's policy for this purpose only: its authorization is
refused anyway, so the worst case is a passkey-only step for a request that never yields a code.

- **Why seal it rather than recompute it at `/login/mfa`.** The flag must hold for `GET` (what to offer)
  and `POST` (what to accept). Recomputing needs the return target before `SecondFactor` opens the pending
  sign-in, i.e. opening it twice or a new `auth` function exposing the return target (`login-theming`
  rejected exactly such an `auth.PendingReturn`). Sealing it makes the decision once, at the password
  check, where the spec says it is taken; the five-minute window in which a policy change would not yet
  apply ends at the next authorization, which checks again anyway.
- **Why only when the user has a passkey.** Without one, a passkey-only step would offer nothing and
  leave the user stuck on `/login/mfa`. With the normal step the user ends up signed in and at the
  authorize page that explains what is missing (trace above, bob).
- **No step-up without the password.** Today `acr_values=mfa` sends a `pwd` session through `/login`
  again, password included; the policy does the same. A "second factor only" step for an existing session
  would be a new flow with its own state; not needed for this change.

Rejected: **sending a TOTP session straight to `/login/mfa`.** The proposal phrased it so ("sent back to
`/login/mfa` offering the passkey only"); there is no pending sign-in without a password check, and
inventing one from a session would weaken what a pending sign-in proves.

### 7. My profile is exempt by construction

The policy is consulted only in `Authorize`, in grant checks (Decision 9) and in the admin gates
(Decision 8). `/profile/…` and `/api/me/…` use `h.gate` and the idp session as they do now and never ask
for a policy. A user without a second factor, under a default that requires one, signs in with the
password, lands on `/profile/security`, enrols TOTP or a passkey, and can then use applications. The
spec states the exemption explicitly ("the profile app and its API SHALL accept any valid session") so
that no later change adds a check there by accident.

### 8. The administration follows the default, in both layouts

The proposal assumes the admin app always signs in through the client `idp-admin`. That is true only on
a separate admin host; with `IDP_ADMIN_URL` unset (the default layout) the admin app uses the idp session
directly and no authorization ever runs, so "idp-admin follows the default" would simply never apply.
This change therefore states the rule for the *admin app*, in both layouts:

- **Separate host.** Authorization for `idp-admin` applies the default's policy (Decision 3: `PolicyFor`
  gives the default's for `AdminClientID`). `AdminSession` (each admin API request) also checks the admin
  session's stored `amr` against the default's policy: a session signed in before the default was
  tightened stops working (401; the app sends the browser to the admin host's `/login`, which runs the
  authorization, which asks for the factor). **The lookup stays policy-agnostic** (review B1): sign-out on
  the admin host (`adminLogout`) finds the idp session through `AdminSession`, and must keep working for
  a session that fails the policy. So `AdminSession` returns `(*AdminSession, meets bool, error)`;
  `caller` refuses when `meets` is false, `adminLogout` ignores it. Nothing is revoked on a policy
  failure; signing in again replaces the admin session. Worked case: the default is tightened while alice
  has a `pwd` admin session; her API requests get 401, she chooses "Sign out", and her idp session ends
  with every sign-in made in it, as before.
- **One host.** `caller` (admin API) treats an idp session that does not `Meets` the default's policy as
  no caller (401), **without ending it**: the same session is perfectly good for `/profile`. The
  `/admin/…` gate (today `h.gate`, shared with the profile; it gets an admin-specific variant) decides as
  `Authorize` does: session meets → the app; the user has a factor that would meet it → `303
  /login?return=/admin/…` (the pending sign-in that follows is passkey-only if the default requires a
  passkey, Decision 6); the user has none → 403, "The administration requires two-step sign-in" (or "…a
  passkey"), linking to `/profile/security`. Without that page a user lacking the factor would loop
  between `/login` and `/admin/` forever.

The cost is one settings read (one row) per admin API request. Rejected: **exempting the admin app on one
host** (documented as a gap). The administration is the most valuable target in the system; an
administrator who switches on "Require MFA" for the default would be surprised to find that it protects
every application but the admin app.

### 9. Existing sign-ins: rechecked at every code exchange and refresh

When an administrator switches on "Require passkey" for crm, crm may hold refresh tokens from sign-ins
made with a password alone. Two choices:

| | Grandfather (let them run out) | Recheck (chosen) |
|---|---|---|
| online sign-in | ≤ 8 h, ends with the idp session | refused at next refresh |
| offline sign-in (`offline_access`) | up to **90 days** | refused at next refresh |
| cost | none | one settings read per refresh |

Chosen: **recheck**. `grantAlive` (`oidc/grants.go`), which every code exchange, refresh, refresh-token
introspection and admin-code redemption already calls to re-check admission, also checks
`auth.Meets(g.AMR, pol.MFA(), pol.RequirePasskey)` against `PolicyFor(c.ID)`. A refresh or code exchange
that fails it is refused with `invalid_grant` and **nothing is revoked** (review S8, *(Decided by Claude while the owner was away, after the review of 2026-12-04; revisit if wrong.)*). The
grant row stays until it expires and the purge removes it; if the policy is relaxed meanwhile, the same
refresh token works again. The client then sends the user through `/oauth2/authorize`
again, which asks for the missing factor. Introspection of such a refresh token answers inactive.

- **Why refuse and not revoke.** The first draft revoked, arguing that a grant's `amr` "can never meet
  the stricter policy again". That was wrong: the *policy* can change back, and an administrator who
  switches "Require passkey" on by mistake and off a minute later should not have signed every crm user
  out for good. Refusing is reversible; revoking is not. A failure of the gate (admission) still revokes,
  as before; that is a different requirement with its own history.
- **Access tokens and userinfo are not rechecked.** An access token lives 300 seconds (oidc scenario
  "Exchange"); checking the policy at userinfo and access-token introspection would add a query to the
  hottest endpoints for at most five minutes of difference. The gate (admission) is rechecked there
  because losing access is urgent; a stronger sign-in requirement is not.
- **Step-up in one app keeps others' grants** (the oidc scenario "Step-up for one app keeps another
  app's online sign-in"): grants move to the new session but keep their own `amr`. A wiki grant made with
  `pwd` is therefore refused at refresh once wiki requires MFA, even if the browser has since stepped up
  for crm. wiki's next authorization then passes silently (`prompt=none` works, the session now meets
  it). Acceptable.

Rejected: **grandfathering**. A policy that takes up to 90 days to bite is not what "require" means to
the administrator switching it on.

### 10. Admin API: `/api/policy` and `/api/clients/{id}/policy`

Routes, in a new `web/admin_policy.go`, registered in `mountAdminAPI` beside the theme's:

| Route | Permission | Answer |
|---|---|---|
| `GET /api/policy` | `read` on the root folder | 200 default policy |
| `PATCH /api/policy` | `write` on the root folder | 200 default policy |
| `GET /api/clients/{id}/policy` | `read` on the client | 200 client policy |
| `PATCH /api/clients/{id}/policy` | `write` on the client | 200 client policy |

The checks reuse `themeTarget` (renamed `settingsTarget`): `targetOf` the root folder or `target` the
client, then `need`. A path id that is no client is 404, as for the theme.

**Default policy:**

```json
{ "require_mfa": true, "require_passkey": null, "overridable": ["require_mfa"] }
```

**Client policy** (row 4 of Decision 2: crm's off kept while locked):

```json
{
  "require_mfa": false,
  "require_passkey": null,
  "locked": ["require_mfa", "require_passkey"],
  "effective": { "require_mfa": true, "require_passkey": false }
}
```

- `locked` and `effective` are computed by `Locked` and `Effective` (Decision 2) from both rows
  (`SettingsPair`, one query). They are in the answer so that the admin app does not re-implement the
  override rule, and so that "the API shows it as locked" holds for every API user. The theme answer has
  no merged values because the admin app needs the default's values anyway for "Default: ACME"; here
  `effective` *is* what the app shows for a field that follows the default.
- **No `updated_at`.** It is the row's time, which a theme change also moves; shown as "policy last
  changed" it would be wrong. The audit log has the history.
- **PATCH, default:** `{"require_mfa": true}`, `{"require_passkey": null}` (unset: built-in off),
  `{"overridable": ["require_passkey", "require_mfa"]}` (replaces the list; stored de-duplicated in
  canonical order `require_mfa require_passkey`). `overridable: null` is 400 (one spelling of "none":
  `[]`). An unknown name is 422 naming `overridable`. A non-boolean value is 400, as for every malformed
  field.
- **PATCH, client:** `require_mfa` / `require_passkey` as `true`, `false` or `null` (follow the default).
  `overridable` is an unknown field there: 400. Setting a locked field to a value other than its current
  one is **409**, code `locked`, naming the field, message "locked by the default"; nothing is written.
  A no-op passes. **`null` on a locked field is accepted** (review S6): clearing a kept value cannot
  weaken anything, and lets an administrator of crm tidy up a value that only confuses.
- **Booleans use `null` for inherit.** The theme refused `null` because `""` already meant inherit for
  strings; a boolean has no such spelling, so `null` is the one.

Why 409 and not 422: the value itself is fine (`true` is a valid `require_mfa`); what refuses it is the
state of another object, the default. That is the admin API's conflict class (`not_empty`, `root`,
`cycle` are 409 too), and B3's "set by configuration" will be a 409 for the same reason.

The locked check reads the default's row inside the write's transaction **without** locking it (the
lock order stays that of `login-theming` Decision 10: client row, then the client's settings row). If an
administrator withdraws the override at the very moment a client's administrator writes, the write may
pass; the stored value is then simply one more "kept but ignored" value, which the effective rule
already handles. The check is a courtesy to the caller; `Effective` is the enforcement.

Chosen: **`/api/policy`** and `/api/clients/{id}/policy`. They mirror the theme's pair, name the second
group of the settings row as `login-theming` Decision 15 named it ("a Policy group"), and B2 extends the
same objects with `allow_signup`, `require_approval`, `signup_folder_id`.

Rejected paths:

- `/api/sign-in` and `/api/clients/{id}/sign-in`: read like an action ("sign in!"), not a resource.
- `/api/settings/sign-in` + `/api/clients/{id}/sign-in`: the brief's example; the two scopes would not
  mirror each other, unlike `/api/theme` + `/api/clients/{id}/theme`.
- `/api/settings` + `/api/clients/{id}/settings` carrying the policy (what `login-theming` Decision 15
  sketched): the theme already lives at `/api/theme`, so `settings` would hold "everything but the
  theme" under a name that promises everything.

### 11. The store write: `UpdatePolicy`

```go
type PolicyPatch struct {
	RequireMFA, RequirePasskey **bool   // nil: unchanged; *nil: unset
	Overridable                *[]string // default only; nil: unchanged
}
func (s *Service) UpdatePolicy(ctx context.Context, actor Actor, id uuid.UUID, p PolicyPatch) (def, own Settings, err error)
```

The same shape as `UpdateTheme`: `lockScope` (tree or client row), `takeSettings`, compare field by
field, `saveSettings` with only the changed columns, one audit event. `Overridable` on a client id is an
`*InvalidError` (the API refuses it as an unknown field before it gets here). A locked change returns a
new `*LockedError{Field}` → 409 in `adminFail`. `lockScope`'s audit naming becomes a parameter, so the
default's events say `{"policy": "default"}` where theme events say `{"theme": "default"}`.

`saveSettings` keeps deleting a row whose groups are all empty. Example: crm has no theme and its only
policy value `require_passkey: true`; setting it to `null` deletes crm's row. Setting a theme heading on
a crm row that holds a policy value updates the same row; `DeleteClient` deletes the row with both.

### 12. Audit: `policy.update`

One event per write, in its transaction, target the client (kind `client`) or the root folder (kind
`folder`), detail in the shape of `theme.update`:

```json
{"client_id": "crm", "changes": {"require_passkey": [null, true]}}
{"policy": "default", "changes": {"require_mfa": [null, true], "overridable": [[], ["require_mfa"]]}}
```

A patch that changes nothing records nothing. Rejected: one action per field (`policy.mfa.set`…), or
reusing `theme.update` / a generic `settings.update`: the audit list filters by action, and "who changed
the sign-in requirements" is a question asked on its own.

### 13. Admin app: one `PolicyEditor`, two places

A new component `policy-editor.ts`, `<idp-policy-editor [client]="null | crm" [editable]>`, mirroring
`ThemeEditor`'s structure (admin-theming-ui Decisions 5, 6, 13): section head with Edit, or Save and
Cancel; one layout in view and edit; loading keyed on the client's id, late answers dropped; refusals at
the field they name (a 409 `locked` included), others under the head; read-only without `write`.

**The row grid is shared.** `theme-editor.ts` keeps its five-cell grid (label · switch · value · tag ·
actions) in its component styles. It moves to the admin app's `styles.scss` as `.adm-rowgrid` (with
`.adm-rowgrid.plain`, and the inner `.row`, `.lbl`, `.sw`, `.tag`, `.act` scoped under it so that no global
`.row` leaks, and the 40rem stacking), used by both editors; `theme-editor.ts`
keeps only what is its own (textarea, accent, thumbnails, upload). Rejected: copying the grid rules into
the new component (two copies drift) or growing `attr-form` (rejected for the theme editor already).

**Settings → Sign-in** (above Theming, in `settings-page.ts`'s `.kit-stack`):

```
Sign-in                                                          [Edit]
How strongly users must sign in to applications. My profile is never affected.
A passkey is a second factor: requiring one also requires two-step sign-in.
                                             Clients may override
Require MFA        (●  ) On                  (  ○) Off
Require passkey    (  ○) Off   Built-in      (●  ) On
```

Columns: label · value toggle · tag · "Clients may override" toggle (the actions cell holds it, labelled
by the column head and, for screen readers, "Clients may override Require MFA"; below 40rem, where the
column head is hidden, the toggle carries the visible text "Clients may override"). An unset default shows
off, tagged "Built-in". Saving sends `patchOf(loaded, current)`: `require_mfa`/`require_passkey` as
`true`/`false` when changed (the default's toggles never send `null`; a built-in off stays unset until
someone saves a value), `overridable` as the full list when any of its toggles changed. Notice: "Saved
the default sign-in policy."

**Confirmation on the default** (review S5, *(Decided by Claude while the owner was away, after the review of 2026-12-04; revisit if wrong.)*): a save that switches Require MFA or
Require passkey on (from off or unset) first asks, through the app's `Confirm` pattern: "This applies to
the administration at once. You may have to sign in again." The section's intro says the same in one
sentence. Switching off, or changing only "Clients may override", asks nothing.

**Client → Sign-in tab** (after Theming; `Tab` gains `'sign-in'`, label "Sign-in", offered for clients):

```
Sign-in                                                          [Edit]
How strongly users must sign in to crm. A field not switched to Own follows the default.
Require MFA        🔒                  On        Locked by the default
                                                 crm's own value Off has no effect
Require passkey    (●  ) Own   (●  ) On
```

Per field: "Own" toggle (accessible name "Own require MFA") · value toggle · tag. Off: the value shows
`effective`, tagged "Default". On: the value toggle starts from the own value as loaded, else from the
effective value. Saving sends `null` for a field switched back to the default. A locked field shows a
lock icon instead of the "Own" toggle, the effective value, the tag "Locked by the default", and, when
the client keeps an own value, a muted line "crm's own value Off has no effect" with a **Clear** button
for a caller with `write` (review S6), which sends `{"<field>": null}` at once, as image removal does in
the theme editor; nothing else of it is editable. Notice: "Saved the sign-in policy of crm."

**Implied MFA** (review nit; choice recorded): `effective` stays field by field, as stored and
overridden, so that it always answers "what would this row say on its own". The editor marks Require
MFA with the tag "Implied by passkey" when its effective value is off and Require passkey's is on.
Rejected: returning `require_mfa: true` in `effective` in that case; the row would then show "on,
Default" for a default that says off, and the administrator would look for a switch that is not there.

`admin-api.ts` gains `DefaultPolicy`, `ClientPolicy`, `PolicyField = 'require_mfa' | 'require_passkey'`,
`policy(id | null)`, `patchPolicy(id | null, body)`. `object-pane.ts` gains `@case ('sign-in')` inside
`@if (o.kind === 'client')`, as Theming has.

Rejected: **radio buttons "(•) Default ( ) Own"**, as § 6 sketched (admin-theming-ui Decision 6 already
rejected them: two controls for one boolean, against the house rule that an editable boolean is a
toggle); **hiding locked fields** (an administrator of crm would not learn why crm demands MFA).

### 14. Dev seed

`backend/scripts/seed/plan.go` gets a policy step after the themes: the default lets clients override
both fields and sets nothing (`overridable = "require_mfa require_passkey"`), and `crm` requires a
passkey (row 6 of Decision 2). A policy group already stored is left as it is and counted as found, like
every seeded object. `dev-rp` (registered by `dev rp` itself) is left alone, so OIDC tests through it
behave as before until the hand check sets a policy on it.

### 15. What this change does not touch

- **The `theming` spec.** `changes.html` planned "MODIFIED theming → renamed concept 'settings' where
  needed". No sentence of it becomes wrong: it speaks of themes, and a theme is still stored, inherited,
  emptied and audited as it says. The shared row is an implementation detail (`login-theming` Decision
  15). The only spec sentence about the row's lifetime, directory's "Deleting a client SHALL delete its
  theme", is modified instead.
- **Discovery.** `acr_values_supported` stays `pwd`, `mfa`: the policy introduces no new class.
- **The `/login` passkey button for a touch-only key.** At `IDP_PASSKEY_LEVEL=sign-in`, a touch without
  PIN gives `amr` `hwk`, which meets neither demand (Decision 4); the authorization sends the user back to
  `/login`, where the password then leads to the passkey step. This is today's behaviour under
  `acr_values=mfa` (oidc scenario "…after a touch-only passkey sign-in"). Hiding or upgrading the button
  for a return target that demands MFA would change passkey sign-in for `acr_values` too; left for a
  follow-up if the owner finds it awkward (Risks).

### 16. Ready for `self-signup` and `settings-provisioning`

- B2 appends `allow_signup`, `require_approval`, `signup_folder_id` to `PolicyFields`, their columns to
  `Policy` and `settingsCols` (its own migration), their rows to `Effective`, to the API objects and to
  the editor. `overridable` and the lock rule need no change. Its sign-up folder is not a boolean; the
  rule is the same ("not overridable → the default's").
- B3 wraps `readSettings` (and refuses writes to configured fields with 409): every policy decision
  listed in Decision 3 sees the configured values, and the editor's lock cell (Decision 13) is where a
  "set by configuration" mark goes.

## Implementation notes

Deviations and details settled while implementing the admin app (task group 6), 2026-12-04:

- **The editor's columns.** The shared `.adm-rowgrid` (`styles.scss`) gives the value column the slack
  (`minmax(0, 1fr)`), because the theme's values are text boxes. The policy's values are toggles, so
  `policy-editor.ts` overrides the column template above 40rem only: value `auto`, the slack after the
  tag. Without it the "Default" and "Locked by the default" tags sat at the far right edge, a screen
  width away from the value they describe. Below 40rem the shared stacking applies unchanged. The
  theme editor's look is unchanged (its grid rules moved verbatim, scoped under `.adm-rowgrid`).
- **The kept value of a locked row is a grid line of its own**, spanning from the value column to the
  end (below 40rem, the whole width), rather than a line inside the value cell: inside the cell it
  wrapped word by word on a phone. Example: "crm's own value Off has no effect  [Clear]" below
  Require passkey's "Off · Locked by the default".
- **Clear's notice.** Clearing a kept value says "Cleared crm's own value of Require MFA."; the design
  named no text for it.
- **The confirmation** uses the app's `Confirm` (`confirm.ts`) in place of the Save button while a
  requirement is newly switched on (`needsConfirm`): the trigger reads "Save", the question "This
  applies to the administration at once. You may have to sign in again.", the confirming button
  "Save" (styled as a destructive action, as `Confirm` always does, like "Rotate secret"). While it
  asks, the editor's own Cancel is hidden, so only the question's Cancel shows. Submitting the form
  (Enter) while a confirmation is due sends nothing.
- **"Implied by passkey"** is computed from the values the row shows, so it also appears on the
  default's Require MFA (off, with Require passkey on) and follows the draft while editing.

## Risks / Trade-offs

- **Tightening a policy signs users out of that application** (next refresh, Decision 9). Intended; the
  admin app's Sign-in section says nothing about it today. A short sentence in `deployment/README.md`
  ("takes effect at the next sign-in and the next token refresh").
- **Getting back in.** Three real cases, also in the `deployment/README.md` bullet (review S2):
  1. *No second factor yet:* the "needs a second factor" page links to `/profile/security`, which any
     session reaches (Decision 7); enrol TOTP or a passkey there.
  2. *Lost passkey:* "Lost your passkey?" on the passkey-only step (Decision 6) leads to a profile
     sign-in, where TOTP or a **recovery code** completes the second factor; register a new passkey.
  3. *A passkey cannot be registered at all* (no authenticator, no browser support) while the default
     requires one: no administrator reaches the admin app. The way back is an SQL update of the default
     row: `UPDATE settings SET require_passkey = NULL WHERE id = '00000000-0000-0000-0000-000000000000'`
     (`require_mfa` likewise).
  The confirmation on the default (Decision 13) makes the third case hard to reach by accident.
- **What "require passkey" proves** (review S1, *(Decided by Claude while the owner was away, after the review of 2026-12-04; revisit if wrong.)*). It proves possession of *a* registered
  passkey of the user, not that the passkey was registered under a passkey. Any session with a second
  factor (`pwd otp mfa`) can register one at `/profile/security`; so a password plus a TOTP code is enough
  to add a passkey that then meets the requirement. Likewise, under Require MFA, a user without any factor
  enrols the first one from a password-only session: **trust on first use**. Both are documented here and
  in the README. Rejected: allowing passkey registration only from `hwk` sessions, or factor enrolment
  only from `mfa` sessions. Either would close the recovery paths above (case 1 enrols from a `pwd`
  session, case 2 from an `otp` one), and an administrator removing second factors would become the only
  recovery, for every lost device.
- **Touch-only passkey bounce** (Decision 15): one extra round through `/login` for users of PIN-less
  keys at level `sign-in` on requiring clients.
- **One more query per authorization, refresh and admin API request**: two rows by primary key.
- **Five-minute window**: a policy changed between a password check and its second factor applies at the
  next authorization, not to that pending sign-in (Decision 6).

## Migration Plan

- `00015_sign_in_policy.sql` adds three columns; existing rows read as "nothing set, nothing
  overridable". Upgraded installations behave exactly as before.
- Rollback: restore the backup and run the previous image (a previous binary refuses version 15).
- `deployment/README.md`: a "Sign-in policy" bullet beside Theming.

## Open Questions

None blocking. Decided while the owner was away (2026-12-04); revisit if wrong:

1. `hwk` alone (touch-only passkey) does **not** satisfy "require passkey" (Decision 4). The proposal's
   rejected-alternatives line ("Passkey as the only way to sign in … is `IDP_PASSKEY_LEVEL=sign-in` plus
   require passkey") could be read the other way; the binding "Decided" list ("a passkey as the required
   *second* factor") was followed.
2. Existing refresh tokens are rechecked and refused, neither grandfathered nor revoked (Decision 9;
   "refuse, not revoke" decided after the review).
3. The admin app follows the default in the one-host layout too (Decision 8).
4. Paths `/api/policy`, `/api/clients/{id}/policy` (Decision 10); 409 `locked` for a locked field,
   `null` accepted on it.
5. After the review: a confirmation when switching a requirement on for the default (Decision 13), and
   passkey enrolment left open to any session with a second factor (Risks).
