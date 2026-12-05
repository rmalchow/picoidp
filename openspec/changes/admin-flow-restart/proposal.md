## Why

On 2026-12-05 the owner hit this on the separate admin host (the layout where `IDP_ADMIN_URL` is set
and the admin app lives on a host of its own, e.g. `https://admin.idp.example.com/admin/`):

1. 09:07 — he opened `/admin/` on the admin host without an admin session. The admin host's
   `GET /login` (`adminLogin` in `backend/internal/web/adminhost.go`) started an **admin sign-in
   flow**: an OAuth authorization-code request, with PKCE, from the admin host to the base host's
   `/oauth2/authorize`, on behalf of the built-in client `idp-admin`. The flow's secrets (the random
   `state`, the PKCE code verifier and the return target) are kept only in a cookie named
   `__Host-idp_admin_flow_<first 8 characters of state>`, encrypted and valid for **10 minutes**
   (`adminFlowTTL`, `adminhost.go:21`). The browser landed on the base host's sign-in form.
2. The tab was left open.
3. 10:44 — he submitted the form, passed the email verification step, and the base host created his
   idp session (the ordinary sign-in session of the base host) and sent the browser back to
   `<admin host>/login/callback?code=…&state=…&iss=…`.
4. `adminCallback` looked for the flow cookie. The browser had dropped it at 09:17 (`Max-Age=600`),
   so the callback answered **400 "Signing in to the administration failed."** with a "Try again" link.
5. "Try again" worked at once: it started a new flow, the base host already had his idp session, so
   `/oauth2/authorize` answered with a code without showing a form, and the callback found the new
   flow's cookie.

The failure is pre-existing: any admin sign-in whose base-host part takes more than 10 minutes ends
on that error page, although nothing went wrong that the user could fix — step 5 is exactly what the
idp could have done by itself.

The owner decided on 2026-12-05: when the callback finds no valid flow cookie and the response carries
no `error`, the idp starts a fresh admin sign-in once instead of showing the error page; nothing is
redeemed without the cookie; a one-shot marker keeps a browser that blocks cookies from looping, so
the second failure shows the existing error page.

## What Changes

- **The admin host's `GET /login/callback` restarts the sign-in once.** When the response carries no
  `error` parameter, its `iss` is the issuer, and the flow cookie is missing, unreadable, expired or
  belongs to another `state`, the callback answers `303 /login?restart=1` instead of the error page.
  The code in that response is not redeemed and no cookie is set or cleared. The restarted flow
  returns to `/admin/`: the original return target lived only in the lost cookie (design Decision 3).
- **The restarted flow is marked in its `state`.** `GET /login?restart=1` starts a flow exactly as
  today, but its `state` ends in `.r`. A callback for a marked `state` that again finds no valid flow
  cookie shows the existing error page. The base host echoes `state` back unchanged, so the marker
  survives a browser that keeps no cookies at all — which a marker cookie would not (design
  Decision 2).
- **Everything else is unchanged**: a response with `error` (the user refused, the account is
  disabled, the sign-in policy is not met …) or with a wrong `iss` still shows the error page; a
  callback whose cookie is valid but whose code is refused by `oidc.Service.AdminSignIn` still shows
  the error page; the "Try again" link stays.
- **One-host layout: no change.** Without `IDP_ADMIN_URL` the admin app is reached with the idp
  session itself (`adminGateOneHost`); there is no flow cookie and no callback, so nothing can expire
  between two steps.

No new setting, endpoint, table, cookie or dependency. The only new surface is the query parameter
`restart=1` on the admin host's existing `GET /login`, which only changes how that flow's `state` is
formed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: "Admin sign-in on a separate host" — a callback without a valid flow cookie restarts
  the sign-in once, without redeeming the code; a callback of a restarted flow fails as before.

## Impact

- `backend/internal/web/adminhost.go`: `adminLogin` (marks the `state` of a flow started with
  `restart=1`), `adminCallback` (restart instead of the error page for a flow-cookie failure of an
  unmarked flow). `backend/internal/web/admin_test.go`: `TestAdminHost` (the "wrong state" case now
  restarts) and a new test for the restart.
- No change in `backend/internal/oidc` (the `state` bound of 512 bytes admits the two extra
  characters), no migration, no template change, no frontend change.
- Docs: `docs/admin/security.md` (the flow cookie row), `docs/admin/troubleshooting.md` (the
  remaining causes of "Signing in to the administration failed."), `docs/admin/keys-and-secrets.md` (an
  admin sign-in flow in flight during a key change now restarts by itself).
