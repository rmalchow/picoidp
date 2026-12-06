## Context

The bar (`sign_in`) and stored levels are replaced by switches (`second_factors`, `passkey_sign_in`)
and stored factor kinds; see proposal.md for the model and worked examples. This file records only
the decisions a reviewer would ask about.

## Decisions

### Decision 1: one nullable text column for the list

`settings.second_factors` is TEXT (VARCHAR(32) on MariaDB): NULL is unset (the built-in
`totp,passkey`), `""` is "none", anything else the comma-separated methods in the canonical order
`totp, passkey, mail`. The API speaks a JSON list (`["totp","passkey"]`, `[]`, `null` to unset); the
variable `IDP_SETTING_SECOND_FACTORS` takes a comma list or the word `none` (an empty variable
configures nothing, as for every other variable, so "none" needs a word); the settings file a YAML
list. Unknown or repeated methods are refused.

Rejected: three boolean columns (`totp_on`, …) — three fields to configure, audit and lock instead of
one, and "which are on" is what every reader wants; a separate "Required" switch (an optional second
factor) — the owner decided against it in mockup C3: any second factor on means required.

### Decision 2: store kinds, judge now

A session and a grant store the factor kinds the sign-in proved (`factors`, space-separated in the
canonical order `password totp recovery passkey passkey_alone mail`). The column is NOT NULL with
`CHECK (factors <> '')`, and completing a sign-in without a first factor (`password` or
`passkey_alone`) is refused in code, so a session without kinds cannot exist. Nothing is computed at
sign-in time beyond the kinds; whether they suffice is decided at each use against the switches in
force. Turning a method off therefore takes effect on the next request without touching a row, and
turning it back on restores the sessions and refresh tokens it had stopped.

Rejected: storing a level computed from the switches at sign-in (the old model) — a method switched
off would keep counting until every session expired; storing `amr` only and judging it — `amr`
cannot tell a passkey alone from a passkey after a password once `pwd` is unioned, and it is a
token claim shaped for relying parties, not for the server's decisions.

### Decision 3: one judgement, `Meets(factors, need)`

`directory.SignInPolicy.Meets` is the only rule. A need is `NeedNone` (profile and its API),
`NeedSetting` (the switches) or `NeedMFA` (an authorization request with `mfa` in `acr_values`):

- `passkey_alone` meets every need while `passkey_sign_in` is on;
- without `password` nothing else meets anything;
- a factor that **counts** meets every need: `totp` or `recovery` while `totp` is on, `passkey`
  while `passkey` is on, `mail` while `mail` is on;
- otherwise `NeedSetting` is met only while every second factor is off.

`NeedMFA` with every second factor off and `passkey_sign_in` off is **unmeetable**; the
authorization is answered `access_denied` before any page is shown. With Passkey alone on, a password
session meeting no second factor gets the "needs a second factor" page as before, though the only
way on is a passkey sign-in (accepted edge case).

Grants carry no `mfa` flag: code exchange, refresh, introspection and the admin session are judged
with `NeedSetting`. `mfa` was checked when the code was issued, and `acr` (computed from the kinds and
the switches when each token is issued) tells the relying party whether it still holds. Rejected:
storing the request's `mfa` demand on the grant — a column for a check the relying party can do on
`acr` itself.

`acr` is `mfa` exactly when a kind counts now or `passkey_alone` is used (while on); otherwise
`pwd`.

### Decision 4: enrolment offers what is on

The enrolment plan adds, when the flow's kinds do not meet the return target's need, a factor of a
switched-on method (TOTP or passkey), plus "Email me a code instead" while `mail` is on and the user
holds no TOTP secret and no passkey. An enrolment link adds what it names only while that method is
on; `enrol=second-factor` (the link of the "needs a second factor" pages) offers the switched-on
methods, and the mail code on the same terms. The choices are a POST form (`/login/enrol`,
`choice=totp|passkey|mail`), so that a choice can send mail without a GET doing so.

The confirm code before a first second factor after a password alone is **deferred** while the mail
code is among the choices: it is sent only when the user picks an authenticator app or a passkey.
Picking the mail code sends the `second-factor` code instead. Rejected: sending the confirm code
first — every sign-in of a mail-code user would cost two mails.

### Decision 5: a third mail-code purpose

`second-factor` is its own purpose so that a `sign-in` or `confirm` code is never accepted for it
(and vice versa). Caps: 1 a minute and 10 a day per user, the confirm code's limits, since it is
sent only after a correct password. A correct code marks the address verified, like every mail code,
and the flow then needs no confirm code. It is sent only while `mail` is on; a flow waiting for one
is voided when `mail` is switched off before the code is entered.

### Decision 6: enrolment counts are one query over enabled users

`GET /api/policy` returns `enrolment: {totp_only, passkey_only, both, none}` from one GROUP BY over
enabled users with two EXISTS subqueries. Disabled users are left out: they cannot sign in. The
editor's "N users would need to add another factor" compares the counts under the loaded and the
edited switches; it treats `none` holders as meeting a list with `mail` (they will be offered the
code) and does not count users whose only factor is of a switched-off method (they appear in the
category of what they hold). It is a guide, not a guarantee.

### Decision 7: step 3 offers held factors, step-up only counting ones

Step 3 (the held-factor step) offers the user's held factors of switched-on methods; when the user
holds none of those, every held factor, so that switching a method off never lets a holder skip it.
Recovery codes are offered while any remain (they count only while `totp` is on; after one, the
enrolment step offers a replacement). The step-up offers only factors that would count.

The "Lost your passkey?" way out (`GET /login/mfa/cancel`) is removed: it existed for the
passkey-only step of the `passkey` bar; recovery codes on the same page now serve.

Accepted edge case: a user whose only factor is of a switched-off method while only `mail` is on
proves it at step 3 and then can enrol nothing (they hold a factor, so no mail code); an
administrator removes the factor.

### Decision 8: a write must keep its writer in

`PATCH /api/policy` computes the setting after the write and refuses with 403 when the caller's own
session would not meet it: `second_factors` named when the kinds do not meet `NeedSetting`,
`passkey_sign_in` named when the caller's session has no password and Passkey alone would be off.
Message: "sign in with what that setting accepts first". Rejected: a warning only — the admin gate
would lock the writer out on the next request.

### Decision 9: audit

`policy.update` records `second_factors` as old and new lists. A completed sign-in's
`signin.success` event names the factor kinds in place of the level.
