## Why

Since `per-app-sign-ins` (S2, archived 2026-12-09) a sign-in serves **one application**. bob signs in to
My profile, then opens the wiki, and is asked for his password again; then Grafana, and again. Each of
those sign-ins is a row of `sessions` named by the browser-session cookie `__Host-idp_session`, which
dies when the browser closes. On Monday morning bob types his password once per application, every
day.

That is on purpose: the owner wants staying signed in across applications to be a deliberate choice,
not a side effect of having changed an avatar. The shaping proposal `docs/proposals/sign-in-redesign`
(§4, second half; carried here as change S3 of its `changes.html`) names the choice:

> On ANY login, the user may choose 'remember me' – this is a valid authentication with a sliding
> window, it does 'upgrade' the user where required

and how it must be built:

> borrow the webcrypto signing for 'remember me' – otherwise, the cookie alone becomes essentially a
> bearer token

with "7 days sliding" and "one remembered account".

A **bearer token** is a value that grants access to whoever presents it, like a banknote: no question
who holds it. A plain long-lived "remember me" cookie is one. Copied off a laptop (a backup, a synced
profile, a malicious browser extension, a shared support session) it signs the copier in, for days,
from anywhere. This change makes "Remember me" worth nothing outside the browser that ticked it.

## What Changes

### Words used below

- **Application**, **session**, **browser token**: as S2 defines them. An application is a client
  (`wiki`), the admin app (built-in client `idp-admin`) or My profile. A session (page word: sign-in)
  is one row of `sessions`, for one application. The browser token is the value of
  `__Host-idp_session`; it names the browser, and each of its sessions is found by the token and the
  application.
- **Remembered sign-in**: new. At most one per browser, a row of the new table `remembered_sign_ins`,
  holding who signed in (user, methods such as `pwd otp mfa`, factor kinds such as `password totp`,
  the authentication time) and the **public key of the browser**. It is not a session: no application
  accepts it. It is a standing permission for this one browser to get sessions without a password.
