Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Schema (design Decisions 3, 5; Migration Plan)

- [x] 1.1 `migrations/{sqlite,postgres,mysql}/00019_sign_in_statistics.sql`: `audit_events.target_id` and `target_kind` nullable (SQLite: rebuild with the three indexes, after the pattern of `00011_flat_memberships.sql`); `audit_events.client_addr` nullable (`VARCHAR(50)` on MariaDB, `IF NOT EXISTS`); table `event_counts (hour, metric, action, count)` with primary key `(hour, metric, action)` (`CREATE TABLE IF NOT EXISTS` on MariaDB, re-runnable like 00018); header comment naming this change; the parity check of `scripts/check.sh` passes
- [x] 1.2 Migration test: existing audit rows keep their target and get a NULL `client_addr`; an event with NULL target can be inserted on all three dialects

## 2. Client address (Decisions 1, 13)

- [x] 2.1 New `internal/clientaddr`: `Mode` (`full`, `truncated`, `none`), `ParseMode`, `Format` (IPv4-mapped unmapped, zone dropped; /24 and /48 prefixes as `203.0.113.0/24`, `2001:db8:1::/48`), `With`/`From`; table test with the forms of design Decision 1
- [x] 2.2 `internal/config/config.go`: `IDP_AUDIT_CLIENT_ADDRESS` (default `full`), invalid value is a configuration error naming the variable; `config_test.go`
- [x] 2.3 `internal/web`: export the resolver (`Pages.ClientAddr`, a method value of `clientIP.of`)
- [x] 2.4 `internal/server/server.go`: `New` takes the resolver and the mode; middleware between `requestID` and `accessLog` puts the recorded form into the context; `accessLog` adds `client` when non-empty; `server_test.go` (full, truncated, none: attribute absent)
- [x] 2.5 `cmd/idp/main.go`: pass both to `server.New`; `starting` line gains `audit_client_address`

## 3. Audit trail (Decisions 2, 3, 8)

- [x] 3.1 `internal/directory/model.go`: `AuditEvent.TargetID *uuid.UUID`, `TargetKind *string`, `ClientAddr *string`; `Anonymous` actor (`actor_id` NULL, name `anonymous`); `service.go` `record`: NULL target for `uuid.Nil`, `client_addr` from `clientaddr.From(tx.Statement.Context)`; adjust readers (`browse.go` `Audit`, `users.go`)
- [x] 3.2 Store tests: event recorded with a request context carries the address; system event carries none; target-less anonymous event stored and listed in the whole trail, not in any object's

## 4. Statistics store (Decisions 5, 6)

- [x] 4.1 New `internal/stats`: fixed metric/action list; `Counter.Add` (hour at the event, always `UTC().Truncate(time.Hour)`); `Flush` (one transaction, keys sorted by hour, metric, action, `clause.OnConflict` adding `count`), failed flush keeps and merges pending counts and logs `statistics not stored`; `Run(ctx, interval)` flushing every interval; `Purge(ctx, before)`; `Read(ctx, from, to, bucket)` summing hourly rows into zero-filled series in Go
- [x] 4.2 Store tests (all three dialects): two counters on one database add up, also flushing concurrently with overlapping keys; same hour across two flushes adds, also with the process time zone set to `Europe/Berlin`; failed flush retried; purge deletes before the cut-off only; hourly and daily bucketing, UTC day boundaries, zero fill
- [x] 4.3 `cmd/idp/main.go`: create the counter, run its loop with the purges, hand it to `auth`; the purges' defer stops and waits for the loop, then calls `counter.Flush(<fresh 5-second context>)`, so the final flush runs after `server.Run` has returned (requests drained), after the last periodic flush, and before the pool closes (design Decision 5)

## 5. Recording and counting in `internal/auth` (Decisions 2, 4, 5, 6)

