## 1. Migrations

- [ ] 1.1 `backend/migrations/sqlite/00005_per_app_sessions.sql` (goose, `-- +goose Up` only): rebuild `sessions` as `sessions_new` with every current column plus `app TEXT NOT NULL DEFAULT 'profile'`, `token_hash` without its own `UNIQUE`, `UNIQUE (token_hash, app)` and `CONSTRAINT sessions_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE`; `INSERT INTO sessions_new SELECT …, COALESCE((SELECT g.client_id FROM grants g WHERE g.session_id = sessions.id ORDER BY g.updated_at DESC, g.id DESC LIMIT 1), 'profile') FROM sessions`; `DROP TABLE sessions`; `ALTER TABLE sessions_new RENAME TO sessions`; recreate `sessions_user` and `sessions_expiry` (design.md Decision 14)
- [ ] 1.2 `backend/migrations/postgres/00005_per_app_sessions.sql`: `ALTER TABLE sessions ADD COLUMN IF NOT EXISTS app TEXT NOT NULL DEFAULT 'profile'`; the same `UPDATE` with `g.client_id::text`; `ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_token_hash_key`; `CREATE UNIQUE INDEX IF NOT EXISTS sessions_browser_app ON sessions (token_hash, app)`
- [ ] 1.3 `backend/migrations/mysql/00005_per_app_sessions.sql`: `ADD COLUMN IF NOT EXISTS app VARCHAR(36) NOT NULL DEFAULT 'profile'`; the `UPDATE` reading only `grants`; `ALTER TABLE sessions DROP INDEX IF EXISTS token_hash`; `CREATE UNIQUE INDEX IF NOT EXISTS sessions_browser_app ON sessions (token_hash, app)`; re-run safe from any statement (`backend/migrations/README.md`)
- [ ] 1.4 Store test, all three dialects (`development/dev test`): a session without grants becomes `profile`; one with grants of wiki and grafana becomes the client of the latest `updated_at`; one whose latest grant is `idp-admin`'s becomes `AdminClientID`; `token_hash` values are kept; two rows with the same `token_hash` and different `app` are accepted, the same pair twice refused
- [ ] 1.5 MariaDB re-run test: apply 00005, apply it again from each statement (as after a failure half way); the schema and rows equal a single clean run
- [ ] 1.6 `go test ./migrations/` (same file names in the three directories)

## 2. Directory

- [ ] 2.1 `directory.Service.ClientRemoved []func(tx *gorm.DB, clientID uuid.UUID) error`, called inside the client deletion's transaction (`clients.go`, the `remove` path for `KindClient`), as `UserInactive` is
- [ ] 2.2 Test: a subscriber sees the id inside the transaction; a failing subscriber rolls the deletion back

## 3. Auth: sessions per application

