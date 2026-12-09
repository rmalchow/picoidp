## 1. Migration

- [x] 1.1 `backend/migrations/sqlite/00007_ask_every_time.sql` (goose, `-- +goose Up` only): `ALTER TABLE clients ADD COLUMN ask_every_time INTEGER NOT NULL DEFAULT 0;`, header comment naming the change
- [x] 1.2 `backend/migrations/postgres/00007_ask_every_time.sql`: `ALTER TABLE clients ADD COLUMN IF NOT EXISTS ask_every_time BOOLEAN NOT NULL DEFAULT FALSE;`
- [x] 1.3 `backend/migrations/mysql/00007_ask_every_time.sql`: the same with `IF NOT EXISTS`; header comment on re-run safety (one idempotent statement, `backend/migrations/README.md`)
- [x] 1.4 Store test on all three dialects (`development/dev test`): an existing client reads back `false`; `true` written and read back; MariaDB: applying 00007 twice leaves the schema equal to one run; `go test ./migrations/` (parity of file names)

## 2. Directory and admin API

- [x] 2.1 `backend/internal/directory/clients.go`: `Client.AskEveryTime bool` (column `ask_every_time`), `ClientInput.AskEveryTime *bool` (nil = false), the update input likewise; `ask_every_time` in the columns written and in the `client.update` audit map; the built-in admin client carries none
- [x] 2.2 `backend/internal/directory/objects.go`: the client row struct (`AskEveryTime bool` with `gorm:"column:ask_every_time"`, beside `SendGroups` ~l.100), its mapping to and from `Client` (~l.182 and ~l.361), and `k.ask_every_time` in the selected column list (~l.249)
- [x] 2.3 `backend/internal/web/admin_objects.go`: `ask_every_time` in the client answer, accepted on create and patch; `backend/internal/web/admin.go` (~l.392, the object row's client fields): `o["ask_every_time"]` beside `send_groups`
- [x] 2.4 Tests: new client `false`; patch to `true` answers `true` and records `client.update` from false to true; an unchanged value records nothing new; `GET /api/objects/{id}` and the client answers carry the field (the object listing and search rows carry no client settings, by design: not this field either)

## 3. Choice mark and authorization endpoint

- [x] 3.1 `backend/internal/kek/kek.go`: purpose constant `AccountChosen = "idp/account-chosen"` beside `RememberContinue`/`RememberForget`
- [x] 3.2 `backend/internal/oidc`: `ChoiceMark(userID, canonical, expiry)` and its check: `<unix expiry>.<base64url HMAC-SHA-256>` under `kek.AccountChosen` over expiry, user id and canonical request; valid one hour; constant-time comparison; an invalid, expired or other-user mark is absent. A helper that adds a mark to a return target, replacing any `idp_chosen` it carries (for the web layer, task 4)
- [x] 3.3 `backend/internal/oidc/authorize.go`: `asks := c.AskEveryTime || slices.Contains(prompts, "select_account")`; `idp_chosen` never in `r.canonical`; a request that asks is refused `invalid_request` "request too long" when `stepUpURL` plus `&idp_chosen=` plus a mark's length exceeds 2048 (`maxReturn`)
- [x] 3.4 The decision after the unmeetable check (design.md Decision 2): asks without a mark valid for the session's user → with `prompt=none`: `login_required` when no session for the client or the sign-in would be forced, else `account_selection_required`; forced → `SignIn{Forced: true}` with `r.canonical`; otherwise `SignIn` with `stepUpURL`, whether or not a session exists. `Authorize` never makes a mark
- [x] 3.5 With a valid mark: answered as a request that does not ask; the mark appended to every URL the result carries (`stepUpURL`, `r.canonical` for `SecondFactorNeeded`, `Proof`, `Denied`), never to the client's redirect
- [x] 3.6 `oidc.Service.Asks(ctx, ret string) (bool, error)`: true for `/oauth2/authorize?…` of a known client with `ask_every_time` on or `select_account` in `prompt`, mark or not
- [x] 3.7 `backend/internal/oidc/endpoints.go`: `prompt_values_supported` `none`, `login`, `select_account`
- [x] 3.8 Tests (oidc): every scenario of the oidc delta; no response of `Authorize` carries `idp_chosen` (with and without cookies, with a session, with a remembered cookie); a valid session for the client is not used without a mark; a mark for another user, of another request, expired, forged, truncated → absent; `idp_chosen` given twice → `invalid_request`; the length bound at 2048 exactly and one byte over; the forced return target verifies its mark without `max_age`/`prompt=login`; the code redirect carries no `idp_chosen`; `prompt=select_account login` → forced; `idp-admin` asks only with `select_account`; a client with the switch off and no `select_account` behaves exactly as before (existing tests unchanged)

## 4. Sign-in page and the answers

- [x] 4.1 `backend/internal/auth/remember.go` `DecideResume`: in the `!explicit` block, **before** the `cur.User.ID == v.User.ID → ResumeStepUp` check, a target for which `Asks` is true → `ResumeLogin` (design.md Decision 8); `explicit` true ignores it. `auth.Service.Asks` hook beside `App`, wired in `backend/internal/web/web.go` where `d.Auth.App = h.appOf` is set (~l.191), backed by the oidc service; test support likewise
- [x] 4.2 `backend/internal/web/resume.go` `continueAs`: after the token check and before `StartResume`, when the target asks, replace the target by the target with a mark for the remembered user; every outcome (resume page, step-up, password flow, forced page) uses that target
- [x] 4.3 `POST /login/choose` (route in `web.go`, handler beside `continueAs`): cross-origin check and the browser-token form token (as `/logout`); the browser's valid session for the target's application → redirect to the target with a mark for its user; none → `/login?noresume=1&return=…`, no mark; a target that does not ask → the target unchanged
- [x] 4.4 Sign-in and enrolment completion: `continueFlow` (`web/pages.go`), the completions of the enrolment step and of enrolment links (`web/enrol.go`), the passkey sign-in: when the return target asks, redirect to it with a mark for the user signed in, replacing any
- [x] 4.5 `backend/internal/web/pages.go` `loginForm`/`renderLogin`: for a target that asks, without `prompt=login` and `enrol`, collect the cards: the remembered card (`withCard`) and, when the browser holds a valid session for the target's application whose user is not the remembered one, that user's card with the browser-token form token; with at least one card render the choice view (`view.Choice`), otherwise the sign-in page as today. `another=1` with `prompt=login` and a target that asks: the "Back" chip to `/login?noresume=1&return=…`
- [x] 4.6 Flow: `another=1` posted with the name kept in the flow beside `prompt=login` (`applyChoice`, `carried()`, `FlowFlags`), so that the links back (`backToLogin`, the chips of `login-password.html`, `code.html`, `password-new.html`, `mfa.html`) carry `prompt=login&another=1&noresume=1`
- [x] 4.7 `templates/login.html`: the choice view — the theme heading without the theme's message, S3's card forms, the session card as a form posting to `/login/choose` (`return`, `csrf`) with a `.who` button named "Continue as {username}", the dashed `<a class="another">` to `/login?prompt=login&another=1&return=…` with a "+" icon hidden from assistive technology and the words "Another account"; no name form, passkey button, "Remember me", sign-up link or sentence. The name page with `another=1`: the nameless chip "Back" at the top of the card
- [x] 4.8 `static/idp.css`: the session card as the remembered card without ×; the dashed "Another account" card; both colour schemes and the themed accent
- [x] 4.9 Tests (web): every scenario of the authentication and theming deltas, end to end from `/oauth2/authorize`: Continue (the resume's target carries a mark for alice; resume by a test key's signature → code without a second choice), Continue with a session for Harbor (`/login/mfa` → code), Continue to the password page then the chip and another user's sign-in (mark replaced by deploy-bot's), session card (mark for bob → code), session card without token (403, no mark) and after its session ended (`/login?noresume=1`), "Another account" (Back chip; flow chips keep `another=1`) without and with "Remember me" (sessions and remembered rows afterwards, the next request's two cards), × (sign-in page; the sign-in made there carries a mark), nothing to offer, forced page without chip, step-up after Continue not asked again, enrolment link after Continue keeps the mark, 403 page's sign-out lands on the choice, `GET /login/resume` for a target that asks with the remembered user's own session → `/login?noresume=1`; golden pages for the choice with one card, two cards, the session card alone, and the "Another account" name page
- [x] 4.10 Themed pages: the choice view renders with a theme's accent, logo and background under the same Content-Security-Policy as `/login`, without the theme's message

## 5. Admin app

- [x] 5.1 `frontend/projects/admin/src/app/admin-api.ts`: `ask_every_time: boolean` on the client type and its inputs
- [x] 5.2 `fields.ts` / `client-editor.ts`: Protocol's third row "Account choice" with the toggle "Ask every time", same place viewed and edited; saving sends `{"ask_every_time": …}` only when changed
- [x] 5.3 vitest: the row in view and edit mode; saving the toggle; the "Settings grouped" order

## 6. Docs and changelog

- [x] 6.1 `docs/users/signing-in.md`: the account choice (when it appears, the cards, Continue, the session card, "+ Another account" and its "Back", with and without "Remember me", ×; one person per browser: choosing another account ends the first one's sessions in that browser when the sign-in completes; the choice guards against mistakes, "Sign out" and × against other people)
- [x] 6.2 `docs/users/applications.md`: "Ask every time" and `prompt=select_account`; `prompt=none` answers `account_selection_required` or `login_required` for such a client; silent renewal through refresh tokens; `select_account` together with `none` is `invalid_request`; very long requests refused as "request too long"
- [x] 6.3 `docs/users/admin-app.md`: the Protocol row "Ask every time"; `docs/users/caveats-and-faq.md`: "I used another account in Harbor and the wiki showed my card instead of opening" (S2's one person per browser)
- [x] 6.4 Upgrade notes: `docs/admin/operations.md` (the upgrade table's row for migration `00007_ask_every_time`, and the "Upgrade notes" entry: every client starts with the switch off; clients sending `prompt=select_account` start getting the account choice) and `deployment/README.md` (the same note)
- [x] 6.5 `CHANGELOG.md` Unreleased: Added the account choice (client switch `ask_every_time`, `prompt=select_account`, discovery); Changed: `prompt=select_account` is no longer ignored; Upgrade notes: migration `00007_ask_every_time`, every client starts with the switch off

## 7. Checks

- [x] 7.1 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [x] 7.2 `npx openspec validate account-choice --strict`
- [ ] 7.3 Local stack, Firefox and Chromium: a client with "Ask every time", remembered alice: Continue, the session card, "+ Another account" and "Back", with and without "Remember me", ×, step-up after Continue asked once, a second tab with its own request, `prompt=none` from the client answered `account_selection_required`; `curl` of the client's authorization request shows no `idp_chosen` in any `Location`
