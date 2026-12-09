## 0. Order

- [ ] 0.1 `client-consent` is implemented and archived first (the deltas here build on its text)

## 1. Data

- [ ] 1.1 Migration `00004_ask_every_time` (sqlite, postgres, mysql): `clients.ask_every_time` NOT NULL DEFAULT 0; down migration

## 2. Backend

- [ ] 2.1 Client model and admin API: `ask_every_time` read, create (default false), update
- [ ] 2.2 Authorize: step 4 (design.md Decision 1), with `prompt=select_account`, `prompt=none` → `account_selection_required`, skipped for `idp-admin` and for a session authenticated less than 30 s ago
- [ ] 2.3 `choose-account.html` and `POST /oauth2/choose`: Continue runs the authorize path from step 5; "Use a different account" starts a detached flow (`D`, not locked to the session's user)
- [ ] 2.4 Flow completion with `D`: create the session without ending the carried one and without setting its cookie; one-time ticket cookie `__Host-idp_choose` (60 s, bound to the request digest)
- [ ] 2.5 `GET /oauth2/authorize` honours a matching ticket: uses its session, skips step 4, clears the cookie
- [ ] 2.6 Discovery: `select_account`
- [ ] 2.7 Tests: every scenario of the delta, plus a ticket replayed after use, a ticket for another request, and a ticket after 60 s, all ignored

## 3. Frontend

- [ ] 3.1 Admin client editor: the "Ask every time" row in Protocol

## 4. Docs and checks

- [ ] 4.1 `docs/users/applications.md`, the admin docs on clients, CHANGELOG
- [ ] 4.2 `development/dev test`, `check`, `ui-check`
