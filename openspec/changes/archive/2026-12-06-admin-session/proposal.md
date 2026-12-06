## Why

Until now the admin app trusted whatever session it was handed. In the one-host layout (no
`IDP_ADMIN_URL`) the admin API read the ordinary idp session cookie `__Host-idp_session`: a laptop left
unlocked with a signed-in browser, or a stolen idp session cookie, was an open admin app for as long as
that session lived (up to 168 hours with the defaults). The separate-host layout already had an admin
session of its own (`__Host-idp_admin`, made by the built-in OIDC client `idp-admin`), but it was
`SameSite=Lax`, lived 8 hours regardless of use, needed no fresh proof of anything, and its "Sign out"
ended the whole idp session.

The rework-sign-in proposal (§5, §9 req. 17) asks for one rule in both layouts: the admin app has a
session of its own, entered only with a fresh proof of a factor the user holds, short-lived, ended by
anything that changes the user's credentials, and left with a "Sign out" that ends only it.

## What Changes

- **One admin session, both layouts.** The admin app is entered the same way whether it lives at
  `https://www.idp.acmealias.org/admin/` (one host) or `https://admin.idp.acmealias.org/admin/`
  (separate host): `GET /admin/login` starts an authorization-code flow with PKCE for the built-in
  client `idp-admin` against the base host's `/oauth2/authorize`, and `GET /admin/login/callback`
  redeems the code inside the binary and sets `__Host-idp_admin`. The admin API reads only that
  cookie; the idp session cookie never opens it, on either host. The built-in client therefore exists
  in both layouts; its one redirect URI is `<admin origin>/admin/login/callback`, where the admin
  origin is `IDP_ADMIN_URL`, or `IDP_BASE_URL` without it. The admin host's old `/login`,
  `/login/callback` and `/logout` are gone.
- **The cookie is `SameSite=Strict`.** A page on another site cannot make the browser send it at all,
  not even on a top-level link. Navigations that arrive from another site (a link in a mail; the base
  host's redirect to the admin host's callback) are answered by a tiny page that loads the same address
  again from the admin origin, which does carry the cookie.
- **Entry needs a proof within 5 minutes.** The authorization endpoint answers `idp-admin` only for a
  session that proved a held factor within `auth.ProofWindow` (5 minutes, `sessions.proved_at`); any
  other session is sent to "Confirm it's you" (`/login?enrol=proof&return=<the authorization request>`),
  which already exists for My profile. The code exchange checks the proof again. Right after a
  sign-in the proof is fresh, so entry is direct; later it costs one factor. A user holding no second
  factor proves the password: their sign-in now records its own time as the proof.
- **Lifetimes.** The admin session ends after 1 hour without a request, 8 hours after it was made,
  with its idp session, when its user becomes inactive, and on any password or factor change of its
  user (including one made from the very session it came from).
- **Its own sign-out.** `POST /admin/logout` ends the admin session only and clears the idp session's
  `proved_at`, so the next entry asks for a factor again. The idp session (and My profile) stays.
  Signing out of the idp still ends both.
- **Every admin request is judged** by `SignInPolicy.Meets(factors, NeedSetting)` against the factor
  kinds stored with the admin session, as before.
- **Admin app:** "Sign out" posts to `/admin/logout` in both layouts. A 401 on a read goes to
  `/admin/login` returning to the current page; a 401 on a write keeps the page and its form as they
  are and shows a banner offering re-entry in a new tab, after which the user saves again.

## Capabilities

### Modified Capabilities

- `admin-api`: the caller, the built-in admin client, the admin session; the separate host's sign-in and
  sign-out become the admin entry and admin sign-out of both layouts.
- `admin-ui`: session handling (Sign out, re-entry on 401).
- `oidc`: the built-in admin client's authorization needs a recent proof.
- `authentication`: a sign-in of a user without a second factor records its proof; the idp sign-out
  clears the admin cookie.

## Impact

- Backend: `internal/oidc/{admin,authorize,oidc}.go`, `internal/web/{admin,adminhost,policy,oidc,pages,web}.go`,
  the layout template, `internal/auth/{recovery,signin}.go`. No migration: the admin session is the
  `grants` row of `idp-admin` it always was, with `expires_at` as the idle end and `max_expires_at` as
  the 8-hour end.
- Frontend: kit `UserMenu`/`TopBar` (`signOutAction` replaces `signOutPost`), admin interceptor and
  re-entry banner.
- Docs: admin app, security, overview, configuration, troubleshooting.
- Operators: an admin app bookmarked at the admin host's `/login` now 404s; `/admin/` still works.
