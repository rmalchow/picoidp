## Why

picogit, the git server that signs people in through picoidp, now lets `git` sign in with the **device
flow** (RFC 8628): a program without a browser shows a code and a link, the person opens the link in any
browser and allows it, and the program is then signed in. In picoidp that approval creates a **grant**, the
row in `grants` that stands for one sign-in of one person to one client and holds the hash of its **refresh
token** (the secret with which the client can later ask for fresh tokens without the person). picogit asks
for the scope `offline_access`, keeps the refresh token, and uses it about once an hour while the person
works with git, to learn whether the person is still active and admitted and which groups they have now.

Two things in picoidp make that awkward today.

1. **A device sign-in ends when the browser that approved it signs out.** `EndSession`
   (`backend/internal/oidc/grants.go:123`) deletes the session and *every* grant made in it, "offline ones
   and admin sessions included". For a browser application that is right: the person signs out of the wiki
   in this browser, and the wiki's sign-in in this browser ends. For a device sign-in the browser was only
   borrowed for a minute to say yes; the thing that is signed in is a laptop's git, a build server, a
   script. The owner's words: "we should not tie it to the browser session - this would make device auth
   for, e.g. non-interactive processes quite awkward."
2. **It ends after 30 unused days, and after 90 days in any case** (`offlineIdleTTL`, `offlineMaxTTL`,
   `backend/internal/oidc/oidc.go:30`). A job that runs once a quarter loses its sign-in between two runs.
   Since the client now asks hourly while it is in use, a blocked person or a lost admission shows within
   the hour; the owner's words: "since we check often, the lifetime can be much, much longer ... any user
   changes along the way are reflected almost immediately anyways."

### Worked example

ana runs `git push` on her laptop on Monday morning. git prints `https://idp.example.org/device` and the
code `WDJB-MJHT`. She opens the link in the browser where she is signed in to picoidp, and allows picogit.
picoidp stores a grant for (ana, picogit) that names her browser session for picogit as the session it
was made in. In the evening she signs out of picogit's web console, which sends her to picoidp's sign-out
page, and she confirms.

| | Today | With this change |
|---|---|---|
| Monday evening, after the sign-out | the session is deleted **and the device grant with it** | the session is deleted; the device grant stays |
| Tuesday, `git pull` | picogit's hourly refresh gets `invalid_grant`; git asks ana to sign in again with a new code | the refresh succeeds; ana notices nothing |
| ana is blocked on Wednesday | refresh refused, as today | the same: refused within the hour |
| ana wants to end the laptop's sign-in herself | only by ending the browser session it was made in, if that still exists | a list "Device sign-ins" in My profile with **End** for each |
| the laptop's git is not used for two months | the grant ended after 30 unused days | still valid; it ends after 90 days without use, and 12 months after it was made at the latest |

## What Changes

- **A grant made by the device flow with `offline_access` no longer ends with the browser session in which
  it was approved.** Every explicit end of a session (sign-out, RP-initiated logout, ending a session in My
  profile, forgetting a browser, the admin app's sign-out) keeps such grants. Device grants *without*
  `offline_access` and all grants of browser clients are unchanged.
- **Such a grant lives up to 12 months** from the first token exchange, and ends after **90 days without
  use** (the owner's decisions; today 90 days and 30). Both are settings of the deployment,
  `IDP_DEVICE_TOKEN_MAX` and `IDP_DEVICE_TOKEN_IDLE`, with these defaults. Browser clients keep 30 and 90
  days as constants. An application may have shorter limits of its own for what it hands out (picogit
  has); then the lower one counts, and picoidp neither knows nor needs to know them.
- **My profile lists the caller's device sign-ins** (application, when allowed, last used, valid until) and
  ends exactly one of them. This is new and needed: once the session is gone, nothing in picoidp lists the
  grant today, and ending the session was the only way a person could end one sign-in.
- **The last use is shown.** It is already stored: every refresh rewrites the grant's row with
  `updated_at` (`backend/internal/oidc/token.go:277`), and the first exchange does too (`token.go:190`).
  No write is added and no timer is involved.
- A column `grants.device` tells a device grant from a code grant.

A second change, `admin-revokes-sign-ins` (the folder beside this one), lets an administrator see and end
a person's sign-ins, one by one or all device sign-ins at once. The owner asked for it together with this
one. It can be built before or after; it uses the column `grants.device` of this change.

Everything else that ends a sign-in keeps doing so; the design checks each one against the code, because
the important question for this change is which of them work **only by way of the session**.

## Impact

- `backend/internal/oidc/grants.go` (`EndSession`, `refreshExpiry`), `backend/internal/config/config.go` (two settings), `device.go` (`approveDevice`),
  `oidc.go` (the constants, the `grant` struct), a new small file for the list; `backend/internal/web/me.go`
  (two routes); the profile app (one list in Security); a migration on the three dialects.
- Specs: `oidc` (Refresh tokens, RP-initiated logout), `profile` (Own sessions; Own device sign-ins), and
  `authentication` (Sign-out; Remembered account on the sign-in page). The admin app's sign-out keeps its
  wording: an admin session holds no device sign-in, because the admin client refuses the device flow.
- **Browser clients get no such options.** `IDP_DEVICE_TOKEN_IDLE` and `IDP_DEVICE_TOKEN_MAX` apply to device
  sign-ins only. A browser application keeps 30 and 90 days as constants, as it has today. The reasons are in the
  design (Decision 4): no deployment has asked for a browser limit, the archived change `client-lifetimes` removed
  the per-client lifetimes for that reason, and a browser's sign-in is the one a shared computer keeps.
- Clients: nothing changes for a client's requests. A client that relied on a sign-out ending its device
  sign-ins must end them itself at the revocation endpoint (`/oauth2/revoke`), which picogit does.
- **Risk, in plain words:** a lost or stolen laptop keeps its sign-in until somebody ends it: the person in
  My profile, the person or an administrator in the client (picogit deletes its own token and revokes the
  grant), an administrator by disabling the person, or the person by changing the password. Signing out in
  a browser no longer does it, and the sign-in can now be up to a year old.
