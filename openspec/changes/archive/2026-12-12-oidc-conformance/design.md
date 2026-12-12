## Context

PicoIDP implements OpenID Connect itself, without a library (`backend/internal/oidc` decides, the pages in
`backend/internal/web` render). The original `oidc` change (archived as `2026-12-03-oidc`) made three
choices that the conformance suite now trips over:

- its Decision 6 made PKCE mandatory for every client, confidential ones included, and recorded a
  per-client `require_pkce` as *rejected* "until a real app turns up that cannot do PKCE";
- the authorization endpoint was mounted for `GET` only;
- `sign-in-requirement` (archived `2026-12-09`) made `acr_values=mfa` tighten the client's *effective
  requirement* (the server's sign-in setting, tightened by the client's own sign-in settings, see
  `openspec/specs/oidc/spec.md`, "Effective sign-in requirement") exactly like a client that requires a
  second factor: refused outright when nothing could meet it, an enrolment page for a user without a
  second factor.

And RP-initiated logout (`2026-12-03-oidc` Decision 14, reworked by `per-app-sign-ins` Decision 9) names one
session by the ID token hint or `client_id`; naming neither, it ended nothing.

The "real app that cannot do PKCE" has turned up: it is the certification suite itself, and every
relying party written against OIDC Core alone. The four decisions below are the owner's; this document
explains them and what was weighed.

A note on terms used throughout:

- **Confidential client**: an application with a server side that holds a client secret and proves itself
  with it at `/oauth2/token` (`wiki`, `gitlab`). **Public client**: one that cannot keep a secret (a
  single-page app, a mobile app, `kubectl`) and identifies itself by `client_id` alone.
- **Session**: a browser's sign-in to one application (`per-app-sign-ins`): one browser may hold a
  session for My profile, one for `wiki` and one for `gitlab`, all under the one cookie `__Host-idp`.
- **Grant**: the record behind a code and the tokens of one sign-in of one user to one client.

## Goals / Non-Goals

**Goals:**

- No FAILED module caused by PicoIDP in the Basic OP, Config OP and RP-Initiated Logout OP plans, run
  with the conformance clients set to not require PKCE.
- No behaviour change for any existing deployment: every existing client keeps requiring PKCE.

**Non-Goals:**

- The `claims` request parameter, request objects, `form_post`, implicit or hybrid flows, front- or
  back-channel logout. Each would be its own change with its own reason.
- The suite's *warnings* (email in the ID token for `scope=email`, the access token in the userinfo POST
  body, …): acceptable for certification, listed in `compliance/README.md`, not touched here.

## Decisions

### 1. PKCE required per client, on unless switched off for a confidential client

A new boolean column `clients.require_pkce`, `NOT NULL DEFAULT TRUE` (migration `00014_require_pkce.sql`
in all three dialects). The default does two jobs at once: every client that exists when the migration runs
gets `true`, and so does every client created afterwards without naming the setting.

| Client | `require_pkce` | Request without `code_challenge` | Request with `code_challenge=…&code_challenge_method=S256` |
|---|---|---|---|
| `wiki`, confidential, existing | `true` (migrated) | redirect with `error=invalid_request` (today) | code bound to the challenge (today) |
| `conformance-client`, confidential, switched off | `false` | code, not bound to any challenge | code bound to the challenge, verifier checked |
| `spa`, public | always `true`; `false` refused with 422 naming `require_pkce` | `invalid_request` | bound |
| `idp-admin` (built-in) | always `true` (not editable) | `invalid_request` | bound |

What stays the same whatever the setting: a `code_challenge` that is not 43 base64url characters, a
`code_challenge_method` other than `S256` (also when it is absent: RFC 7636 would then mean `plain`), or a
`code_challenge_method` without a `code_challenge` are refused with `invalid_request`. So switching PKCE off
never lets a client *weaken* PKCE it does send; it only lets it not send it.