- **Browser key**: an **ECDSA P-256** key pair (an elliptic-curve signature key, the same curve
  passkeys mostly use) that a small script on the sign-in pages creates **once per browser** with
  **WebCrypto** (the browser's built-in cryptography API, `crypto.subtle`) and keeps in **IndexedDB**
  (the browser's per-site database). It is created **non-extractable**: scripts of the idp's own pages
  can ask the browser to *sign* with it, but nobody, the idp's own scripts included, can read the
  private half out. The public half travels to the idp in **SPKI** form (SubjectPublicKeyInfo, the
  standard 91-byte encoding of a public key) and is stored with the remembered sign-in.
- **Resume**: turning the remembered sign-in into a session for the application that asked, after the
  browser proved it holds the browser key by signing a **challenge** (a random value the idp just made,
  usable once). The page doing it is the new `/login/resume`.
- **Remembered cookie**: the new persistent cookie `__Host-idp_remember`, valid 7 days, renewed on each
  resume. It holds the remembered sign-in's id, **sealed** (encrypted and authenticated under the key
  encryption key, as the sign-in flow cookie already is), so it can be neither read nor forged. It
  only *names* the remembered sign-in. On its own it signs in nobody.

### "Remember me" on the sign-in pages

The pages where a first factor is given, `/login` (name, or a passkey), `/login/password` and
`/login/password-new` (the password chosen after a sign-in code or a sign-up link), get a checkbox
"Remember me", **off by default**. The choice travels in the pending sign-in flow to whichever step
completes the sign-in (the second factor, a confirm code, an enrolment). The pages of an enrolment link
(`/login?enrol=…`, "Change your password", "Confirm it's you") do not show it: they act for a user who is
already signed in.

- **Not ticked**: nothing changes from S2. The sign-in makes a session for this application only.
- **Ticked**: the sign-in also becomes the browser's remembered sign-in, replacing any earlier one,
  whoever's. It lasts **7 days after its last use**, sliding forward with every resume, with no
  absolute maximum.

The page script creates the browser key the first time the box is ticked in this browser and puts the
public key into every form of the page as soon as it is ready. The box is rendered hidden and the script
shows it only where WebCrypto and IndexedDB work; without them (some private modes) and without
JavaScript there is simply no box, and no sentence about it.

### Resuming: one silent redirect per application

alice ticked "Remember me" on Saturday while signing in to My profile with her password and her
authenticator app. On Monday she starts the browser and opens the wiki. Her browser holds no session
(the session cookie died with the browser) but carries the remembered cookie.

```
wiki  ──▶ GET /oauth2/authorize?client_id=wiki…            no session for wiki: S2's redirect, unchanged
      ◀── 302 /login?return=/oauth2/authorize%3F…
      ──▶ GET /login?return=…                               remembered cookie: alice, resumable, nothing in the way
      ◀── 303 /login/resume?return=…
      ──▶ GET /login/resume?return=…                        challenge c = "q3Jx…" (32 random bytes), valid 2 min, once
      ◀── page: alice's card, a "Continue" button; remember.js hides the button, signs
          "q3Jx…:0193f5a0-…" with the browser key and posts it
      ──▶ POST /login/resume  challenge, signature, return
          signature verifies with the stored public key  ▶ session for wiki: alice, pwd otp mfa,
                                                            password totp, auth_time Saturday 10:02
                                                          ▶ remembered sign-in slides to next Monday
      ◀── 303 /oauth2/authorize?client_id=wiki…
      ──▶ GET /oauth2/authorize?…                           session for wiki meets wiki ▶ code
```

alice sees the resume page for a fraction of a second and lands in the wiki. When she then opens
Grafana, the same happens once for Grafana. Each application resumes **once, silently**; afterwards it
has its own session, as if she had signed in there.

**The sign-in page decides**, not the applications' entry points: everything that lacks a session still
goes to `/login?return=…` exactly as S2 left it, and `/login` starts the resume by itself only when
nothing speaks against it: a return target that is not a forced sign-in (`prompt=login`) or an
enrolment link; a resumable remembered sign-in; **no valid session of another user** in the browser;
**no valid session for the target's application at all** (so a session that falls short of a
requirement leads to its step-up or the card, never to a loop); a remembered sign-in that the target
would not reject anyway (too old for its `max_age`, a passkey alone it refuses, or short of the server's
floor for My profile); not the admin app (it asks "Confirm it's you" after any resume, which is a full
sign-in anyway); and no `noresume=1` on the URL, which every sign-out landing carries.

What a resume gives is exactly what was remembered: the same user, methods, factor kinds and
**authentication time** (Saturday 10:02, not Monday; the ID token's `auth_time` stays truthful). The
application's requirement (S1's effective requirement) judges those factor kinds as it judges any
session. Where they fall short, the application's own step-up or enrolment upgrades the resumed
session, exactly as for a session made by a password.

**A wrong signature ends the remembered sign-in**, and so does a browser whose script finds no key in
IndexedDB (it posts `nokey`). The idp then shows the password page with alice's name filled in. That is
what happens to a remembered cookie copied to another machine and to a browser whose site data was
partly cleared. **No signature at all** (no JavaScript: the visible "Continue" button posts the form as
it is) only leads to the password page; the remembered sign-in stays, since nothing suggests it was
copied.

### The remembered account on the sign-in page, and its ×

`/login` shows the remembered account as a **card** above the name field, as in the wireframe
(`pages.html`, "Sign-in (alice remembered)"):

```
┌──────────────────────────────────────┐
│ [logo] Harbor                        │   client band (unchanged)
│ Sign in                              │
│ ┌──────────────────────────────┐ (×) │   card: button "Continue as alice"
│ │ (A)  Alice Smith           › │     │   × : "Forget alice on this browser"
│ │      alice                   │     │
│ └──────────────────────────────┘     │
│ Username or email [            ]     │
│ [            Continue            ]   │
│ ☐ Remember me                        │
└──────────────────────────────────────┘
```

