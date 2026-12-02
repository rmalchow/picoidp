## 1. Schema and dependency

- [x] 1.1 `backend/migrations/{postgres,mysql,sqlite}/00003_login.sql`: `users.password_hash` (nullable), tables `sessions` and `password_resets` with keys, cascading foreign keys and indexes as in design.md Decision 1, types per dialect from `backend/migrations/README.md`
- [x] 1.2 Add `golang.org/x/crypto` (for `argon2`) to `backend/go.mod`

## 2. Configuration

- [x] 2.1 `internal/config`: `IDP_PASSWORD_PEPPER` (required), `IDP_PASSWORD_PEPPER_PREVIOUS`, `IDP_SESSION_IDLE_TIMEOUT` (8h), `IDP_SESSION_MAX_AGE` (168h), `IDP_TRUSTED_PROXIES`, `IDP_SMTP_URL` (required, parsed by `mail.ParseURL`), `IDP_MAIL_FROM` (default `noreply@` + `Hostname()` of `IDP_PUBLIC_URL`, no port), with the rules of Decision 12; messages never quote the pepper or the SMTP URL
- [x] 2.2 Config tests: missing pepper; short pepper (value not in the message); `smtp://u:s3cret@h?tls=none` refused without `s3cret` in the message; defaults applied
- [x] 2.3 `cmd/idp/main_test.go`: pass the new required settings

## 3. Mail

- [x] 3.1 `internal/mail`: `ParseURL` (`smtp`/`smtps`, `tls=none` only without credentials), `Mailer` with `Send` (synchronous), `Go` (tracked background job, `WaitGroup`) and `Wait`, `net/smtp` with STARTTLS required unless `tls=none`, timeouts; failures logged without link or token
- [x] 3.2 Templates `reset.txt` and `set-password.txt` (`subject` and `body` blocks) and message building (headers, quoted-printable body, link from `IDP_PUBLIC_URL`, `Message-ID` domain without port)
- [x] 3.3 Unit tests: `ParseURL` accepts the three valid forms of Decision 10 and refuses plain text with credentials; a built reset message has the headers and the link

## 4. Authentication core

- [x] 4.1 `internal/directory/service.go`: exported `Record(tx, actor, action, target, kind, detail)` wrapping `record` with the actor check; `EndSessions` hook called in `UpdateUser`'s transaction when the user is inactive before or after the update (design Decision 3)
- [x] 4.2 `internal/auth/password.go`: `Hasher` (peppered Argon2id, PHC with `pid`, previous pepper, `needsRehash`, dummy hash, semaphore acquired with `select` on `ctx.Done()`), unknown pepper verified against the dummy hash, `CheckNew` (12–1024 code points); unit test: hash/verify round trip, wrong password, rehash needed after pepper rotation, unknown pepper fails, short password refused
- [x] 4.3 `internal/auth/throttle.go`: `Attempt` (counts at admission) and `Succeeded`, account key = typed name (`db.Key`), address counters with `Unmap` and IPv6 /64, `delay(n)` and caps of Decision 7, sweep 15 min after the delay ends; unit test with a fixed clock: five failures free, sixth within 1 s refused, allowed after the delay, a second attempt admitted at the same instant after the delay refused, success clears the account counter only
- [x] 4.4 `internal/auth/model.go` and `service.go`: `credential`, `Session`, `passwordReset`; `Login` (lookup, throttle, verify with equal timing, conditional rehash audited), `completeLogin` (hash re-read and unchanged, new session, old one deleted; user agent `ToValidUTF8` cut to 255 runes, address without zone), `Session` lookup (idle, max age, inactive user → delete; `last_seen_at` at most once a minute), `Logout`, `Sessions`, `EndSession` (scoped to the user), `ChangePassword` (current password through the throttle, other sessions and the pending reset row deleted, audited); `auth.New` sets `directory`'s `EndSessions` hook
- [x] 4.5 `internal/auth/resets.go`: `RequestReset` (whole job in `mailer.Go`; unknown/inactive → nothing), the shared send step (per-minute check, duplicate key = recent) used by `RequestReset`, `SendReset` and `SendSetPassword`, `ValidResetToken`, `ResetPassword` (active user only, consume by delete with `RowsAffected == 1`, set hash, end all sessions, audit `via: reset`)
- [x] 4.6 `internal/auth/purge.go`: `PurgeExpired` (expired/idle sessions, sessions of inactive users, expired resets) and `RunPurge(ctx, interval)`
- [x] 4.7 Store tests through `dbtest.Each`: sign-in creates a session found by its cookie and the stored hash is not the cookie; wrong password and disabled user fail alike; idle session not found and deleted; password change ends the other sessions and records `user.password.set`; reset token works once, a second request replaces the first, sessions end; disabling and re-enabling a user ends their session; sign-in with a hash made under the previous pepper succeeds, leaves a hash naming the current pepper and a `via: rehash` event; `SendSetPassword` with a recording mailer and a log buffer: the mail carries a `/password/reset` link, the log does not contain the token; purge removes an expired session