**Why public clients cannot switch it off.** For a public client PKCE is the only thing that ties the code to
the application that asked for it; without it, anyone who sees the code (in a browser history, a log, a
malicious app registered for the same custom URL scheme) can redeem it. RFC 9700 §2.1.1 makes it a MUST.
The admin API refuses `require_pkce: false` on a public client (create or patch) with 422 naming the field;
the admin app shows the toggle on and disabled, with the reason "Always required for a public client".
Confidentiality is fixed at creation (`directory/clients.go`), so a confidential client with PKCE off can
never become public.

**What loosening costs** (also in `docs/admin/security.md`): PKCE protects a confidential client against
*authorization code injection*: an attacker who obtained a code issued to someone else (from a leaked
redirect URL, a proxy log) pastes it into their own session at the client, which redeems it with its valid
secret and logs the attacker in as the victim. The client secret does not help, because the client itself
does the redeeming. `nonce` (which OIDC relying parties check in the ID token) defends against the same
attack when the client checks it, which is why OIDC Core can do without PKCE. Switching PKCE off therefore
moves that defence to the client's correct use of `nonce`. Recommended only for a client that cannot send
PKCE.

Rejected alternatives:

- **PKCE optional by default** (required only when switched on). It would make the conformance suite pass
  without touching any client, but every new client, and every existing one through the migration, would
  silently lose a defence it has today. The default is the safe value; switching it off is an explicit,
  audited act for one client.
- **One global switch** (`IDP_SETTING_REQUIRE_PKCE=false`). One flag for a problem that belongs to one
  application would loosen every client, public ones included unless the switch grew exceptions. The
  per-client setting costs one column and one toggle, exactly like `ask_every_time` and
  `implicit_consent`.
- **Letting public clients switch it off too**, with a warning. A public client without PKCE has no
  protection of its code at all; there is no legitimate need for it among the apps in view.

### 2. The token endpoint for a code issued without a challenge

`exchangeCode` (`oidc/token.go`) compares `s256(code_verifier)` with the grant's stored `code_challenge`.
A code issued without a challenge stores `""`. The exchange becomes:

| Grant's challenge | `code_verifier` sent | Client's `require_pkce` now | Result |
|---|---|---|---|
| set | hashes to it | any | tokens (today) |
| set | missing or wrong | any | `invalid_grant`, refresh token revoked (today) |
| `""` | none | `false` | tokens |
| `""` | any value | any | `invalid_grant`, revoked |
| `""` | none | `true` (switched back on within the code's 60 seconds) | `invalid_grant`, revoked |

The fourth row follows RFC 9700 §2.1.1: a token request carrying a `code_verifier` for a code whose request
had no `code_challenge` must be refused, or an attacker could strip the challenge from a victim's request (a
*PKCE downgrade*) and the client would never notice. The fifth makes switching the setting back on take
effect at once rather than after the codes already issued expire; it costs one comparison.

### 3. `POST /oauth2/authorize`: answered with a 303 to the same request as a GET

OIDC Core 3.1.2.1: the authorization endpoint MUST support GET and POST; with POST, the parameters are
form-serialized. A relying party typically renders an auto-submitting form:

```html
<form method="post" action="https://www.idp.acmealias.org/oauth2/authorize">
  <input type="hidden" name="client_id" value="wiki"> … <input type="hidden" name="state" value="af0ifjsldkj">
</form>
<script>document.forms[0].submit()</script>
```

