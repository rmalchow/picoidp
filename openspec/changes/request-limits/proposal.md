## Why

The backend review of 2026-12-05 (`findings/performance-visibility.html`, finding **P2**, medium,
confirmed by reproduction) found that the server-rendered forms — the pages a browser posts to
without JavaScript, such as `/login` — accept request bodies of up to 10 MB, and that the sign-in
form turns whatever was typed as the account name into an in-memory key before anything looks at its
length.

A worked example of what that costs, from the verifier's reproduction against the real mux:

1. An unauthenticated client posts `login=<10 MiB of "a">&password=x` to `POST /login`.
2. `web.handler.login` (`backend/internal/web/pages.go:53`) reads it with `r.PostFormValue`, so
   `net/http`'s fallback of 10 MB per body applies.
3. `auth.Service.Login` (`backend/internal/auth/service.go`) builds the **throttle key**
   `"login:" + db.Key(login)` — the throttle is the in-memory counter that slows down repeated
   sign-in attempts per account name and per client address (`backend/internal/auth/throttle.go`);
   `db.Key` is the case-folded, NFC-normalised form of a name the directory compares by. That key is a
   second 10 MiB string, and it is kept in the throttle's map for 15 minutes.
4. `directory.UserByLogin` sends the 10 MiB key to the database as the parameter of
   `WHERE username_key = ?`.
5. The answer, `401 Wrong username or password.`, shows the typed name back in the form — another
   10 MiB on the wire.

Retained heap grew by 10.0 MiB per attempt. The address throttle admits about 14 attempts per address
in 15 minutes, so one address holds ~140 MiB and ten addresses ~1.4 GB: a small container running
the one binary is killed for running out of memory, and every throttle counter goes with it.

The machine endpoints already cap their bodies (`oidc/endpoints.go`, `maxForm` 64 KiB) and so does the
JSON API (`web/me.go`, `maxJSON` 64 KiB), but neither cap is in the specs, and the browser forms have
none.

The owner decided on 2026-12-05: every browser form post gets a hard body cap enforced before parsing,
sized to the largest legitimate form; every text field gets an explicit maximum, refused before any
lookup or hash; oversized input is answered like any other invalid input (for sign-in: the same
response and timing class as a failed sign-in) and never shown back; the JSON APIs and the OIDC
endpoints get explicit caps where missing, only the avatar and theme image uploads keeping their
larger, existing limits.

## What Changes

- **One body cap for every server-rendered form post: 64 KiB.** The page wrappers `handler.page`
  (base host) and `handler.plain` (admin host) wrap the body in `http.MaxBytesReader` before anything
  parses it. The owner's first guess was ~1 KiB, then "likely 8 KiB"; the arithmetic in design.md
  (Decision 1) shows the largest legitimate form — the second-factor passkey answer of a user with 20
  passkeys with long credential ids — is ~43 KB, and a sign-up with a 1024-character password of
  four-byte characters is ~36 KB once form-encoded. A body over the cap is read as an empty form,
  which every page already answers as missing input. So is a body that is not form-encoded: today a
  `multipart/form-data` post to `/login` is parsed with `ParseMultipartForm`, which keeps up to 32 MiB
  in memory and spills larger file parts to temporary files on disk; no page of the idp sends one.
- **Every field of every page form gets a maximum**, checked before the value is looked up, folded
  into a key, or hashed:
  - the sign-in name (`/login`, `/password/forgot`): 254 characters, the longest email address the
    directory accepts (usernames are at most 64);
  - passwords: 1024 characters (unchanged rule, now also applied to the password *checked*, not only
    to a new one);
  - username, email, display name: the directory's existing limits (64, 254, 128);
  - codes (TOTP, recovery, email verification): 32 characters;
  - link tokens (reset, sign-up, email verification): 100 characters, as the reset and verification
    links already check (the sign-up link already demands exactly 43);
  - the passkey answer: 16 KiB;
  - return target: the existing 2048.
