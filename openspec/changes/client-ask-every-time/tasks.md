## 0. Order

- [ ] 0.1 `client-consent` is implemented and archived first (the deltas here build on its text)

## 1. Data

- [ ] 1.1 Migration `00004_ask_every_time`, up only: sqlite `INTEGER NOT NULL DEFAULT 0`, postgres and mysql `BOOLEAN NOT NULL DEFAULT false`

## 2. Backend

- [ ] 2.1 Client model and admin API: `ask_every_time` read, create (default false), update
- [ ] 2.2 Authorize: step 4 (design.md Decision 1) for `ask_every_time` or `prompt=select_account`; `prompt=none` → `account_selection_required`; skipped for `idp-admin` and when the chosen mark matches the session's user and the request
- [ ] 2.3 `choose-account.html` and `POST /oauth2/choose`: session-bound CSRF token, the request sealed and bound to the session; Continue sets the chosen mark and answers as authorize with the choice answered; "Use a different account" restores any valid aside session first, then sets `__Host-idp_aside` (Path=/, 1 h, sealed cookie value + request digest) and redirects to `/login`
- [ ] 2.4 Route `checkPassword` through `sessionOf`; `sessionOf` returns empty while a valid aside cookie holds the request's session cookie and the flow's return target is the aside request; any other completion drops the aside cookie
- [ ] 2.5 "Remember me in this browser" on the name, password, passkey and sign-up forms, only while an aside cookie matches the return target; a ticked post drops the aside cookie at once
- [ ] 2.6 The chosen mark `__Host-idp_chosen` (Path=/, 15 min, sealed user id + request digest): set where the web layer sets a session cookie for an authorization return target, on step-up completion (`web/mfa.go`), and on Continue
- [ ] 2.7 Restore: (a) a redirect to the client from the three endpoints; (b) an authorize/consent/choose request for another request digest, before answering; (c) top-level navigations (`Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document`) in `h.page`, the profile gate and the admin gate, outside the sign-in pages, `GET /logout` and the endpoints; never for files or `/api/`; (d) `POST /logout` ends the swapped-in session, then restores. A restored session that is no longer valid is dropped. The left-behind session id goes into `__Host-idp_parked` (sealed, last 8, 8 h)
- [ ] 2.8 `POST /oauth2/consent` takes the choice as answered
- [ ] 2.9 RP-initiated logout: a verified hint whose `sid` is in `__Host-idp_parked` and still valid acts on that session; every other hint as today
- [ ] 2.10 Discovery: `select_account`
- [ ] 2.11 Tests: every scenario of the deltas; per completion path (password, code, new password, second factor, passkey, enrolment TOTP/passkey/skip, sign-up) alice's session survives; a style sheet and an `/api/me` call during the swap do not restore; an expired aside cookie; a restore whose session has ended

## 3. Frontend

- [ ] 3.1 Admin client editor: the "Ask every time" row in Protocol

## 4. Docs and checks

- [ ] 4.1 `docs/users/applications.md`, `docs/users/signing-in.md`, the admin docs on clients, CHANGELOG
- [ ] 4.2 `development/dev test`, `check`, `ui-check`