That POST comes **from another site** (the relying party's origin), as a top-level navigation. Two
protections of PicoIDP's pages react to that:

- **`http.CrossOriginProtection`**, which wraps every page route (`web.go`), refuses a cross-site POST
  with 403. The authorization endpoint is cross-site by design, so `POST /oauth2/authorize` is mounted
  outside it. That opens nothing: the same request as a cross-site GET has always been accepted, and the
  POST does nothing the GET would not.
- **The session cookie is `SameSite=Lax`**. Browsers send a Lax cookie with a cross-site request only for a
  top-level navigation with a *safe* method (GET, HEAD). A cross-site POST therefore arrives **without the
  session cookie**. Deciding the request right there would see a browser without a session: alice, signed
  in to `wiki` a minute ago, would be sent to sign in again, and a `prompt=none` request (a silent
  check) would wrongly get `error=login_required`.

The answer: `POST /oauth2/authorize` reads the form (bounded at 64 KiB like every page form) and answers
`303 See Other` with `Location: /oauth2/authorize?<the same parameters>`. The browser follows with a GET,
which is a top-level navigation with a safe method, so the Lax cookie goes along, and the GET handler
decides exactly as for any GET, every check included (a parameter given twice in the body is still given
twice in the query and refused).

```
RP page ──POST /oauth2/authorize (cross-site, no cookie)──▶ PicoIDP: 303 Location: /oauth2/authorize?client_id=wiki&…
browser ──GET  /oauth2/authorize?client_id=wiki&… (cookie sent: Lax, top-level GET)──▶ PicoIDP: code / sign-in / error
```

Only the body's parameters count; a query string on the POST is ignored (the specification puts the POST's
parameters in the body). A body that is not form-encoded, or over the bound, gives an empty form, which the
GET answers as "invalid sign-in link" (no client, no redirect URI).

Rejected alternatives:

- **Deciding the POST in place.** Simple, but wrong for every signed-in user, as above.
- **`SameSite=None` on the session cookie.** It would make the POST carry the cookie, and with it every
  cross-site POST to every page: the cookie's Lax setting is part of the defence of all forms.
- **A self-submitting page** (render a GET form with the parameters and submit it by script). It needs
  JavaScript on a page that has none today and a CSP exception, or a visible "Continue" button; the 303
  does the same with nothing rendered.
- **A 307/308 redirect.** Those keep the method: the browser would POST again, still without the cookie.

### 4. `acr_values=mfa` is a preference

`acr` (*Authentication Context Class Reference*) names how strongly the user was authenticated. PicoIDP
advertises two values: `pwd` (a password, or a code by mail) and `mfa` (a second factor that counts, or a
passkey alone where accepted). OIDC Core 3.1.2.1: `acr_values` is a *voluntary* claim request, "in order of
preference"; 5.5.1.1: the provider should try, and the `acr` claim then says what was satisfied. A
*hard* requirement, in OIDC, is an `acr` claim marked `essential` through the `claims` request parameter;
PicoIDP does not support that parameter (`claims_parameter_supported: false` in discovery; the parameter is
ignored), so no request can make `acr` essential. A client that must have a second factor says so where it
cannot be stripped from a URL: its own sign-in requirement ("Require a second factor" in the client editor).

New semantics: `mfa` in `acr_values` asks a second factor **of a user who holds a factor of one of the
requirement's methods**, exactly as today, and asks nothing of a user who holds none. When asking it would
make the requirement unmeetable (no method, no passkey alone, no mail fallback), the preference is
dropped. Worked through, with alice holding a TOTP secret and bob holding no second factor, server methods
`[totp]`, `second_factor_required` off, `wiki` without a requirement of its own:

