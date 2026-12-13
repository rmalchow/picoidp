Paths are under `backend/internal/` unless written out. "Dn" is design Decision n.

## 1. Validation (D2)

- [x] 1.1 `oidc/authorize.go`: move step 1 of `Authorize` (client by `client_id` through `s.Client`, `redirect_uri` non-empty and exactly in `c.RedirectURIs`) into `func (s *Service) Identify(ctx context.Context, q url.Values) (directory.Client, bool, error)`, `ErrNotFound` → `false, nil`; `Authorize` calls it and keeps its behaviour byte for byte (`Invalid` for `!ok`)

## 2. Band data (D1, D2, D3, D4)

- [x] 2.1 `web/theme.go`: `pageRequest(r, v) string` beside `pageClient`, by the switch of D1 (`builtin` and `/oauth2/logout` → ""; `v.MFA.Return`; `v.Verify.Return`; `/oauth2/authorize` → `"/oauth2/authorize?" + r.URL.RawQuery`; `/login`, `/login/passkey`, `/signup` → `safeReturn(r.FormValue("return"))`; `/signup/verify` → `v.Return`; else ""); with a comment pointing at `pageClient` so the two are kept in step; `pageClient` unchanged
- [x] 2.2 `web/web.go`: `clientBand{Lead, Name, Logo string}`; `view.Client *clientBand` (comment: filled by render); in `render`, after `v.Theme`, `v.Client = h.clientBand(r, v)`
- [x] 2.3 `h.clientBand(r, v) *clientBand` (in `theme.go` or a small new section of `applogo.go`): nil when `h.oidc == nil`, when `pageRequest` gives no request whose path is `/oauth2/authorize` (same parse as `authorizeClient`), when `Identify` is not ok, or when `c.ID == directory.AdminClientID` (D3); on an error other than not-found log `"client band not read"` with the error only (never the return target or its query) and return nil; else `Lead`: "Creating an account for" when `r.URL.Path` starts with `/signup`, else "Signing in to" (D5); `Name: c.Name`, `Logo: *clientLogoURL(c.ID, c.Logo)` or ""

## 3. Markup and style (D5, D6, D7)

- [x] 3.1 `web/templates/layout.html`: the band of D5 as the first child of `<main class="card">`, before the `messages` block; `<p class="client-band">`, the disc `aria-hidden="true"` with `<img src alt="">` or the inline plug SVG of D7 (`focusable="false"`, template comment naming Lucide 1.70.0 `plug`, ISC, and the attributions page); `{{.Lead}}` in `.visually-hidden` with the space outside the span
- [x] 3.2 `web/static/idp.css`: `.card` padding through `--card-pad-y`/`--card-pad-x` (both rules: default and `max-width: 30rem`), visually unchanged for pages without a band; `--color-surface-hover` in `:root` (`#eceef2`) and the dark block (`#232932`); `.client-band`, `.client-logo`, `.client-logo img`, `.client-logo.none`, `.client-logo.none svg`, `.client-name`, `.visually-hidden` as D6 and D5 give them; no accent token, no `overflow: hidden` on `.card`; a comment naming this change

## 4. Attributions (D7)

- [x] 4.1 `web/static/lucide-ISC.txt`: the ISC part of `frontend/node_modules/lucide/LICENSE` (Lucide 1.70.0) verbatim; embed it in `web/web.go` as the OFL text is
- [x] 4.2 `web/attributions.go`, `web/templates/attributions.html`: the "UI icons" section says the sign-in pages draw Lucide's `plug` and carries the ISC text in a `<details>` like the font's, instead of "its text is in the web apps' package lists below"; the GitHub mark sentence unchanged

## 4a. Admin theme preview (D10)

