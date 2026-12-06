## Why

Two reviews of the sign-in rework (the twelve changes archived as `2026-12-06-*`) found places where
the code, the specs or both let something through that the rework meant to stop, or stranded a user.
This change records the fixes in the specs. Each item names the review finding it answers
(`H1` … `L12`: the security and correctness reports of 2026-12-06).

## What Changes

- **A recovery code is not a proof on its own (H1).** Before: with `second_factors` empty or `[mail]`,
  alice's password and one recovery code went straight to a new password (`/login?enrol=password`) or
  a session with `proved_at` set, without the `confirm` code §9 req. 7 asks for; a step-up with a
  recovery code set `proved_at` too. Now a recovery code is always followed by a `confirm` code
  (unless the flow already used a mail code) before any session or write, and only that code makes it
  a proof. A step-up by recovery code keeps the session's earlier proof, if any, and adds none.
- **Mail code guesses counted before they are compared (M1).** Parallel posts could each read
  `wrong = 4` and compare, so a code could be guessed more than five times. Each entry now counts
  itself with a conditional update first; only an entry that got a count is compared.
- **Code by mail for holders of switched-off factors (M1/L12).** With `second_factors = [mail]`, bob,
  who holds only a TOTP secret, was asked for it at the held step and then offered nothing to add: no
  governed application could be reached. Now a user holding no factor of a method switched on is
  offered "Email me a code instead" like one holding nothing. The no-factor notice names the methods
  that are on, and the policy editor's "would need" count no longer counts such users.
- **My profile keeps its own admin session (M2).** A removal in My profile ended every admin session,
  the one made from the session doing the removal too. Now that one stays; Security reloads its
  session list after a removal or a new set of codes.
- **The admin app is entered only through `idp-admin` (M3).** A `/admin/…` return target is no longer
  a governed sign-in target on one host; the step-up names the administration for `idp-admin`'s
  authorization request only.
- **Admin re-entry (L3).** Entering the administration again ends the browser's previous admin session.
- **New recovery codes are a factor change (L5).** Issuing a set in My profile ends the other sessions,
  offline sign-ins and mail codes, and mails the user, as removals do.
- **Resend throttled (L6).** More than 30 resend requests a minute from one client address start no
  work; the answer is unchanged.
- **Code window after 00024 (L11).** Go migration 29 opens the 7-day window for users who had no
  password and an unverified address, stuck since the reset links went.
- **Flow cookie size (L9).** A return target over 1024 bytes as the flow holds it is refused with 400
  where a flow would carry it, instead of a cookie the browser drops.
- **Bootstrap exemption (L8).** Only the user `IDP_BOOTSTRAP_ADMIN_USERNAME` names, at the configured
  address, has it; another account later given that address does not.
- **Admin app loop guard.** The app does not send the browser to the admin entry twice within 15
  seconds; it says the entry failed instead (seen when the dev stack routed `/admin/login` to `ng serve`).
- **Small:** the admin gate keeps a deep link's query; "Send sign-in" is offered only for users without
  a password, where it does something; the Sign-in section's mark reads "Unverified"; a scenario still
  naming `/login/callback` names `/admin/login/callback`.

## Impact

auth (`pending.go`, `enrol.go`, `stepup.go`, `codes.go`, `recovery.go`, `signin.go`, `flow.go`), oidc
(`oidc.go`, `admin.go`), web (`oidc.go`, `policy.go`, `mfa.go`, `adminhost.go`, `web.go`), cmd/idp,
migrations (Go migration 29), admin app (`reentry.ts`, `app.ts`, `policy-editor.ts`, `user-attrs.ts`),
profile app (`mfa.ts`, `security.ts`), docs. Specs: authentication, profile, admin-api, admin-ui.
