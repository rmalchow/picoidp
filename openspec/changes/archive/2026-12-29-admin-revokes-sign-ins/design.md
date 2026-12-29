## Context

Drafted in the picogit project by reading picoidp's code at the state of 2026-12-29, read only; file and
line references are to that state. A companion of `device-grants-outlive-sessions`, whose design explains
session, grant, offline grant and device grant.

## Decision 1: what the administrator's list contains

`GET /api/users/{id}/sign-ins`: the person's grants that hold a refresh token (`refresh_hash` set) and
have not ended, at directory clients.

| In the list | Why |
|---|---|
| device sign-ins | the case that started this |
| sign-ins of browser applications, with or without `offline_access` | "refresh tokens" is general; a refresh token copied out of an application's storage is ended the same way |
| **not** the admin app's sessions (grants of the built-in admin client) | they are sessions of the administration with rules of their own (`oidc/admin.go`); disabling ends them |
| **not** browser sessions (`sessions`) | not asked for. See the note below |
| **not** approved device authorizations whose code was not exchanged yet | nothing to show for some seconds; the bulk action does end them (Decision 3) |

Each row: a reference (the keyed hash `grantRef`, `oidc/grants.go:44`, never the grant's id, which is part
of the refresh token), client id and name, kind, `created_at`, `updated_at` as last use, the end.

**Honest note on browser applications.** Ending a browser application's sign-in kills that refresh token.
It does not sign the person out of the browser: while their session for that application lives, the
application's next redirect gets a new sign-in without a question. That is right for "a token was copied",
and it is not "lock this browser out"; for that the administrator disables the person. The admin app says
so in the confirmation for a browser row, in one short sentence.

## Decision 2: ending one

`DELETE /api/users/{id}/sign-ins/{ref}`: permission `credentials` on the person (`need(w, set,
access.Credentials)`, as `web/admin_creds.go:65`); deletes the grant found among that person's grants by
reference; an unknown reference is 404. Unlike deleting a password (`auth/admin.go:35`), an administrator
may end their own: it harms nobody. Recorded as `user.sign_in.revoke` with the administrator as actor, the
person as target and the client as related object (`dir.Record`, as `oidc/device.go:466` records
`device.approve`).

## Decision 3: ending all device sign-ins of one person

`POST /api/users/{id}/sign-ins/revoke-devices`.

| | |
|---|---|
| ends | every grant of the person with `device` set: with or without `offline_access`, exchanged or approved a second ago and not yet exchanged |
| leaves | browser sessions; sign-ins of browser applications; admin sessions; remembered browsers; password and factors; stored consents (the person is not asked again for consent when they allow a device anew); pending device authorizations that nobody has approved, since they belong to no person yet |
| keys that belong to nobody in particular | client secrets are not touched: they are an application's, replaced on the client's page |
| before | the admin app asks with the numbers from the list it already shows: "End 3 device sign-ins of ana? picogit 2, kubectl 1" |
| after | the answer carries what was really ended, by client; the list is loaded again |
| audit | one entry `user.device_sign_ins.revoke`, actor the administrator, target the person, with the total and the count for each client |
| transaction | one: the person's row lock (`lockUser`, as `auth/admin.go:43`), the delete, the audit entry |

**A sign-in approved at the same moment.** `approveDevice` (`oidc/device.go:429`) takes the same row lock
of the person at its start (it does not today). Then every approval is either before the bulk action, and
ended and counted by it, or after it, and stays: it is a new decision of the person, made after the
administrator's, and it shows when the list is loaded again. Without the lock an approval could commit
between the count and the delete and be ended without being counted. A client that polls for an approval
which the bulk action has ended gets `invalid_grant` "the sign-in has ended" (`device.go:221`), as after
any revocation.

**The numbers in the question can be stale** (ana allows a device while the dialog is open). The action
ends what exists when it runs and reports that; it does not refuse because the number changed.

**How it relates to disabling the person.** Disabling (`dir.UserInactive`, `oidc/oidc.go:84`,
`auth/service.go:142`) ends sessions, every sign-in, remembered browsers and mail codes, and refuses every
new sign-in. The bulk action is the smaller tool: the person keeps working in the browser and can allow
devices again at once. If the thief may know the password, it is not enough; the administrator deletes the
password or disables the person, both of which end the device sign-ins too.

## Decision 4: what the ended application and the person learn

- **The application is told nothing.** Its next refresh is refused with `invalid_grant`; userinfo and
  introspection refuse the grant's access tokens at once (`grantExists`, `grants.go:54`); a resource server
  that only verifies the JWT itself accepts it for up to 5 more minutes. picogit, which refreshes hourly,
  ends its own token within the hour.
- **The person** no longer sees the row in My profile ("Device sign-ins", from the other change) and is
  mailed that their sign-in settings changed (`SettingsChanged`, as after an administrator removed a
  factor, `auth/admin.go:226`), once for a bulk action.

## Rejected

- **Only device sign-ins in the list.** The owner's sentence says refresh tokens; one list with a kind
  column costs no more.
- **The bulk action ends browser applications' sign-ins too.** With the sessions alive most would be back
  at the next click; an action that looks thorough and is not. Ending sessions as well is disabling by
  another name.
- **A bulk action that also ends sessions** ("sign this person out everywhere"). Not asked; open point 2.
- **Showing the address of the last refresh.** For a confidential client it is the application server's.

## Decisions taken, and what is left out

1. **The bulk action is for one person.** "A bulk revoke action" is read as all device sign-ins of one person,
   as the owner's sentence asks for a person's sign-ins. Ending the sign-ins of several people in one step, from
   the people list, is not designed here: it needs a permission check and one audit entry for each person, and
   nobody has asked for it yet.
2. **An administrator does not end a person's browser sessions here.** Ending them would make ending a browser
   application's sign-in complete, but it is not asked for, and disabling the person already does it. Left out.
3. **The person is mailed** after a single end and after a bulk action, as the other credential actions mail.
4. **picoidp has no API keys that belong to a person** (see the proposal), so the bulk action covers device
   sign-ins only; client secrets stay with their applications.

## Tests

- List: ana's exchanged grants of both kinds with the right kind and last use; not bob's, not the admin
  app's, not an unexchanged one; without `credentials` on ana, refused as the other credential routes.
- End one: the refresh is refused afterwards; userinfo refuses its access token; an unknown reference and
  bob's reference under ana's id are 404 and change nothing; one audit entry naming the client.
- End all device: three device grants (one unexchanged) and one browser grant; the three are gone, the
  browser grant and the session stay; the answer and the one audit entry say 3 with the counts by client;
  the unexchanged one's poll gets `invalid_grant`; with none, the answer says 0 and nothing is recorded.
- The race: an approval and the bulk action started together, many times: afterwards the grant either does
  not exist and was counted, or exists and was not.
- The mail: one after a single end, one after a bulk action.