- **Oversized input is invalid input.** An over-long sign-in name or password fails like a wrong
  password: same page, same 401, one dummy Argon2id run, no user looked up. An over-long name is
  counted on the client address only; an over-long password typed with an ordinary name is counted on
  that name too, exactly like a wrong password. Over-long codes are wrong codes; over-long tokens are
  invalid links. No over-long value is ever shown back: the sign-in page leaves the name field empty,
  the sign-up form drops it, the reset form answers an over-long token with the invalid-link page
  instead of writing it back into its hidden field (which it does today, unchecked, when the two
  passwords differ).
- **The throttle never keys on unbounded input.** An empty or over-long sign-in name or sign-up
  address is counted on the client address only.
- **Choke points in the directory**: `UserByLogin` answers "not found" for an empty name or one
  over 254 characters, `ClientBySlug` for an empty `client_id` or one over 64, without a query. That covers the sign-in,
  forgot-password and sign-up lookups, the token endpoint's client authentication, the authorization
  request and RP-initiated logout at once. `PageSettings`, the theme lookup of every page, reads a
  `client_id` over 64 as none (the default look) instead of sending it to the database.
- **RP-initiated logout** (`/oauth2/logout`, the sign-out an application sends a user to) refuses a
  `client_id` over 64, a `post_logout_redirect_uri` over 512 and a `state` over 512 characters with
  its existing "invalid sign-out link" page; today an over-long `client_id` is echoed back into the
  confirmation form.
- **JSON APIs**: the existing 64 KiB cap on `/api/me/…` and the admin API becomes spec, and a body
  over it is answered **413** `too_large` (today: 400 "malformed JSON body"). The OIDC token,
  revocation and introspection endpoints' existing 64 KiB form cap becomes spec, answered as today
  with 400 `invalid_request`. The current password of a password change over 1024 characters is a
  wrong current password, refused without reading the stored hash.

No new setting, endpoint, table or dependency.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: new requirement "Form request limits" (body cap, non-form bodies as empty forms,
  field maxima as a rule, oversized input as invalid input, never echoed); "Sign-in" (over-long name or
  password is an ordinary failure, decided without a lookup); "Sign-in throttle" (no account key from
  an empty or over-long name or sign-up address).
- `signup`: "Sign-up form" (an over-long value is not kept in the form shown again).
- `oidc`: "RP-initiated logout" (parameter maxima); "Protocol responses" (64 KiB form body cap).
- `profile`: "Self-service API" (64 KiB JSON body cap, 413); "Password change" (over-long current
  password).
- `admin-api`: "Admin API conventions" (64 KiB JSON body cap, 413; image uploads keep theirs).

## Impact

- `backend/internal/web`: `web.go` (`page` and `plain` cap the body), `pages.go` (sign-in page does not
  echo an over-long name; reset form refuses an over-long token first), `signup.go` (form drops
  over-long values), `oidc.go` (`rpLogout` parameter maxima), `me.go` (`decode` answers 413).
  `theme.go` needs no change: its lookups go through the `ClientBySlug` choke point.
- `backend/internal/auth`: `service.go` (`Login`, `ChangePassword`), `resets.go`, `pending.go`,
  `passkeys.go`, `verify.go`, `signup.go` — field maxima before throttle keys, lookups and hashes;
  `MaxLinkToken` exported. `authtest/softkey.go`: credential id length selectable (tests only).
- `backend/internal/directory`: `validate.go` (limits exported), `users.go` (`UserByLogin`),
  `clients.go` (`ClientBySlug`; `MaxSlug`, `MaxURILen` exported).
- `backend/internal/oidc`: `authorize.go` (the `state` bound named `MaxState`); `maxForm` stays 64 KiB.
- No migration, no frontend change (the apps never send bodies near 64 KiB; the 413 is an ordinary API
  error to them), no template change (no `maxlength` added: the browser counts UTF-16 units, the
  server Unicode characters, design Decision 7). Docs: `docs/admin/security.md` gains the limits.
- Not in scope: request header size and read timeouts (finding P9, `ReadTimeout`), and logging of
  refused sign-ins (finding V1); both are separate changes.