## 5. Pages

- [x] 5.1 `internal/server.New(sqlDB, log, mount ...func(*http.ServeMux))`
- [x] 5.2 `internal/web`: `clientip.go` (Decision 8, rightmost fallback, `Unmap`, one-time warning when `IDP_TRUSTED_PROXIES` is empty), `returnto.go` (Decision 6: no backslash or dot segment raw or decoded; `Location` written directly, no `http.Redirect`), `csrf.go` (session-bound token on `/logout` and `/account/*` only); unit tests: the table rows of Decisions 6 (including `/./\evil.example`) and 8, token mismatch refused
- [x] 5.3 `internal/web/web.go`: `Mount`, the middleware (page headers of Decision 5, session lookup into the context, `http.CrossOriginProtection`), templates parsed at start, `/static/idp.css`
- [x] 5.4 Templates `layout`, `login`, `logout`, `forgot`, `reset`, `account`, `notice` and the stylesheet
- [x] 5.5 Handlers: `GET /{$}`, `/login`, `/logout`, `/password/forgot`, `/password/reset`, `/account`, `/account/password`, `/account/sessions/end` as in Decision 5 (401 on failed sign-in, 429 with `Retry-After` when throttled, 403 on missing CSRF token)
- [x] 5.6 Handler test through `dbtest.Each` with a recording mailer: `GET /` → `/login`; sign-in sets the cookie and redirects to the return target; `return=//evil.example/` → `/account`; cross-site `POST /login` → 403; `POST /account/password` without token → 403; `POST /login` carrying a session but no token → accepted (rotates); `POST /password/forgot` answers the same page for a known and an unknown name; page responses carry the headers of Decision 5

## 6. Wiring, dev stack, docs

- [ ] 6.1 `cmd/idp/main.go`: mailer, hasher, `auth.New`, `SendSetPassword` after a bootstrap that created the administrator (failure logged, not fatal), `auth.RunPurge(ctx, time.Hour)` alongside the directory purge, `web.Mount` on the server, `mailer.Wait()` after shutdown; log the mail server without credentials
- [ ] 6.2 `development/docker-compose.yml`: `mailpit` service (ports 8390/8392, route `mail.${BASE_DOMAIN}`), idp settings (`IDP_PASSWORD_PEPPER`, `IDP_SMTP_URL: smtp://mailpit:1025?tls=none`, `IDP_TRUSTED_PROXIES`), `depends_on` mailpit
- [ ] 6.3 `development/.env.example` `IDP_PASSWORD_PEPPER=`; `development/dev` fills an empty pepper once with random bytes; `dev status` prints the mail URL
- [ ] 6.4 `docs/development.md` (mailpit, hosts, signing in as the bootstrap admin), `deployment/README.md` and `deployment/docker-compose.example.yml` (the seven settings, back up the pepper; `IDP_TRUSTED_PROXIES: 172.16.0.0/12` set in the example and marked required behind a proxy)

## 7. Verification

- [ ] 7.1 `development/dev check`, `development/dev test` and `npx openspec validate login --strict` pass
