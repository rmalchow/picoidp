## 0. Order

- [ ] 0.1 `client-consent` is implemented and archived first (the deltas here build on its text)

## 1. Data

- [ ] 1.1 Migration `00004_ask_every_time`, up only: sqlite `INTEGER NOT NULL DEFAULT 0`, postgres and mysql `BOOLEAN NOT NULL DEFAULT false`

## 2. Backend

- [ ] 2.1 Client model and admin API: `ask_every_time` read, create (default false), update
- [ ] 2.2 Authorize: step 4 (design.md Decision 1) for `ask_every_time` or `prompt=select_account`; `prompt=none` → `account_selection_required`; skipped for `idp-admin` and when the chosen mark matches session and request
- [ ] 2.3 `choose-account.html` and `POST /oauth2/choose`: session-bound CSRF token, the request sealed and bound to the session; Continue sets the chosen mark and answers as authorize with the choice answered; "Use a different account" sets `__Host-idp_aside` (Path=/, 1 h) and redirects to `/login`
- [ ] 2.4 The one `prevCookie` read in the web layer: empty while a valid aside cookie holds the request's session cookie, unless "Remember me in this browser" was ticked (then clear the aside cookie)
- [ ] 2.5 The sign-in page shows "Remember me in this browser" only while an aside cookie matches its return target; the flow carries the tick to completion
- [ ] 2.6 The chosen mark `__Host-idp_chosen` (Path=/, 15 min, sealed session id + request digest): set where the web layer sets a session cookie for an authorization return target, and on Continue
- [ ] 2.7 Restore middleware: on a redirect to the client from the three authorization endpoints, on `POST /logout`, and on any request outside `/login…`, `/signup…` and the authorization endpoints, put the aside session's cookie back (or drop it when that session is no longer valid) and clear the aside cookie
- [ ] 2.8 `POST /oauth2/consent` takes the choice as answered
- [ ] 2.9 RP-initiated logout: a verified hint whose `sid` names a valid session of its subject other than the browser's acts on that session
- [ ] 2.10 Discovery: `select_account`
- [ ] 2.11 Tests: every scenario of the deltas, plus an aside cookie for another request ignored, an expired aside cookie, and a restore whose session has ended

## 3. Frontend

- [ ] 3.1 Admin client editor: the "Ask every time" row in Protocol

## 4. Docs and checks

- [ ] 4.1 `docs/users/applications.md`, `docs/users/signing-in.md`, the admin docs on clients, CHANGELOG
- [ ] 4.2 `development/dev test`, `check`, `ui-check`