- [ ] 3.1 `auth/model.go`: `Session.App string` (`column:app`); constant `AppProfile = "profile"`; comment: `app` is `profile` or a client's object id, `directory.AdminClientID` for the admin app
- [ ] 3.2 `auth.Service.App func(ctx, ret string) (string, error)`, set by the web layer (unset: `AppProfile`); `completeLogin` takes the application from it (via the flow's `R`) and: with the browser's session of the same user for that app, updates it in place (`auth_time`, `amr`, `factors`, `proved_at`, `expires_at`, `last_seen_at`, `ip`, `user_agent`); with one of another user, deletes it and creates a new row; otherwise creates one; then issues a new browser token and moves the browser's other sessions to it (`UPDATE … SET token_hash = ? WHERE token_hash = ?`), all in one transaction (design.md Decisions 3, 4)
- [ ] 3.3 Remove `SessionRotated` (auth field, `oidc.New` installation, its tests): grants stay with a session that keeps its id
- [ ] 3.4 `Session(ctx, cookie, app)`; `BrowserHasSession(ctx, cookie) (bool, error)` for clearing the cookie; `Logout(ctx, sessionID)` unchanged (grant revocation is the caller's, task 5.4)
- [ ] 3.5 `auth/stepup.go` `StepUp`: update the session in place (methods and factor kinds added, `auth_time` kept, `proved_at` as today), new browser token as in 3.2; `StepUpFactors` and the passkey challenge keep `assertState{Session: cur.Session.ID}`
- [ ] 3.6 `auth/enrol.go`, `auth/signin.go` `finish`, `auth/signup.go`: every session write goes through 3.2 with the flow's return target; the enrolment link's lock (`carry.X`) is the user of the browser's session for the return target's application
- [ ] 3.7 `Sessions(ctx, userID)` returns `App` with each row; `EndSession` unchanged in effect (grants: task 5.4)
- [ ] 3.8 `auth.New` subscribes to `ClientRemoved`: `DELETE FROM sessions WHERE app = ?`
- [ ] 3.9 `signin.success` detail gains `app` (`profile`, `admin`, or the client's `client_id`, resolved in the recording transaction), also for a step-up
- [ ] 3.10 Tests (auth): sign-in for My profile then for wiki gives two rows under one token; re-sign-in and step-up keep the id and rotate the token, the old token names nothing; another user for the same app replaces only that app's row; idle per row; `endOthers` ends the same browser's other apps; client deletion ends its sessions; the audit detail names the app

## 4. OIDC

- [ ] 4.1 `oidc.Service.Authorize(ctx, q, sessionFor func(app string) (*auth.Session, error))`: identify the client, then ask for the session of `c.ID`; everything after unchanged (requirement, step-up, gate, admin proof)
- [ ] 4.2 `LogoutHint` returns the audience and the `sid`
- [ ] 4.3 `EndSession(ctx, sessionID)`: delete every grant made in the session (offline included) and the session, one transaction; replaces the pair `EndSessionGrants` + `auth.Logout` at every explicit end
- [ ] 4.4 `AdminSignOut`: end the admin grant, then `EndSession(g.SessionID)` (the admin app's session); nothing else
- [ ] 4.5 `CredentialChanged` hook: drop the "admin sessions made from the kept session survive" branch's reliance on My profile (an admin grant survives only when made in the kept session, which is the admin app's own)
- [ ] 4.6 Tests: authorize with only a My profile session → `SignIn` (and `login_required` with `prompt=none`); with the client's session → code; admin client uses only the admin app's session and its proof; refresh after a step-up keeps `sid`; online grant ends when its session idles; My profile sign-out leaves wiki's refresh working; admin sign-out ends only the admin app's session

## 5. Web

- [ ] 5.1 `web/policy.go` `appOf(ctx, ret)`: authorization request of a known client → its object id (`AdminClientID` for `idp-admin`); anything else → `profile`; set `auth.Service.App` from it in `web.New`
- [ ] 5.2 `web.go` `lookup(w, r, app)`; the page middleware computes `app` per route (design.md Decision 5 table): `return` target or flow `R` for the sign-in pages and `/logout`, `profile` for `/`, `/profile/…`, `/api/me/…`; clear the cookie only when `BrowserHasSession` is false; `gate` and `me.go` use `profile`
- [ ] 5.3 `web/oidc.go` `authorize`: pass `sessionFor` bound to the request; the 403 "no access" page links to `/logout?return=<canonical request>`
- [ ] 5.4 `pages.go` `/logout`: GET renders the confirmation for the return target's application ("Sign out of {name}?", "Sign out", "Cancel", no sentence; name: "My profile", the reserved row's display name, or the client's name); POST calls `oidc.EndSession`, clears the admin cookie when the app was the admin app, clears the browser cookie only when nothing remains, redirects to `/login` with the return target; without a session for the app, redirect to `/login?return=…`
- [ ] 5.5 `web/oidc.go` `rpLogout`: name the session (hint: `aud` + `sid`, must equal the browser's session for `aud`; else `client_id`; else none); none held → redirect to the post-logout target without a form; held → "Sign out of {client}?" with Sign out (`EndSession`) and Stay signed in (`EndClientGrants` on that session, redirect to the post-logout URI with `state`, else `/profile/`)
- [ ] 5.6 `adminhost.go` `adminLogout`: `AdminSignOut`, clear the admin cookie, no longer clear `__Host-idp_session`, redirect (303) to `/admin/login`; drop `msgAdminLeft`
- [ ] 5.7 `mfa.go`: step-up of the session for the target's application; none → `/login?return=…`
- [ ] 5.8 `enrol.go`, sign-in pages: the locked name ("alice · Cancel") from the session for the return target's application; the top bar's account menu from that session, its "Sign out" linking `/logout?return=<page's target>`
- [ ] 5.9 `me.go` sessions: entries gain `app` (`profile`, `admin`, or `client_id`), `app_name`, `this_browser` (same `token_hash` as the request); `current` is My profile's of this browser; `DELETE` calls `oidc.EndSession` and clears the cookie only when nothing remains
- [ ] 5.10 `templates/logout.html`: one heading "Sign out of {{.Leaving}}?" for both forms; "Stay signed in" only for RP-initiated logout; "Cancel" otherwise; remove "This ends your session in this browser" and "Also sign out of …"
- [ ] 5.11 Tests (web): every scenario of the authentication, oidc, profile, admin-api and admin-ui deltas, in particular bob's My profile → wiki sign-in page, the 403 page's sign-out of one app, the root page per app, the enrolment link not locked by another app's session, the RP logout matrix (hint held / not held / after a step-up / client_id only / nothing), admin sign-out landing on the sign-in page with My profile intact, golden pages for the new confirmation

## 6. Profile app (Angular)

- [ ] 6.1 `me-api.ts`: `SessionInfo` gains `app`, `app_name`, `this_browser`
- [ ] 6.2 `security.ts`: heading "Sign-ins"; each entry titled by `app_name`, browser and system in words, address and times muted, tag "This browser" (replacing "This session"); "End" as today; after ending the current entry, the next 401 sends the browser to `/login` as today
- [ ] 6.3 vitest spec for 6.2 (three applications in one browser, an entry of another browser)

## 7. Docs and changelog

- [ ] 7.1 `docs/users/signing-in.md`: a sign-in is for one application; bob's morning (design.md Decision 6) in short; sign-out per application; "Remember me" comes later
- [ ] 7.2 `docs/users/admin-app.md`: entering asks a sign-in for the administration even when My profile is open; "Sign out" ends the administration only and shows the sign-in page
- [ ] 7.3 `docs/users/applications.md`: RP-initiated logout ends that application's sign-in (by `sid` or `client_id`), "Stay signed in" keeps it; no single sign-on between applications without "Remember me"
- [ ] 7.4 `docs/users/audit-log.md`: `signin.success` detail `app`; `docs/users/caveats-and-faq.md`: "Why am I asked to sign in again for each application?"
- [ ] 7.5 `docs/admin/security.md`: the session cookie names the browser; sessions per application; what a copied cookie opens
- [ ] 7.6 `CHANGELOG.md` Unreleased: Changed (sign-ins per application; sign-out per application, admin app's sign-out lands on the sign-in page and keeps My profile; RP-initiated logout by `sid`; explicit sign-out revokes the application's offline tokens; credential changes end the browser's other applications; My profile lists sign-ins per application), Upgrade notes (existing sessions are kept, each for the application that last used it; users are asked to sign in once more elsewhere)

## 8. Checks

- [ ] 8.1 `rg 'SessionRotated|EndSessionGrants|msgAdminLeft'` finds nothing outside archived changes and CHANGELOG history
- [ ] 8.2 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [ ] 8.3 Local stack: sign in to My profile, open a client (sign-in page), the admin app (sign-in page), sign out of each in turn and see the others stay