- The card (avatar or initial, display name, username) is a button: **Continue** (a form post to
  `/login/continue`, carrying a token, so only a deliberate press starts it). No sentence says "you were
  here before"; the card is the situation (the owner's rule, "clear from the situation, few words",
  which S4 wrote into the requirement "Sign-in page wording"). Continue works even where the page did
  not resume by itself, for example with another user signed in or for the admin app.
- The **×** beside it is always there, an icon button without a visible word. Screen readers read
  "Forget alice on this browser". It ends the remembered sign-in **and alice's sessions in this
  browser**, and the page then shows the name field alone. On a shared computer it is the one way to
  leave completely.
- Below the card, the name field is "another account": no extra control.

**"Sign out"** in an application ends that application's session (S2) and lands on this page with
`noresume=1`, where the card offers Continue and ×. Sign-out never resumes by itself; the same marker is
on RP-initiated logout's landing and on My profile after ending its own current session. One limit,
stated in the docs: an application that, after its own logout, sends the browser straight back to
`/oauth2/authorize` gets a silent resume for a remembered user. × is the real exit.

**My profile › Security** lists the user's remembered sign-ins (one per browser that remembers them),
with browser and system in words, the one of this browser marked. "Forget this browser" ends this
browser's, as the × does; "Forget" ends another browser's remotely.

### Upgrades reach the remembered sign-in

When a resumed session is short of an application's requirement and alice proves or adds a factor (a
step-up at `/login/mfa`, a factor added in a sign-in, "Confirm it's you"), the factor kind is also
written to the remembered sign-in, so the next resume elsewhere brings it along. The time of that proof
is not: a recent proof ("Confirm it's you" for the admin app, removals in My profile) stays with the
application where it was given. A **mail-fallback pass** (S1: "Email me a code instead", for a user holding no authenticator app
and no passkey) is **not** written: it lets one application in, once, and the next application decides
on its own whether to accept it again.

### Ending a remembered sign-in

Besides the × and My profile, a remembered sign-in ends when its user is disabled or deleted; when the
user's credentials change (a password set, a factor added or removed, recovery codes issued, an
administrator deleting the password or the second factors), except the one of the browser making the
change, as sessions keep the session making it; when a sign-in made by a passkey alone can no longer
sign in alone (at the moment `passkey_first_factor` is switched off); when the browser's next sign-in
with "Remember me" replaces it; and when the user already holds 20 and remembers a 21st browser (the
least recently used goes). A remembered sign-in whose user's email is no longer verified stays, but is
not resumed: Continue leads to the password page.

**Another user signing in without "Remember me" leaves it.** S2 ends the previous user's *sessions*
when somebody else signs in in that browser; the remembered sign-in is the owner's "one remembered
account" and stays, and the account choice (S5) relies on that. But the idp **never resumes it
automatically while the browser holds another user's session**, neither on `/login` nor on a direct
visit of `/login/resume`: the sign-in page shows its card instead, so alice signing in after bob never
lands silently in the wiki as bob (design.md Decision 6).

### The authorization endpoint

- No session for the client: `/login?return=…` as in S2; the sign-in page decides about the resume.
- `prompt=none` (the silent check, no page allowed): a resume needs a page with a script, so
  `prompt=none` answers `login_required` exactly as without a remembered sign-in. The application's
  normal redirect then resumes silently.
- `prompt=login`, or `max_age` exceeded by the session's authentication time: `/login?prompt=login`,
  the sign-in page **without** the card, so the user really proves a factor. A remembered sign-in too
  old for the request's `max_age` is not resumed by `/login`; its Continue leads to the same forced page.

### Supporting pieces