- [x] 5.1 `throttle.go`: `counter.reported`; `Attempt` returns `(retryAfter, first, byAccount)`: `first` when any refusing key was unreported, every refusing key then marked; admitting clears the flag; `throttle_test.go` for both tables of design Decision 4
- [x] 5.2 `s.admit(ctx, step, acct, addr, client, subject)` wrapping all eight `Throttle.Attempt` call sites: counts `step/throttled`, records `signin.throttled` with `by` on `first` (subject looked up only then); rejections before `Attempt` (empty email code, `ErrPendingInvalid`, unusable sign-up link) record and count nothing
- [x] 5.3 `service.go`: `Login` counts and records `signin.failure` with the reasons `unknown`, `password`, `inactive`, `awaiting_approval` (one row for known and unknown names alike), counts `password/success`; `completeLogin` records `signin.success` with `amr` in the session's transaction and counts `signin/success`; best-effort failure recording logs `audit event not recorded`
- [x] 5.4 `passkeys.go` (`PasskeyLogin`), `pending.go` (`SecondFactor`, factor in the detail), `verify.go` (`VerifyCode`; link completion counts `email_code/success`): count and record as in design Decision 2
- [x] 5.5 `resets.go` `RequestReset` gains a `ctx` parameter (`web/pages.go` passes `r.Context()`): count `password_reset/requested`; in the background job, with the recorded address read in the request and put into the job's context inside the closure, record `user.password.reset.request` `{"via":"forgot"}`, target the user or none
- [x] 5.6 `purge.go`: delete counts older than 13 months through the counter; count included in the purge's total
- [x] 5.7 Tests (`internal/auth`): each event of design Decision 2's table with target, actor and detail; an unknown name leaves no trace of its text in `audit_events`; no code, password or token in any event; ten refusals → one `signin.throttled`, ten counted; twenty empty email codes → no event, no count; a correct password of a user awaiting approval → `password/failure`; a failing audit insert does not change the 401; forgot answers identically for known and unknown names; counts reach the counter for every step and outcome

## 6. Admin API (Decisions 7, 8, 9)

- [x] 6.1 New `internal/web/admin_stats.go`: `GET /api/statistics` (defaults, bucket alignment, limits → 400 naming `from`, malformed → 400 naming the parameter), `admin` recursively on the root folder else 403; route in `admin.go`
- [x] 6.2 `admin_objects.go` `audit`: `"target": null` for target-less events; anonymous actor; `client_addr` only for callers holding `admin` recursively on the root folder
- [x] 6.3 Tests (`admin_test.go`): statistics for root admin, 403 for walter and carol, 25 hourly buckets at 16:20, 30 daily buckets, 400 cases; audit listing with a target-less event; address hidden from carol in alice's events, shown to the root admin in both views

## 7. Admin app (Decisions 10, 11, 12)

- [x] 7.1 `admin-api.ts`: `statistics(opts)`, `Statistics` type; `AuditEvent.target` nullable, `client_addr?`
- [x] 7.2 New `line-chart.ts` (inline SVG polylines, baseline, few ticks, local time or UTC dates) with spec
- [x] 7.3 New `stats-card.ts` in `overview.ts`'s `full()` branch: four figures summed from the series, the chart, "Details →" to `/statistics`; renders nothing on error or 403; spec
- [x] 7.4 New `stats-page.ts` and route `statistics` guarded by `wholeLog` in `app.routes.ts`: period tabs (24 hours, 7 days hourly in local time; 30 days, 13 months daily, labelled as UTC days with the note, per the modified "Dates in the browser's time zone"), larger chart, totals table of every series; spec (including the guard sending carol to the Overview)
- [x] 7.5 `audit-list.ts`: `signin.*` actions in words, "—" for no target, `anonymous` actor without chip, "Client address" and the step/reason/factor labels in the detail; `audit-list.spec.ts`

## 8. Docs

- [x] 8.1 `docs/admin/configuration.md`: `IDP_AUDIT_CLIENT_ADDRESS` row; `IDP_TRUSTED_PROXIES` row no longer says the address is used only for throttling and the session overview
- [x] 8.2 `docs/admin/operations.md`: the access-log example with `client`; `statistics not stored` and `audit event not recorded` in the alert table; the session purge also deletes old statistics; the statistics flush; audit trail growth; upgrade note (schema 19, `client` attribute, SQLite rebuild and possible MariaDB copy of `audit_events`, set the mode before upgrading)
- [x] 8.3 `docs/admin/security.md`: client addresses as personal data, the three forms, who sees them; sign-in events in the trail; `docs/admin/troubleshooting.md`: "a user is locked out" answered from the user's Audit section
- [x] 8.4 `docs/users/audit-log.md` (the new events, `by` on refusals, anonymous actor, no target, a failure's target is the name attempted and not proof of the user's credential, client address and who sees it; retention unchanged), `docs/users/admin-app.md` (the card and the statistics page)

## 9. Checks

- [x] 9.1 `development/dev check` passes
- [x] 9.2 `development/dev test` passes (store tests on all three databases)
- [x] 9.3 `development/dev ui-check` passes
- [x] 9.4 `npx openspec validate sign-in-statistics --strict` passes
- [ ] 9.5 Owner hand check on the dev stack: a few failed and successful sign-ins and a throttled name, then the Overview card (and whether "Recent activity" below it is still useful, design Risks), `/admin/statistics` for each period, the events in `/admin/audit` with addresses, and a delegate seeing neither card nor addresses — deferred: archived before this check (2026-12-05); it is done after the fact.
