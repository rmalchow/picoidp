## Why

The owner: "an admin should be able to revoke apikeys and refresh tokens", and "for admins, there should be
a bulk revoke action".

Today an administrator of picoidp cannot see or end one sign-in of a person. A **sign-in** here is a
**grant**: the row in `grants` for one person at one client, holding the hash of its **refresh token**, the
secret with which the client fetches fresh tokens without the person. No admin route lists or deletes
grants or sessions. What an administrator can do is larger: disable the person, or delete their password
or factors (`backend/internal/web/admin_creds.go`), each of which ends *every* session and sign-in.

With the change `device-grants-outlive-sessions` a device sign-in (a laptop's git, a build server) lives up
to a year and no longer ends with a browser's sign-out. When ana reports her laptop stolen, the
administrator needs something between "nothing" and "lock ana out of everything".

### Worked example

ana has: a browser session for the wiki with its sign-in; picogit's git on her laptop and on a build
server (two device sign-ins); `kubectl` on the laptop (a third). The laptop is stolen.

| The administrator | Ends | ana afterwards |
|---|---|---|
| opens ana, "Sign-ins", and ends the row "picogit, device, last used 2 hours ago" | that one grant | the laptop's git is refused within the hour; everything else works. (Two picogit rows differ only by date: picoidp does not know machine names) |
| chooses "End all device sign-ins", is told "3 device sign-ins: picogit 2, kubectl 1", confirms | the three device grants | works on in the browser; allows git on the build server again with a new code |
| disables ana (exists today) | every session, every sign-in, remembered browsers, mail codes | cannot sign in at all until enabled again |

## What Changes

- **A list of a person's sign-ins for the administrator**: every grant of that person at a client that
  holds a refresh token and has not ended, of browser applications and of devices alike ("refresh tokens"
  is general), each with application, kind (browser or device), allowed, last used, valid until.
- **Ending one of them.**
- **Ending all device sign-ins of a person at once**, after a confirmation that names how many and at
  which applications. It leaves the person's browser sessions and the sign-ins of browser applications.
- Each action needs the permission `credentials` on the person, as deleting a password does, is recorded
  in the audit log (the bulk action as one entry with the counts), and mails the person that their
  sign-in settings changed, as the other administrator's credential actions do.

**About "API keys": picoidp has none that belong to a person.** Read in the code: there is no table and no
credential of that kind. The only long-lived secret besides passwords and factors is a confidential
client's **client secret**, which belongs to an application, not a person, and which an administrator
already replaces (`POST /api/clients/{id}/secret`, `web/admin_creds.go:172`,
`directory.RotateClientSecret`, `directory/clients.go:627`). Tokens from the client-credentials grant are
JWTs of 5 minutes with no stored grant; replacing the secret ends the application's ability to get new
ones. So in picoidp this change is about sign-ins. The person's API keys of the owner's sentence exist in
picogit (its access tokens from the profile page), and that half belongs to picogit.

## Impact

- `backend/internal/oidc` (list, end one, end all device), `backend/internal/web/admin_creds.go` (three
  routes), the admin app (a "Sign-ins" group on the person's page); `approveDevice` takes the person's row
  lock.
- Specs `admin-api` (new requirement), `admin-ui` (the person's page).
- Needs `grants.device` from `device-grants-outlive-sessions` to tell the kinds apart. Built before that
  change, the list has no kind and the bulk action waits.
