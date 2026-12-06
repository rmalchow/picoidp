## Why

The sign-in rework (docs/proposals/rework-sign-in, §2 and §9 req. 1–3) turns the sign-in into one flow
that first needs to know **who** is signing in, before it asks for anything: later changes send a
mail code to an account without a password, show "Check your email", and ask for held factors. All of
that needs the name before the password. Today `/login` is one form, name and password together.

"Identifier-first" is the name for this shape, used by most large sign-in pages: page 1 asks only for
the name, page 2 for the password. Its known risk is **enumeration**: if page 2 differs for a name that
exists, anyone can test a list of names. This change therefore makes page 2 the same for every name,
and makes page 1 do the same work for every name.

## What Changes

A walkthrough, alice signing in to `crm` (return target `/oauth2/authorize?client_id=crm&…`):

| Step | Request | Answer |
|---|---|---|
| 1 | `GET /login?return=…` | page 1: "Username or email", **Continue**, "Sign in with a passkey", "No account? Create one" |
| 2 | `POST /login` `login=alice&return=…` | `303` to `/login/password?return=…`, cookie `__Host-idp_signin` (sealed name, 15 minutes) |
| 3 | `GET /login/password?return=…` | page 2: "Enter your password", "alice · Not you?", hidden `<input … autocomplete="username" value="alice" hidden>`, password, **Sign in**, passkey button, "Forgot your password?" |
| 4 | `POST /login/password` `password=…&return=…` | as `POST /login` with name and password did before: session, or `/login/mfa`, or `/login/email`; the name cookie is cleared |

The same walkthrough for `nobody`, a name no account has, gives exactly the same answers in steps 2
and 3 (only the name shown differs), and step 4 says "Wrong username or password." on page 2.

- **Same work for every name.** Step 2 never looks the name up. It seals the name into a cookie of one
  size: the name is stored in a fixed 1018-byte buffer (2 bytes of length, room for 254 characters of up
  to 4 bytes each), so the sealed value of `a` and of a 254-character name have the same length. The
  timing is the same because the work is the same: one count, one seal.
- **Page 1's own count.** Step 2 is counted per client address, 30 a minute, on a count of its own
  (the existing counts are per-name and per-address back-off counters that only grow on failures; page 1
  has no failure, so it gets a plain fixed-window limit). The 31st post within the minute is answered
  429 "Too many attempts. Try again in … seconds." The password check on page 2 keeps its own counts and
  is not slowed by page 1's.
- **Password managers.** Page 2 carries the name in a hidden text field with
  `autocomplete="username"`, so a manager saves and fills the right entry; the password keeps
  `autocomplete="current-password"`.
- **Name and password together.** `POST /login` with both fields (a password manager filling a
  one-form page, a bookmark of an old client) still checks the password at once. An account without a
  password answers as a wrong password and sends nothing (req. 3); later changes add "Check your email"
  only on page 2 for such accounts, never here.
- **Passkey sign-in, second factor, email step**: unchanged. The passkey button appears on both pages
  and runs the same ceremony; a failed passkey answer returns to page 1 as before.
- **Theme and client band**: page 2 belongs to the return target's client, like page 1.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: "Sign-in" (two pages), "Sign-in throttle" (page 1's count), "Sign-in events
  audited" (page 1's refusal has no target).
- `theming`: "Theme of a page" names `/login/password`.

## Impact

- `backend/internal/auth/signin.go` (new: `StartSignIn`, `SignInName`), `throttle.go` (`Rate`).
- `backend/internal/web/pages.go` (`login`, `passwordForm`, `password`, `checkPassword`), `web.go`
  (routes, `__Host-idp_signin`, template set), `theme.go` (page 2's client), templates `login.html`,
  `login-password.html` (new), `passkey-signin.html` (new, the shared passkey form).
- Golden pages of the sign-in, tests of the body cap (an over-cap post is now page 1's answer).
- `docs/users/signing-in.md`.
