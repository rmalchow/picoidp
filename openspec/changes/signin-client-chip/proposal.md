## Why

When an application sends someone to PicoIDP to sign in, the sign-in page does not say **which**
application that is. The browser arrives at a URL like

```
https://www.idp.acmealias.org/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb&…
```

and the page shows the operator's header logo, the heading `Sign in to ACME` (the theme's heading, the
same for every application unless a client theme overrides it) and the form. A user who clicked
"Sign in with ACME" in Jellyfin, a wiki and a CRM on the same morning sees three identical pages. Two
problems follow:

- **Orientation.** On the second-factor step or the "Confirm your address" step, nothing reminds the
  user what all this is for.
- **Trust.** A sign-in page that names its destination lets a user notice when it names the wrong one
  ("I clicked the wiki, why does it say Payroll?").

Some vocabulary used throughout this change:

- A **client** is an application registered in PicoIDP (Administration › a client object): it has a
  *client id* (the `slug`, e.g. `jellyfin`), a *display name* (e.g. `Jellyfin`), a list of *redirect
  URIs* the idp may send codes to, and optionally a *client logo*.
- An **authorization request** is the browser visiting `GET /oauth2/authorize?client_id=…&redirect_uri=…`.
  When the user must sign in, the idp sends the browser to `/login` with that request (in a canonical,
  shortened form) as the **return target**, the `return` parameter: the path the browser goes back to
  after signing in.
- The **sign-in flow** is every page between that redirect and the return: `/login`, the
  second-factor step `/login/mfa`, the email-verification gate `/login/email`, self sign-up `/signup`
  and the pages its emailed link opens.
- A **client logo** is either one of the ~250 built-in application marks on a white disc (served at
  `GET /static/app-logos/{name}.svg`) or an image an administrator uploaded (served at
  `GET /client-logos/{client object id}?v=…`). It is shown today in My apps and next to the client's
  name throughout the admin app (the *chip*, `frontend/projects/admin/src/app/chip.ts`), never on the
  sign-in pages.
- The **theme** (`openspec/specs/theming`) is the operator's look of the sign-in pages: wordmark,
  header logo, heading, message, accent colour, background. A client may have its own theme. The
  theme's header logo is the **operator's** logo (ACME's), not the application's.

## What Changes

- A **client band** at the top of the sign-in card on every page of a sign-in flow that belongs to an
  authorization request: the client's logo in a 2rem round disc (or the generic application icon, a
  plug on a muted disc, when the client has none) and the client's display name in semibold, cut with
  an ellipsis when too long. Flush with the card's top edge and sides, white (the card's own surface),
  a 1px divider below, left-aligned with the card's content. To a screen reader it reads
  "Signing in to Jellyfin", and "Creating an account for Jellyfin" on the sign-up pages. Not a link;
  no other text.
- The band is shown **only** when the request is one the authorization endpoint itself would accept
  as identifying a client: a known `client_id` and a `redirect_uri` registered for it. A plain
  `/login`, `/login?return=/profile/`, a made-up or unknown `client_id`, or a registered client with a
  foreign `redirect_uri` get no band. The built-in admin client (`idp-admin`, used when the admin app
  has its own host) gets no band either.
- The band is **not** part of the theme: the theme's header logo, heading and accent stay as they are;
  the band uses only neutral colours.
- The admin app's **theme preview** of a client (the client's Theming section) shows the band with that
  client's logo and name; the instance default theme's preview (Settings › Theming) does not.
- The sign-in pages gain the kit's generic application icon (Lucide's `plug`, inline SVG). Because
  that puts a Lucide icon into the server-rendered pages, which a binary built without the Angular
  apps also carries, the attributions page carries Lucide's ISC licence text itself instead of pointing
  to the apps' package lists.
- User docs: `docs/users/signing-in.md` describes the band; `docs/users/applications.md` no longer
  says the logo is not shown on the sign-in page; `docs/users/theming.md` says the band is not themed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: a new requirement, *Client band*, for the sign-in flow's pages.
- `platform`: *Attributions page* carries the UI icons' licence text.
- `admin-ui`: *Theme preview* shows the band in a client's preview.

## Impact

- `backend/internal/oidc/authorize.go`: step 1 of `Authorize` (client and redirect URI) becomes its own
  exported method, reused by the pages.
- `backend/internal/web/`: `theme.go` (which request a page belongs to), `web.go` (`view`, `render`),
  `templates/layout.html`, `static/idp.css`, `templates/attributions.html`, `attributions.go`.
- `frontend/projects/admin/src/app/theme-preview.ts`, `theme-editor.ts`: the band in a client's preview.
- No new endpoint, table, setting or dependency. One extra indexed client lookup per rendered page of a
  sign-in flow that names a client.
- The Content-Security-Policy of the pages is unchanged (`img-src 'self'` already covers both logo URLs).