| Request | Who | Before | After |
|---|---|---|---|
| `acr_values=mfa` | alice, signing in | password, then her TOTP code; `acr` `mfa` | same |
| `acr_values=mfa` | alice, session of `password` | step-up to her TOTP code | same |
| `acr_values=mfa` | bob, signing in | password, then "add a second factor" | password, code issued; `acr` `pwd` |
| `acr_values=mfa` | bob, session of `password` | page "wiki requires two-step sign-in" | code issued; `acr` `pwd` |
| `acr_values=pwd mfa`, no method on the server at all | anyone | `error=access_denied` | code issued; `acr` `pwd` |
| no `acr_values`, `wiki` has "Require a second factor" | bob | add a second factor | same (the client's requirement is hard) |
| `acr_values=mfa`, `wiki`'s requirement unmeetable | anyone | `access_denied` | same |

Mechanics: `directory.Requirement` gains `Preferred`, set by a new `PreferMFA()` (used for requests in place of `WithMFA()`)
only when the requirement did not already require a second factor and requiring one would not make it
unmeetable. The two places that decide on a *user* honour it:

- `oidc.signInStep`: a session that falls short of a preferred-only second factor, whose user holds no
  factor of its methods, goes on (instead of `SecondFactorNeeded`);
- `auth.plan` (what a sign-in flow must still add): under a preferred-only second factor, a user who holds
  no factor of its methods is planned as if none were required: no enrolment step, no mail code.

Every other judgement (the step-up page, `/login/mfa`, the ID token's `acr`, the checks at every token
use) is unchanged: the ID token's `acr` was always computed from the grant's factors under the client's
requirement *without* `acr_values`, so it already reports what actually happened.

Rejected alternatives:

- **Ignoring `acr_values` altogether.** Simpler, but it removes a working feature: an application that
  prefers a second factor for its admin pages gets one from every user who has one.
- **Keeping the refusal and documenting the deviation.** A FAILED module; certification impossible.
- **Offering the enrolment as optional ("Not now")** to a user without a factor. A preference expressed by
  an application is not a reason to interrupt a sign-in with a setup page; the user's own security page
  offers it.

### 5. RP-initiated logout that names nothing: ask, then end every session of the browser

OIDC RP-Initiated Logout 1.0 §2 makes `id_token_hint` RECOMMENDED, not required, and §3 says the provider
should ask the user whether to log out. With neither a hint nor `client_id`, PicoIDP cannot know which of the
browser's sessions the application meant; today it ends nothing and redirects to the sign-in page, which
neither signs out nor tells.

New: a browser holding at least one valid session is shown the existing sign-out confirmation
(`templates/logout.html`) headed "Sign out of PicoIDP?" (the theme's wordmark, so "Sign out of ACME?" on an
instance whose theme sets one) with the line "This signs you out of every application in this browser."
"Sign out" ends **every** session the browser holds, each with its grants, as `/logout` does for one, then
clears the cookie; the remembered sign-in stays, as on every sign-out. "Cancel" goes to My profile.
Afterwards, and straight away for a browser holding no session, the browser lands on the *signed-out page*:
`/login?noresume=1&signedout=1`, the sign-in page with the notice "You have been signed out." and without
resuming the remembered sign-in. The same page is now the target of every RP-initiated logout without a
post-logout redirect URI.

`state` is passed back only on a redirect to a registered post-logout redirect URI, as today. Without an
identifiable client, a `post_logout_redirect_uri` cannot be verified as registered and is refused with the
error page, as today (the suite's `oidcc-rp-initiated-logout-no-id-token-hint` module expects exactly that
page).

Walkthrough: alice holds sessions for My profile and `wiki`. A page sends her to
`/oauth2/logout?state=abc`. She sees "Sign out of PicoIDP?" and presses "Sign out": both sessions end, her
`wiki` refresh token from that session stops working, her cookie is cleared, and she lands on the sign-in
page saying "You have been signed out.", her remembered card shown but not resumed.

Rejected alternatives:

- **End only the My profile session.** The heading would promise more than it does; `wiki` would still be
  signed in.
- **An error page ("this sign-out link is invalid").** Conformant (the suite accepts either a successful
  sign-out or an error), but unfriendly: a user who follows a bare sign-out link wants to be signed out.
- **Ending without asking.** Any page could then sign users out with an `<img>` tag; the confirmation is
  why the existing design asks even with `client_id`.

## Risks / Trade-offs

- [An administrator switches PKCE off for a client that could send it] → Default on; the hint in the editor
  and `docs/admin/security.md` say what is lost; the change is in the audit log.
- [POST bodies with many unknown parameters produce a long redirect URL] → The body is bounded at 64 KiB,
  and the GET refuses a canonical request over 2048 bytes as today; browsers accept far longer URLs.
- [A client relied on `acr_values=mfa` as a hard gate] → Its documented hard gate is the client's own
  "Require a second factor"; the change log and `docs/users/applications.md` say so.

## Migration Plan

`00014_require_pkce.sql` adds `clients.require_pkce` (`BOOLEAN NOT NULL DEFAULT TRUE`; SQLite `INTEGER NOT
NULL DEFAULT 1`; MariaDB `ADD COLUMN IF NOT EXISTS`, idempotent like 00007). No data rewrite. Rollback: the
column is ignored by an older binary.