- [x] 4a.1 `frontend/projects/admin/src/app/theme-preview.ts`: optional input `band: { name: string; logo: string | null } | null` (default null); when set, the first child of `.card` is the band: `<idp-app-logo [src]="band.logo">` (kit, `--app-logo-size` scaled as the preview scales the page's 2rem) with the light tokens set locally (`--color-surface-hover: #eceef2; --color-text-muted: #525b68; --color-border: #dde1e7`), then the name in weight 600, ellipsised on one line; flush with the preview card's top and sides (negative margins equal to its padding), 1px `#dde1e7` line below, left-aligned; nothing focusable; update the component comment
- [x] 4a.2 `theme-editor.ts`: pass `[band]` = `{ name: client.display_name, logo: client.logo_url ?? null }` when `client()` is set, else null

## 5. Docs

- [x] 5.1 `docs/users/signing-in.md`, section "Signing in": a short paragraph on the band (the application's logo and name at the top of the card when an application sent you; on the second step, the email confirmation and sign-up too; not when signing in to My profile or the admin app; a check that you are signing in where you meant to)
- [x] 5.2 `docs/users/applications.md`, section "Logo": the logo is also shown at the top of the sign-in pages when the client sends a user there (replace "It is **not** shown on the sign-in page …"; keep the pointer to the theme's own logo, which is the operator's header logo); section "The built-in admin client": its sign-in shows no band
- [x] 5.3 `docs/users/theming.md`, "Which pages get a client's theme": one sentence that the application band at the top of the card is not part of the theme and is shown only for a valid request of a registered client; where the preview is described: a client's preview shows the band with its logo and name, the default's does not

## 6. Tests (deferred to the round's final combined checks)

- [x] 6.1 `oidc`: `Identify` ok for a registered pair, not ok for an unknown client, a missing and a foreign `redirect_uri`; the admin client when configured; existing `Authorize` tests unchanged and passing — deferred to the round's final combined checks (2026-12-05): not written in this step — done in the final combined checks (2026-12-05)
- [x] 6.2 `web`: one test per scenario of the `authentication` *Client band* requirement: band with built-in logo, uploaded logo URL with `?v=`, generic icon; none for plain `/login`, `return=/profile/`, unknown client, foreign redirect URI (theme still the client's), `/password/forgot?return=…`, email verification link, sign-out confirmation, `idp-admin` with `IDP_ADMIN_URL`, error page; present on `/login/mfa` (pending and step-up), `/login/email`, `/signup`, `/signup/verify`, the `/oauth2/authorize` denied page; disappears after the redirect URI is removed; hidden words "Creating an account for" on `/signup` and `/signup/verify`, "Signing in to" elsewhere; a lookup error logs without the return target and serves the page; name escaped; CSP header equal with and without band — deferred to the round's final combined checks (2026-12-05): not written in this step — done in the final combined checks (2026-12-05)
- [x] 6.3 `web/golden_test.go`: golden views `login-client` (built-in logo) and `login-client-nologo` (generic icon); the existing golden files unchanged byte for byte except where the padding refactor would show (it must not: no class or markup change without a band) — deferred to the round's final combined checks (2026-12-05): not written in this step — done in the final combined checks (2026-12-05)
- [x] 6.4 Attributions page test: the Lucide ISC text is present with and without the apps built — deferred to the round's final combined checks (2026-12-05): not written in this step — done in the final combined checks (2026-12-05) (handler-level: the embedded build cannot be switched off in a test)
- [x] 6.4a `theme-preview.spec.ts` / `theme-editor.spec.ts`: band with logo and name in a client's preview, generic disc without logo, none in the default's preview — done in the final combined checks (2026-12-05)
- [x] 6.5 `development/dev test`, `development/dev ui-check`, `development/dev check` — deferred to the round's final combined checks (2026-12-05) — done in the final combined checks (2026-12-05)

## 7. Hand-check

- [x] 7.1 Owner's browser hand-check against `/home/rm/Desktop/signin-client-chip.html` (variant "Left"): a client with a built-in logo, one with an uploaded logo, one without (generic disc colour next to the mock's), a long name; light and dark scheme; a narrow window (band flush with the top and sides, divider edge to edge, disc aligned with the fields); a client theme with accent and background; the second-factor, email-verification and sign-up pages; an error line under the band; a notice page; plain `/login` and the admin sign-in without band; a screen reader's reading of the band ("Signing in to …", and "Creating an account for …" on `/signup`); a client's theme preview with the band and the default's without — deferred: archived before this check (2026-12-05) — auto-checked 2026-12-12 (headless Chromium, Playwright). Checked against the authentication spec "Client band", not by pixels against the mock. Screen-reader reading taken from the DOM (visually hidden lead text, `alt=""`). "Flush" means flush with the card, which keeps its own margin on a phone
