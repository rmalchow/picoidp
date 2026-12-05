Paths are under `backend/` unless written out. The web tests run on SQLite, PostgreSQL and MariaDB
(`dbtest.Each`, `development/dev test`).

## 1. Restart in the admin host's flow (design Decisions 1, 2, 3)

- [x] 1.1 `internal/web/adminhost.go` `adminLogin`: when the query has `restart=1`, the flow's `state` is `random32() + ".r"` (const `restartMark = ".r"`); everything else unchanged, `return` included (the restart sends none, so it gets the default `/admin/`; design Decision 3) (cookie named by `state[:8]`, 10 minutes)
- [x] 1.2 `adminCallback`: keep `error` and `iss` checks first (error page); a `state` under 8 characters, a missing cookie, a failing `Open` or a different `state` → if `state` ends in `restartMark`, the error page as today, otherwise `303 /login?restart=1`; no cookie set or cleared, `AdminSignIn` not called; a code refused by `AdminSignIn` stays the error page (Decision 5)
- [x] 1.3 Update the comment above `adminCallback` and the const block comment (restart once, design Decision 2)

## 2. Tests (`internal/web/admin_test.go`)

- [x] 2.1 `TestAdminHost`: the "wrong state (same cookie prefix)" case now expects `303 /login?restart=1` and no admin cookie, and its grant row still has `code_used_at` unset; the same wrong state with `.r` appended expects 400 and no admin cookie
- [x] 2.2 New `TestAdminFlowRestart`, expired flow cookie: alice starts a flow, completes `/oauth2/authorize` with her idp session, then calls the callback without the flow cookie (as after `Max-Age=600`) → `303 /login?restart=1`; following it (`start` with `restart=1`) gives a `state` ending in `.r` and a flow cookie; `authorize` gives a code without a form; the callback with that cookie → admin session, `Location: /admin/`; the first code was never redeemed
- [x] 2.3 Same test, cookies blocked: the same chain sending alice's idp session to the base host but no cookie to the admin host ends at the marked callback with 400 "Signing in to the administration failed." and no `Location`; count the redirects (exactly one restart)
- [x] 2.4 Same test, forged callback (login CSRF): carol starts a flow and gets a code from `/oauth2/authorize` with her idp session; carol's callback URL (her code, her `state`) is requested with alice's cookies only (alice's idp session, no flow cookie) → 303 restart, no `__Host-idp_admin`, carol's grant row has `code_used_at` unset; following the restart with alice's cookies ends in an admin session whose `/api/session` names alice; carol's own callback with her flow cookie still succeeds
- [x] 2.5 Same test: `error=access_denied` with `iss` and no cookie → 400; a wrong `iss` with no cookie → 400; a sealed cookie that `Open` refuses (a value sealed for another purpose) with a matching `state` → 303 restart

## 3. Docs

- [x] 3.1 `docs/admin/security.md`: under the cookie table, one sentence: an admin sign-in that outlives its flow cookie is restarted once automatically and returns to `/admin/`
- [x] 3.2 `docs/admin/troubleshooting.md`: an entry for "Signing in to the administration failed." on the admin host: the base host refused (disabled user, sign-in policy), a response with another issuer (instances behind one proxy configured with different `IDP_BASE_URL`; the issuer never comes from the `Host` header), or the browser keeps no cookies for the admin host

- [x] 3.3 `docs/admin/keys-and-secrets.md`, "In-flight tokens expire harmlessly": admin sign-in flows now restart once by themselves instead of needing "start again"

## 4. Checks

- [x] 4.1 `development/dev test` and `development/dev check` pass; `npx openspec validate admin-flow-restart --strict` is clean. No frontend file changes (the admin app never sees the callback: it is a server redirect before the app loads), so `development/dev ui-check` is not required
