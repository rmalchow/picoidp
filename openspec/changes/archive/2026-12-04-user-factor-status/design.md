## Context

How the second factor reaches the admin app today, end to end:

1. `auth.Service.SecondFactors(ctx, userIDs)` (`backend/internal/auth/passkeys.go`) runs two queries
   per page of users — `SELECT DISTINCT user_id FROM totp_secrets WHERE user_id IN (…)` and the same on
   `passkeys` — and returns `map[uuid.UUID]bool`.
2. `objectsJSON` (`backend/internal/web/admin.go`), the one function rendering directory objects for
   every admin endpoint (`GET /api/objects/{id}`, `GET /api/folders/{id}/children`, `GET /api/search`,
   the answers of writes, the roots of `GET /api/session`), sets `o["second_factor"]` from it.
   Related objects — a group's members, ACL principals, audit actors — are rendered by a second
   function, `refsJSON`, as **references**: a smaller object (id, kind, name, and for a user the caller
   can read: email, display name, avatar, state), without `second_factor`.
3. The admin app shows `second_factor` as a pill in the user's header ("2FA" green with a shield, or a
   plain "No 2FA") and in the Second factor section; neither the Users list nor a group's Members list
   shows it.

Who sees it: anyone the user object is returned to, i.e. anyone holding `read` on the user (admin-api
"Visibility"). Removing factors (`DELETE /api/users/{id}/mfa`) needs `credentials`.

A worked example with the people of `docs/users/example-setups.md` § 5, as an administrator would check
them before requiring passkeys on `finance-tool` (the dev seed enrols no factors; these would be set up
by hand in My profile): walter has an authenticator app and two passkeys (laptop and phone), xena only
an authenticator app. `finance-tool` admits the group `finance`, so the administrator opens `finance`
and reads its Members list. Today both read "2FA" on their own pages and nothing in the list. After
this change:

| user | `second_factor` | `factors` | header pills | Members / Users list row |
|---|---|---|---|---|
| walter | `true` | `{"totp": true, "passkeys": 2}` | 2FA · TOTP · Passkey ×2 | TOTP · Passkey ×2 |
| xena | `true` | `{"totp": true, "passkeys": 0}` | 2FA · TOTP | TOTP |
| a member without factors | `false` | `{"totp": false, "passkeys": 0}` | No 2FA | (nothing) |

So xena is the one to talk to before Require passkey goes on.

## Goals / Non-Goals

**Goals**

- Tell TOTP and passkeys apart, and how many passkeys, on the user page, in the Users list and in a
  group's Members list.
- Close the gap the docs record.

**Non-goals**

- Listing the passkeys (names, added, last used) to administrators. The user sees those in My profile.
- Removing one factor of a user (today: all at once). Not asked for.
- A filter "users without passkey" in the Users list. Useful before requiring passkeys, but a new search
  parameter and UI; left for when it is asked for.

## Decisions

### 1. Shape: `factors: {totp, passkeys}` beside `second_factor`

```json
{"kind": "user", "name": "walter", "second_factor": true, "factors": {"totp": true, "passkeys": 2}, …}
```

`second_factor` stays: it is in the admin-api spec ("whether it has a second factor"), the header's
2FA pill and the Remove button use it, and it is exactly `totp || passkeys > 0`. Nesting the detail
under `factors` keeps the user object's top level about the account, and leaves room for a third kind
without another top-level key.

`passkeys` is a count, not a boolean, because the owner's example is "Passkey ×2" and because "has one
passkey" is a weaker position than "has two" (lose the phone, lose the only passkey): an administrator
preparing a passkey requirement wants to see that.

Rejected:

- **Replacing `second_factor` by `factors`.** Saves one key; costs a spec change of the existing
  property and every consumer, for no reader's benefit.
- **A sub-resource `GET /api/users/{id}/factors`.** One more endpoint and one more request per user
  page, and no way to show it in the list without N requests. The data is two small numbers; it belongs
  on the object.
- **Top-level `totp` and `passkeys` keys.** `passkeys` at the top level reads like a list of passkeys.

### 2. Permission: `read` on the user, like `second_factor` — revisit if wrong

The factor kinds and the passkey count go to everyone who may read the user, the audience that already
sees `second_factor`.

Why not `credentials`: `credentials` is the permission to *act* on a user's credentials (send a reset,
remove second factors). Knowing which kinds a user has enrolled is not acting, and the administrators who
need it most are those preparing a sign-in policy: they hold `write` on a client and typically `read` on
the users it admits, not `credentials` on them. Restricting it would also make the user object's shape
depend on the caller's permissions, a first in this API (today every readable object has the same keys;
only `permissions` differs).

