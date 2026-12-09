## 1. Migration

- [ ] 1.1 `backend/migrations/sqlite/00007_ask_every_time.sql` (goose, `-- +goose Up` only): `ALTER TABLE clients ADD COLUMN ask_every_time INTEGER NOT NULL DEFAULT 0;`, header comment naming the change
- [ ] 1.2 `backend/migrations/postgres/00007_ask_every_time.sql`: `ALTER TABLE clients ADD COLUMN IF NOT EXISTS ask_every_time BOOLEAN NOT NULL DEFAULT FALSE;`
- [ ] 1.3 `backend/migrations/mysql/00007_ask_every_time.sql`: the same with `IF NOT EXISTS`; header comment on re-run safety (one idempotent statement, `backend/migrations/README.md`)
- [ ] 1.4 Store test on all three dialects (`development/dev test`): an existing client reads back `false`; `true` written and read back; MariaDB: applying 00007 twice leaves the schema equal to one run; `go test ./migrations/` (parity of file names)

## 2. Directory and admin API

- [ ] 2.1 `backend/internal/directory/clients.go`: `Client.AskEveryTime bool` (column `ask_every_time`), `ClientInput.AskEveryTime *bool` (nil = false), the update input likewise; `ask_every_time` in the columns written and in the `client.update` audit map; the built-in admin client carries none
- [ ] 2.2 `backend/internal/web/admin_objects.go`: `ask_every_time` in the client answer, accepted on create and patch
- [ ] 2.3 Tests: new client `false`; patch to `true` answers `true` and records `client.update` from false to true; unchanged value records nothing new

## 3. Authorization endpoint

- [ ] 3.1 `backend/internal/oidc/authorize.go`: `asks := c.AskEveryTime || slices.Contains(prompts, "select_account")`; the choice mark `idp_chosen` = `<unix expiry>.<base64url HMAC-SHA-256>` under `kek.Keyring.HMAC("account-chosen", expiry + "\n" + r.canonical)`, valid one hour, verified in constant time, an invalid or expired one treated as absent; `idp_chosen` never in `r.canonical`
- [ ] 3.2 The decision after the unmeetable check (design.md Decision 2): asks without a valid mark → with `prompt=none`: `login_required` when no session for the client or the sign-in would be forced, else `account_selection_required`; forced → `SignIn{Forced: true}` with `r.canonical` + new mark; otherwise `SignIn` with `stepUpURL` + new mark, whether or not a session exists
- [ ] 3.3 With a valid mark: answered as a request that does not ask; the mark appended to every URL the result carries (`stepUpURL`, `r.canonical` for `SecondFactorNeeded`, `Proof`, `Denied`), never to the client's redirect
- [ ] 3.4 `oidc.Service.Asks(ctx, ret string) (bool, error)`: true for `/oauth2/authorize?…` of a known client with `ask_every_time` on or `select_account` in `prompt`, mark or not; wired into `auth.Service` as the hook `Asks` beside `App` (`backend/cmd/idp`, test support)
- [ ] 3.5 `backend/internal/oidc/endpoints.go`: `prompt_values_supported` `none`, `login`, `select_account`
- [ ] 3.6 Tests (oidc): every scenario of the oidc delta; a valid session for the client is not used without a mark; mark of another request, expired, forged, truncated → absent; `idp_chosen` given twice → `invalid_request`; forced return target verifies its mark without `max_age`/`prompt=login`; the code redirect carries no `idp_chosen`; `prompt=select_account login` → forced with mark; `idp-admin` asks only with `select_account`; a client with the switch off and no `select_account` behaves exactly as before (existing tests unchanged)

## 4. Sign-in page

- [ ] 4.1 `backend/internal/auth/remember.go` `DecideResume`: with `explicit` false, a target for which `Asks` is true → `ResumeLogin` (design.md Decision 8); `explicit` true ignores it
- [ ] 4.2 `backend/internal/web/pages.go` `loginForm`/`renderLogin`: for a target that asks, without `prompt=login` and `enrol`, collect the cards: the remembered card (`withCard`) and, when the browser holds a valid session for the target's application (`auth.Service.Session` with the target's app) whose user is not the remembered one, that user's card (avatar or initial, display name, username, link to the return target); with at least one card render the choice view (`view.Choice`), otherwise the sign-in page as today
- [ ] 4.3 `templates/login.html`: the choice view — the theme heading, S3's card forms unchanged, the session card as `<a class="who">` named "Continue as {username}", the dashed `<a class="another">` to `/login?prompt=login&return=…` with a "+" icon hidden from assistive technology and the words "Another account"; no name form, passkey button, "Remember me", sign-up link or sentence
- [ ] 4.4 `static/idp.css`: the session card as the remembered card without ×; the dashed "Another account" card; both colour schemes and the themed accent
- [ ] 4.5 Tests (web): every scenario of the authentication delta, end to end from `/oauth2/authorize`: Continue (resume by a test key's signature → code without a second choice), Continue with a session for Harbor (`/login/mfa` → code), "Another account" without and with "Remember me" (sessions and remembered rows afterwards, the next request's two cards), × (sign-in page), session card only, nothing to offer, step-up after Continue not asked again, enrolment link after Continue keeps the mark, 403 page's sign-out lands on the choice, `GET /login/resume` for a target that asks → `/login?noresume=1`; the chip on the password page after "Another account" leads to `/login?prompt=login&noresume=1`; golden pages for the choice with one card, two cards, and the session card alone
- [ ] 4.6 Themed pages: the choice view renders with a theme's accent, logo and background under the same Content-Security-Policy as `/login`

## 5. Admin app

- [ ] 5.1 `frontend/projects/admin/src/app/admin-api.ts`: `ask_every_time: boolean` on the client type and its inputs
- [ ] 5.2 `fields.ts` / `client-editor.ts`: Protocol's third row "Account choice" with the toggle "Ask every time", same place viewed and edited; saving sends `{"ask_every_time": …}` only when changed
- [ ] 5.3 vitest: the row in view and edit mode; saving the toggle; the "Settings grouped" order

## 6. Docs and changelog

- [ ] 6.1 `docs/users/signing-in.md`: the account choice (when it appears, the cards, Continue, "+ Another account" with and without "Remember me", ×; one person per browser: choosing another account ends the first one's sessions in that browser when the sign-in completes)
- [ ] 6.2 `docs/users/applications.md`: "Ask every time" and `prompt=select_account`; `prompt=none` answers `account_selection_required` or `login_required` for such a client; silent renewal through refresh tokens; `select_account` together with `none` is `invalid_request`
- [ ] 6.3 `docs/users/admin-app.md`: the Protocol row "Ask every time"; `docs/users/caveats-and-faq.md`: "I used another account in Harbor and the wiki showed my card instead of opening" (S2's one person per browser)
- [ ] 6.4 `CHANGELOG.md` Unreleased: Added the account choice (client switch `ask_every_time`, `prompt=select_account`, discovery), Changed: `prompt=select_account` is no longer ignored; Upgrade notes: migration `00007_ask_every_time`, every client starts with the switch off

## 7. Checks

- [ ] 7.1 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [ ] 7.2 `npx openspec validate account-choice --strict`
- [ ] 7.3 Local stack, Firefox and Chromium: a client with "Ask every time", remembered alice: Continue, "+ Another account" without and with "Remember me", ×, step-up after Continue asked once, a second tab with its own request, `prompt=none` from the client answered `account_selection_required`