- **CSP**: the browser key script is a static file, `/static/remember.js`, allowed by `script-src
  'self'` on the pages that carry "Remember me" and on the resume page. No inline script, no new
  source. The requirement that today allows scripts "only for passkeys and the recovery codes page"
  is widened by exactly these pages.
- **Audit**: `remember.create`, `remember.resume`, `remember.forget` (from the page, from My profile, or
  after a failed signature).
- **Statistics**: resumes are counted per hour as the step `resume`, success or failure.
- **Throttle**: only the signature checks (`POST /login/resume`) are counted, per client address, 60 a
  minute; while the count is exhausted, `/login` shows the card instead of resuming.
- **Purge**: expired remembered sign-ins and challenges are deleted by the periodic purge.
- **Administrators** do not list remembered sign-ins; disabling the user or removing their credentials
  ends them, as it ends sessions.

### Rejected

- **Device Bound Session Credentials (DBSC)**, the browser-native form of the same idea: Chrome only,
  still changing. It can later replace `remember.js` without changing the model.
- **A long-lived session cookie alone**: the bearer token this design exists to avoid.
- **A browser-wide sign-in without "Remember me"**: the owner wants a sign-in without it to serve one
  application only (S2).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: sign-in (the card, the box), sessions (resume as a way to make one; maximum age
  counted from the resume), cross-site request forgery (the card's forms), page responses (scripts on
  the "Remember me" and resume pages), pending sign-in flow (the choice, the key, `prompt=login`,
  `noresume=1` on its links back), credential changes end remembered sign-ins, sign-out (lands with
  `noresume=1`). Added: "Remember me", browser key,
  remembered sign-in, resuming a remembered sign-in, remembered account on the sign-in page, upgrades
  reach the remembered sign-in, remembered sign-ins audited.
- `oidc`: sign-in for authorization (`prompt=none`, `prompt=login` and `max_age` against remembered
  sign-ins), RP-initiated logout (lands with `noresume=1`).
- `profile`: added "Remembered sign-ins in My profile"; own sessions (ending the current one lands
  with `noresume=1`); removal after a recent proof ends the other browsers' remembered sign-ins.
- `admin-api`: user credentials over the API end remembered sign-ins.
- `platform`: recorded client address (the remembered sign-in keeps the full address, as a session).
- `statistics`: resumes counted.

## Impact

- Backend: `internal/auth` (new `remember.go`: model, make, resume, forget, upgrade; `service.go`
  `completeLogin` and the step-up call it; `signin.go`/`pending.go` the flow's new fields; `purge.go`;
  `endOthers` and the `UserInactive`/`PasswordlessOff` subscribers; `Requester.Remembered`),
  `internal/web` (new `resume.go`; `web.go` routes, `scripted` templates, the remembered cookie;
  `/login`'s automatic resume; the sign-out landings' `noresume=1`; `me.go` two endpoints; templates `login.html`, `login-password.html`, `password-new.html`, new
  `resume.html`; new `static/remember.js`; `static/passkey.js` waits for the key), `internal/oidc` (forced sign-ins carry `prompt=login`;
  RP logout's landing), `internal/stats` (step `resume`). Migration `00006_remembered_sign_ins.sql` in
  sqlite, postgres, mysql: two new tables.
- Frontend: profile `security.ts`, `me-api.ts` (the remembered list, "Forget this browser"); the admin
  app's statistics label for `resume`.
- Tests: Go tests across auth and web; a first test of a page script, `node --test` with Node's
  WebCrypto, run by `frontend/scripts/check.sh` (passkey.js has none today).
- Docs: `docs/users/signing-in.md`, `caveats-and-faq.md`, `audit-log.md`; `docs/admin/security.md`;
  `AGENTS.md` ("JavaScript only for passkeys"); CHANGELOG.
- Users notice: "Remember me" on the sign-in page (where the browser can hold the key); once ticked, applications open without a sign-in
  for 7 days after the last use, in that browser only.