What it reveals beyond today: next to nothing. A reader of a user already reads that user's audit
trail (`docs/users/permissions.md`, the `read` row), which records `user.mfa.totp.add`/`remove` and
`user.mfa.passkey.add`/`rename`/`remove`, the latter with the passkey's id and name
(`auth/passkeys.go`, `auth/totp.go`). Kinds and count are therefore derivable at `read` today, only
laboriously. The new fields add no secret, no credential id, no public key, no passkey name and no
dates; they make an existing fact readable at a glance.

### 3. Recovery codes left: not exposed — revisit if wrong

Cheap (one more `GROUP BY` on `recovery_codes`, where a used code is deleted), but:

- not actionable for an administrator: only the user can generate new codes, in My profile; an
  administrator can only remove all factors, and a count does not change that decision;
- it reveals activity that is not visible today: using a recovery code is not audited (only issuing
  them, `user.mfa.recovery.issue`), so a count that drops from 10 to 9 would newly tell a reader that
  the user just signed in with a code, i.e. probably lost their phone;
- it would add a third number to the pills ("Codes 3/10"), cluttering the list.

The user's own view (My profile › Security) keeps showing the remaining codes.

### 4. Query: still two per page, the passkey one a `GROUP BY`

`SecondFactors` becomes

```go
type Factors struct { TOTP bool; Passkeys int }
func (s *Service) SecondFactors(ctx, userIDs) (map[uuid.UUID]Factors, error)
```

with `SELECT user_id FROM totp_secrets WHERE user_id IN (…)` (one row per user at most: `user_id` is the
table's key) and `SELECT user_id, COUNT(*) AS n FROM passkeys WHERE user_id IN (…) GROUP BY user_id`.
Still two queries per page, still portable SQL on the three dialects (no dialect-specific function;
`totp_secrets.user_id` is the primary key and `passkeys_user` indexes `passkeys.user_id`).
`Factors.Any()` gives `second_factor`.

**References too.** `refsJSON` already collects the ids of the users the caller can read (for their
avatars); it calls `SecondFactors` once more for them and adds `factors` to those user references. That
puts the factors in a group's Members list, the list § 5 of the user docs needs, and anywhere else a
readable user is named (an ACL principal, an audit actor), at one more pair of batched queries per
answer. A user reference the caller cannot read carries no `factors`, as it carries no email.

### 5. The admin app: one helper, three places

`rules.ts` gains `factorPills(o): string[]` — `"TOTP"` when `factors.totp`, then `"Passkey"` for one
passkey or `"Passkey ×N"` for more; empty for none or when `factors` is absent (an unreadable user
reference). Used by:

- **the header** (`object-pane.ts`): after the existing "2FA" pill, one pill per entry, tone `ok`;
  "No 2FA" stays as is (no factor pills then);
- **the Second factor section** (`user-attrs.ts`): the pills, then one sentence naming the kinds in
  words: "Authenticator app (TOTP) and 2 passkeys." / "1 passkey." / "Authenticator app (TOTP)."; "No
  second factor enrolled" unchanged. The Remove button is unchanged;
- **the Users list** (`object-list.ts`): the same pills in the Status column after the state marks,
  in the plain neutral pill style ("No 2FA"'s, not the `muted` tone, which dims a deleted row), so that
  state (disabled, expired, awaiting) stays the first thing read. A user without factors gets no pill
  there (no "No 2FA" in every row: the absence is the signal);
- **a group's Members list** (`relations.ts`): the same neutral pills after a member's expiry pill.
  This is where an administrator checks the members of the group a client admits.

Rejected: **a shield icon with a tooltip in the list**. Smaller, but a tooltip is not visible while
scanning a list for "who has no passkey", which is the job.

### 6. Where the rule lives in the specs

- `admin-api` "Browsing" (MODIFIED): "and whether it has a second factor" becomes "whether it has a
  second factor, whether it has a TOTP secret and how many passkeys it has". The "never a secret" part is
  stated generally for the factors: no factor's secret, identifier, name or key.
- `admin-ui` "Attribute display" (MODIFIED): the mark beside the name and the Second factor section show
  the factor kinds and the passkey count.
- `admin-ui` "Object lists" (MODIFIED): the Users list shows each user's factor kinds and passkey count.
- `admin-api` "Memberships over the API" (MODIFIED): a member the caller can read carries its factor
  kinds and passkey count; `admin-ui` "Members and memberships" (MODIFIED): a member shows them.

## Risks / Trade-offs

- **One more fact per user visible at `read`** (Decision 2). The owner may prefer `credentials`; then
  the key is omitted for callers without it, and the list marker disappears for them.
- **"Passkey" is not a promise that Require passkey will be met.** Under `IDP_PASSKEY_LEVEL=none` a
  passkey registered earlier without user verification is counted but cannot complete a passkey-only
  sign-in. The table does not record user verification per passkey, so the count cannot tell; the
  docs say to treat the pill as "has registered a passkey".
- **Counts go stale on screen** while the user adds a passkey elsewhere; reloading the page shows it,
  as for every other attribute.

## Migration Plan

None.

## Open Questions

None.
