## Why

Today only an **application** can ask for a stronger sign-in. An application (an OpenID Connect
*client*, such as `crm` or `wiki` in the dev seed, `backend/scripts/seed/plan.go`) sends the browser to
`/oauth2/authorize`; if that request carries the parameter `acr_values=mfa`, the idp insists that the user
has passed a **second factor** (a code from an authenticator app, a recovery code, or a passkey) before it
issues a code. "acr" is OpenID Connect's *authentication context class reference*: a label for how strongly
the user signed in. This idp knows two: `pwd` (password, or a passkey without a PIN, alone) and `mfa`
(two factors). Whether an application sends `acr_values=mfa` is decided by whoever configures *that
application*, not by the administrator of the idp.

An administrator therefore cannot say "everyone signing in to CRM must use a second factor", let alone
"…must use a passkey", and cannot say it for the whole idp either. The shaping proposal
`docs/proposals/sign-in-policy/` (§ 1–3, § 6) settled the shape on 2026-12-04; this change is **B1** of
its split (`changes.html`). B2 (`self-signup`) and B3 (`settings-provisioning`) follow and reuse what
this change builds.

## What Changes

### Two new settings: "Require MFA" and "Require passkey"

A **sign-in policy** is a small set of switches that decides how strongly a user must sign in before the
idp lets them into an application. This change brings the first two:

| Field | Meaning when on |
|---|---|
| `require_mfa` | the user must have passed a second factor (TOTP code, recovery code or passkey) |
| `require_passkey` | the user must have passed a passkey as one of their factors; implies `require_mfa` |

Like a theme (the `login-theming` change, already archived), a policy exists once as the **default**
(for the whole idp) and at most once **per client**. Each field is *on*, *off*, or *unset*: unset on a
client means "follow the default", unset on the default means "the built-in value", which is off.

### "Clients may override": the default decides what clients may change

Unlike a theme, where every client may replace every field, a policy is a security decision, and the
administrator of the whole idp may not want a client's administrator to weaken it. So the default carries,
per field, a switch **"Clients may override"**. Where it is off, the client's own value is ignored. The
proposal's table, with the result each row gives:

| Default says | Clients may override? | crm says | Effective for crm |
|---|---|---|---|
| require MFA **off** | yes | **on** | **on**: crm demands more than the default |
| require MFA **on** | yes | **off** | **off**: crm is allowed to relax it |
| require MFA **on** | **no** | off (set back when it was allowed) | **on**: crm's off is kept but ignored, shown "Locked by the default" |
| require MFA unset | yes | unset | **off**: nothing set anywhere, the built-in value |

Withdrawing the override does **not** erase crm's stored value; turning the override back on restores it.

### What a requiring client does to the sign-in

- **Require MFA** makes every authorization for that client behave exactly as if it carried
  `acr_values=mfa`: a user signed in with a password alone is sent through the second-factor step again; a
  user who has no second factor at all gets the existing page "CRM requires two-step sign-in", linking to
  `/profile/security` where they can set one up.
- **Require passkey** is the same, except that only a passkey counts. A user signed in with password and
  TOTP code is sent back through `/login`, and the second-factor step that follows then offers **only the
  passkey**. A user without any passkey gets the same kind of page, naming passkeys.
- **My profile is exempt.** Signing in to `/profile` involves no client. Were it governed too, a user
  without a second factor could never reach the page where they set one up.
- **The administration follows the default, never an override.** The admin app is not an ordinary client
  (on a separate admin host it signs in through the built-in client `idp-admin`; on the same host it uses
  the idp session directly). It always gets the default's values.
- **Existing sign-ins** of a client whose policy is tightened are not grandfathered: their next refresh
  is refused and they must sign in again (design.md Decision 9).

### Admin API and admin app

- `GET`/`PATCH /api/policy` (the default) and `GET`/`PATCH /api/clients/{id}/policy` (a client), with the
  same permissions as the theme: `read`/`write` on the root folder for the default, on the client for a
  client. Every change is audited as `policy.update`.
- On the admin app's **Settings** page, a **Sign-in** section above Theming: per field a toggle and a
  "Clients may override" toggle.
- On a client, a **Sign-in** tab after Theming: per field an "Own" toggle and the value; a locked field
  shows "Locked by the default" and cannot be edited.

### Storage

The two fields and the list of overridable fields are three new columns on the existing `settings` table
(migration `00015`, all three databases), the row that already holds the theme for the default and for
each client.

## Capabilities

### New Capabilities

None. The sign-in policy is part of how the idp answers an authorization (`oidc`), and its storage shares
the settings row that `login-theming` introduced.

### Modified Capabilities

- `oidc`: ADDED "Sign-in policy" (fields, inheritance, overriding, what a session must have, recheck on
  refresh); MODIFIED "Sign-in for authorization" (the policy demands a second factor or a passkey like
  `acr_values=mfa` does).
- `authentication`: MODIFIED "Second-factor step" (a pending sign-in that only a passkey completes).
- `admin-api`: ADDED "Sign-in policy administration"; MODIFIED "Caller" (one host: the idp session must
  meet the default policy), "Admin session" (it ends when it no longer meets it), "Operation permissions"
  (four rows).
- `admin-ui`: ADDED "Sign-in policy editing"; MODIFIED "Admin app" (one host: the "needs a second factor"
  page), "Directory browser" (the client's Sign-in section), "Settings page" (the Sign-in section).
- `directory`: MODIFIED "Delete" (deleting a client deletes its sign-in policy too).

`theming` is not modified, although `changes.html` expected a rename to "settings" there: no sentence of
the theming spec becomes wrong (design.md Decision 15).

## Impact

- **Backend:** migration `00015_sign_in_policy.sql` (three dialects); `internal/directory/settings.go`
  and a new `policy.go` (the policy group, the effective rule, the write); `internal/oidc/authorize.go`,
  `grants.go`, `admin.go` (the checks); `internal/auth` (`HasPasskey`, `Meets`, the passkey-only pending
  sign-in); `internal/web` (`admin_policy.go`, the one-host admin gate and caller, `/login` and
  `/login/mfa`, the "needs a passkey" page); the dev seed.
- **Frontend (admin app):** a new `policy-editor.ts` used by `settings-page.ts` and `object-pane.ts`;
  `admin-api.ts`, `rules.ts`; the row grid of `theme-editor.ts` moves into the app's styles so both
  editors share it.
- **Behaviour for existing installations:** none until someone sets a policy; the migration adds empty
  columns.
- **Docs:** `deployment/README.md` (what the policy does, who may set it), `docs/development.md` (the
  seeded example).
- **Not in this change:** sign-up and approval (B2), configuration by file or environment (B3).
