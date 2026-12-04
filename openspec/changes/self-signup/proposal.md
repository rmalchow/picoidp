## Why

Nobody can create their own account today. Every user of the idp is made by an administrator: on the
admin app's "New user" page (`/admin/users/new`), through the admin API (`POST /api/folders/{id}/users`),
or once by the bootstrap (`IDP_BOOTSTRAP_ADMIN_USERNAME`). An application that wants to let the public
register, say a community wiki or a customer portal, has to send every new person to an administrator.

The shaping proposal `docs/proposals/sign-in-policy/` settled the shape on 2026-12-04 (§ 4 "Sign-up",
§ 5 "Approval", § 6 the admin UI rows). Its split (`changes.html`) makes this change **B2**, after
**B1** `sign-in-policy` (archived 2026-12-04 as `openspec/changes/archive/2026-12-04-sign-in-policy/`),
whose settings row, override rule and lock this change reuses, and before **B3**
`settings-provisioning`, which will make every setting configurable from a YAML file.

## What Changes

### Three more settings on the sign-in policy

B1 introduced the **sign-in policy**: a group of columns on the `settings` table, stored once for the
**default** (the whole idp, the row keyed by the nil UUID `00000000-0000-0000-0000-000000000000`) and at
most once per **client** (an OpenID Connect application such as `crm` or `wiki` in the dev seed). Each
field is *on*, *off* or *unset*; unset on a client means "follow the default", unset on the default means
"the built-in value". The default also carries, per field, a switch **"Clients may override"**: where it
is off, a client's own value is kept but ignored ("Locked by the default").

This change adds three fields to that same group, under the same rule and the same lock:

| Field | Values | Meaning |
|---|---|---|
| `allow_signup` | on / off / unset (built-in: off) | the sign-in page offers "No account? Create one" |
| `require_approval` | on / off / unset (built-in: off) | a new account cannot sign in until an administrator approves it |
| `signup_folder_id` | a folder / unset (built-in: none) | where new accounts are created; without one, nobody can sign up |

Example, the dev seed after this change: the default lets clients override all five fields and sets
none of the new ones; the client `wiki` sets `allow_signup` on, `require_approval` on and the sign-up
folder `/signups`. So `/login?return=/oauth2/authorize?client_id=wiki…` shows the sign-up link, and
`/login?return=/profile/` (the profile's own sign-in, which follows the default) does not.

### Self-service sign-up with email verification

```
/login (sign-up open)            /signup                      mail "Confirm your address"
  [Sign in]                        Username   [nina    ]        /signup/verify?token=…
  No account? Create one ──▶       Email      [nina@…  ]  ──▶          │ GET: "Create the account nina?" [Create account]
                                   Name       [Nina Ruiz]               │ POST
                                   Password   [••••••••]                ▼
                                   Repeat     [••••••••]        user created in the sign-up folder
                                   [Create account]             ├ approval off → signed in, back to the application
                                                                └ approval on  → "Your account awaits approval";
                                                                   approvers mailed
```

- **Nothing is stored before the address is verified.** The form's values travel *sealed* in the mail
  link: encrypted and authenticated under the key encryption key (`IDP_KEY_ENCRYPTION_KEY`), exactly as
  the pending second-factor cookie `__Host-idp_mfa` already is, but valid 24 hours. "Sealed" means the
  browser carries the data and cannot read or change it; the server keeps no row for it. So an
  abandoned sign-up leaves nothing behind and cannot reserve a username or someone else's address. The
  password travels only as its Argon2id hash, never in clear, not even encrypted.
- **Uniqueness is checked again when the link is used**; a username or address taken in the meantime
  sends the user back to the form with their values kept.
- **Throttled like sign-in**, per address and per client IP; no CAPTCHA.
- **The link confirms, it does not act on GET.** Opening it shows "Create the account nina?" with one
  button; the account is created by that button's POST. Mail scanners that follow every link in a mail
  (common in companies) would otherwise create the account and take its first session.
- **Signing up grants no access.** A user created in `/signups` can sign in to `wiki` only if `/signups`
  (or a folder above it) is listed under the client's "Who may sign in". The client's Sign-in tab warns
  when it is not.

### Approval by an administrator

With `require_approval` on, the new user is created **awaiting approval** (`users.approved_at` is
`NULL`): visible and editable in the admin app, but not *active*, so they cannot sign in. Signing in
with the right password answers "Your account awaits approval"; a wrong password answers as any failed
sign-in, so a stranger learns nothing.

Everyone who could approve, i.e. every active user holding `write` on the new user (in practice: `write`
held recursively on the sign-up folder or above it), gets a mail with a link to the user in the admin app.
Approving is `POST /api/users/{id}/approve` (audited as `user.approve`), and the user gets a mail saying
they may now sign in. Rejecting is deleting the user, as today.

The Users list gets a filter "Awaiting approval", and such users carry a pill of that name.

### Admin app

- **Settings → Sign-in** and **client → Sign-in** gain three rows: two toggles and a folder picker (the
  picker already used to pick a folder on the create page).
- The client's Sign-in tab warns when sign-up is on but the effective sign-up folder is not admitted by
  "Who may sign in", and both sections warn when sign-up is on without a folder.
- A user awaiting approval shows the pill and an "Approve" button in its header.

## Capabilities

### New Capabilities

- `signup`: the sign-up settings and when sign-up is open, the sign-up form, the sealed link, account
  creation at verification, approval and its mails.

### Modified Capabilities

- `authentication`: sign-in refuses a user awaiting approval with its own page; the throttle counts
  sign-up requests; the sign-up forms are protected like the sign-in form; a password set by sign-up is
  audited like any other.
- `directory`: a user records when it was approved; a user awaiting approval is not active.
- `oidc`: the sign-in policy carries the sign-up fields under its override rule.
- `theming`: the sign-up pages belong to the client of their return target, like `/login`.
- `admin-api`: the policy fields, their validation and the sign-up folder's references; a user's
  approval state; `POST /api/users/{id}/approve`; the search filter `awaiting=1`; the permission table.
- `admin-ui`: the three policy rows and their warnings; the "Awaiting approval" filter, pill and the
  Approve action.

## Impact

- **Migration** `00016_self_signup.sql` in all three dialects: three columns on `settings`, one on
  `users`, existing users backfilled as approved at their creation time.
- **Backend**: `internal/directory` (policy fields, users' approval, sign-up creation), `internal/auth`
  (new `signup.go`: form, seal, verification; `Login` refuses awaiting users), `internal/access`
  (who holds a permission on an object, for the approvers), `internal/mail` (three templates),
  `internal/web` (pages `/signup`, `/signup/verify`, the link on `/login`, approve endpoint, policy API).
- **Frontend** (admin app): `admin-api.ts`, `policy-editor.ts`, `chip.ts`, `fields.ts`,
  `object-list.ts`, `object-actions.ts`, `object-pane.ts`, with specs.
- **Seed and docs**: `backend/scripts/seed/plan.go` (folder `signups`, sign-up on for `wiki` with
  approval, `uma` as approver), `deployment/README.md`, `docs/development.md`.
- **No new dependency, table or setting** beyond the three policy fields; no new environment variable
  (mail is already required).
