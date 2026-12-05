## Context

### The forms, and who reads their bodies

A **server-rendered form** here is one of the HTML pages under `backend/internal/web/templates/` that a
browser submits as `application/x-www-form-urlencoded` without JavaScript (the only script,
`static/passkey.js`, fills one hidden field and calls `form.submit()`). Every such route is registered
in `web.Mount` (`backend/internal/web/web.go`) through the wrapper `handler.page`, which sets the page
headers and looks up the session, or, on the admin host, through `handler.plain`
(`backend/internal/web/adminhost.go`):

| route | handler | fields |
|---|---|---|
| `POST /login` | `pages.go` `login` | `return`, `login`, `password` |
| `POST /login/passkey` | `mfa.go` `passkeyLogin` | `return`, `state`, `credential` |
| `POST /login/mfa` | `mfa.go` `mfa` | `method`, `code` *or* `state` + `credential` |
| `POST /login/email` | `verify.go` `email` | `code`, or `resend` |
| `POST /login/email/verify` | `verify.go` `emailVerify` | `token` |
| `POST /password/forgot` | `pages.go` `forgot` | `login` |
| `POST /password/reset` | `pages.go` `reset` | `token`, `new`, `repeat` |
| `POST /signup` | `signup.go` `signup` | `return`, `username`, `email`, `display_name`, `new`, `repeat` |
| `POST /signup/verify` | `signup.go` `signupVerify` | `token`, `password` |
| `POST /logout` | `pages.go` `logout` | `csrf` |
| `POST /oauth2/logout` | `oidc.go` `rpLogout` | `csrf`, `id_token_hint`, `client_id`, `post_logout_redirect_uri`, `state` |
| `POST /logout` (admin host) | `adminhost.go` `adminLogout` | none (reads cookies only) |

Each handler reads its fields with `r.PostFormValue`. That parses the body on first use with
`net/http`'s own fallback limit of **10 MB** (`maxFormSize` in `net/http/request.go`), and ignores any
parse error. Nothing else bounds the body: there is no `http.MaxBytesReader` on these routes, the
`http.Server` in `backend/internal/server/server.go` sets no body limit (it cannot), and Traefik, the
proxy of the example deployment, has none by default.

Two other body readers already have caps, both 64 KiB, both unspecified:

- `oidc.form` (`backend/internal/oidc/endpoints.go`, `maxForm = 64 << 10`) for `POST /oauth2/token`,
  `/oauth2/revoke`, `/oauth2/introspect`; a larger body makes `ParseForm` fail and the endpoint answers
  400 `invalid_request`.
- `web.decode` (`backend/internal/web/me.go`, `maxJSON = 64 << 10`), the one JSON reader of both
  `/api/me/…` and the admin API; a larger body makes the decoder fail and the answer is 400
  `bad_request` "malformed JSON body".

And two image uploads have their own, larger limits, read with `io.LimitReader(r.Body, max+1)`:
`PUT /api/me/avatar` (`directory.MaxAvatarBytes`, 256 KiB) and the theme logo and background
(`directory.MaxThemeImageBytes`, 2 MiB). They stay as they are.

### What the review reproduced (finding P2)

The verifier posted `login=<10 MiB>` to `/login` through the real mux. The path of that value:

```
web/pages.go:53      login := r.PostFormValue("login")                 10 MiB form value
auth/service.go      acct := "login:" + db.Key(login)                  NFC + case fold: a second 10 MiB string
auth/throttle.go     k.m[k.key] = &counter{}                           kept 15 minutes after the attempt
directory/users.go   WHERE username_key = ? (db.Key(login))            10 MiB parameter to the database
web/pages.go:70      renderLogin(… &view{Login: login …})              10 MiB echoed back in the 401 page
```

Retained heap after a forced GC grew by 10.0 MiB per attempt. The address throttle (5 free attempts,
then 1, 2, 4 … seconds) admits about 14 attempts per address in the first 15 minutes, so one address
pins ~140 MiB and ten addresses ~1.4 GB; an IPv6 /48 holds 65 536 different /64s, which the throttle
treats as different addresses.

### Limits that already exist

- `directory/validate.go`: `maxName` 128 (display, given, family, folder and group names),
  `maxUsername` 64, `maxEmail` 254, `maxText` 1024 — counted in characters (Unicode code points), and
  checked by `checkLen` *before* the value is folded (`n > max || …db.Key(v)…` short-circuits).
- `auth/password.go`: `MaxPasswordLen` 1024 characters, enforced by `CheckNew` on every path that
  stores a password (change, reset, sign-up; a rehash re-stores a password that matched one of
  these). So no stored password is longer than 1024 characters, and refusing a longer one at sign-in
  locks nobody out.
- `web/returnto.go`: `maxReturn` 2048 bytes for a return target (`safeReturn` turns a longer one into
  `/profile/`).
- `oidc/authorize.go`: `state` ≤ 512, `nonce` ≤ 255, the canonical request ≤ 2048
  (`maxCanonical`).
- `directory/clients.go`: `maxSlug` 64 (a client's `client_id`), `maxURILen` 512 (redirect and
  post-logout URIs), at most 20 URIs.
- `auth/passkeys.go`: `MaxPasskeys` 20 per user; `CheckPasskeyName`.

What is missing is a limit on the *input* side of the sign-in paths: the name typed at `/login` and
`/password/forgot`, the password *checked* (as opposed to set), the codes, the link tokens, the passkey
answer, and the parameters of RP-initiated logout.

## Goals / Non-Goals

**Goals**

- No form post can make the idp read more than a small fixed amount, or keep any part of it.
- No value longer than anything the idp could accept is looked up, folded, hashed, used as a throttle
  key, or shown back.
- Oversized input is not a new kind of answer: each form answers it as it answers bad input today.
- The existing caps of the JSON APIs and the OIDC endpoints become spec.

**Non-goals**

- Request header size and read timeouts. `http.Server.MaxHeaderBytes` (1 MiB by default) bounds every
  query string and cookie; lowering it, and adding `ReadTimeout`, is finding P9's change.
- Logging or auditing refused sign-ins (finding V1).
- A general limit on GET query parameters. The ones that reach a lookup are covered anyway: the link
  tokens of `GET /password/reset`, `/signup/verify` and `/login/email/verify` by Decision 4's checks in
  `auth`, every `client_id` by Decision 5's choke point, and the authorization request by its existing
  bounds.

## Decisions

### 1. One body cap for every form post: 64 KiB

The owner's first guess was "~1 KiB", then "likely 8 KiB", with the instruction to size the cap to the
largest legitimate form and round up. The arithmetic decides against 8 KiB.

**How a form is encoded.** `application/x-www-form-urlencoded` keeps `A–Z a–z 0–9 - . _ ~` as they are,
turns a space into `+`, and writes every other byte as `%XX`, three bytes. A character outside ASCII
is first written as its UTF-8 bytes (two to four), so a four-byte character (an emoji, a rare CJK
ideograph) becomes 12 bytes on the wire. A 1024-character password of such characters — which the
password rules allow — is 1024 × 4 × 3 = **12 288 bytes**.

**The largest forms, worst case under the server's own rules:**

| form | field | worst case | bytes on the wire |
|---|---|---|---|
| `/signup` | `new` | 1024 chars × 4 B × 3 | 12 288 |
| | `repeat` | same | 12 288 |
| | `email` | 254 chars × 4 B × 3 (an internationalised address) | 3 048 |
| | `display_name` | 128 × 4 × 3 | 1 536 |
| | `username` | 64 × 4 × 3 | 768 |
| | `return` | 2048 bytes, every one percent-encoded | 6 144 |
| | names, `=` and `&` | | ~60 |
| | **total** | | **~36 100 (35.3 KiB)** |
| `/login/mfa` (passkey) | `state` | see below | ~49 300 |
| | `credential` | see below | ~6 300 |
| | `method` and the rest | | ~40 |
| | **total** | | **~55 700 (54.4 KiB)** |
| `/password/reset` | `new` + `repeat` + `token` | 2 × 12 288 + 43 | ~24 650 |
| `/login` | `password` + `login` + `return` | 12 288 + 3 048 + 6 144 | ~21 500 |

**The passkey state.** The second-factor passkey form carries `state`, the request options the idp
issued, **sealed** — serialised to JSON and encrypted with authentication by `kek.Keyring.Seal`
(`backend/internal/kek/kek.go`), so the idp can trust it when it comes back without storing it. For
`/login/mfa` it holds go-webauthn's `SessionData`, which includes the ids of every passkey of the user
(`BeginLogin` in `auth/pending.go`). A user may have 20 passkeys (`MaxPasskeys`); WebAuthn allows a
credential id of up to 1023 bytes. Worst case:

```
20 ids × base64(1023 B) = 20 × 1 364 chars             ≈ 27 300
+ challenge, user id, rp id, expiry, user verification ≈    300   → SessionData JSON ≈ 27 600
Seal: envelope{V: <JSON as base64>, Exp}               × 4/3   ≈ 36 900
Encrypt: nonce + ciphertext + tag, base64url           × 4/3   ≈ 49 250, plus the key id
```

Base64url characters pass form encoding unchanged, so ~49 300 bytes on the wire. Typical: two
passkeys with 16-byte ids, under 1 KiB.

**The passkey answer.** `credential` is `JSON.stringify(credential.toJSON())`: `id` and `rawId` (the
credential id, base64url, up to 1 364 characters each), `response.clientDataJSON` (~250 bytes raw,
~350 base64url), `response.authenticatorData` (37 bytes plus any extensions, generously 500),
`response.signature` (an RSA-4096 signature is 512 bytes, 683 base64url), `response.userHandle` (up to
64 bytes, 86), `type`, `authenticatorAttachment`, `clientExtensionResults`. About 5 KB of JSON at
worst; its ~80 `{ } " : ,` become `%XX`, ~6 300 bytes on the wire.

So the largest legitimate form is ~54.4 KiB, the next ~35.3 KiB. Rounded up to the next power of two:
**64 KiB** — which is also the value of the two caps that already exist, so the binary has one number
for "a request body that is not an image".

Rejected:

- **8 KiB** (the owner's guess). Refuses a sign-up with a 1024-character password of anything but
  ASCII letters and digits (even all-ASCII punctuation is 3 × 1024 × 2 = 6 KiB for the two fields), a
  login with a long non-Latin password, and the second-factor passkey answer of a user with several
  passkeys with long ids. A body over the cap reads as an empty form (Decision 2), so such a user would
  be told "Wrong username or password" with no way to see why.
- **32 KiB**. Below the sign-up worst case and the passkey worst case.
- **A cap per form** (8 KiB for `/password/forgot`, 64 KiB for `/login/mfa` …). A table of numbers to
  keep in step with every template, for no protection a reviewer could name: what made P2 dangerous
  is that the input was *kept*, and Decisions 3–5 stop that for every field whatever the body cap. The
  difference between 8 KiB and 64 KiB read and dropped per request is noise beside one Argon2id run
  (19 MiB of memory).

The arithmetic goes into a test (tasks 2.6): it builds the worst-case `/login/mfa` passkey form and the
worst-case `/signup` form and checks both fit under the cap, so raising `MaxPasskeys` or the password
maximum later fails a test rather than a user.

### 2. Where the cap sits, and what an over-cap body becomes

`handler.page` and `handler.plain` do, for every request with a body, before anything else:

```go
r.Body = http.MaxBytesReader(w, r.Body, maxFormBody) // 64 << 10
_ = r.ParseForm()
```

`ParseForm` reads the body through the limit. When the body is longer, the read fails and `r.PostForm`
stays **empty** — `net/http` drops the partial form on a read error — and `MaxBytesReader` tells the
server to close the connection after the response, so the rest of the body is never read. Every handler
then sees a form without fields, and each already answers that as bad input:

| form | empty form today | answer |
|---|---|---|
| `/login` | empty name and password | 401 "Wrong username or password." (Decision 3: counted on the address, one dummy Argon2id run) |
| `/login/passkey` | no state | 401 "This passkey could not be used to sign in." |
| `/login/mfa` | no method | 401 "That code or passkey was not accepted.", counted |
| `/login/email` | no code | 401 "Enter the code from the message, or follow its link." (not counted, as today) |
| `/login/email/verify`, `/signup/verify` | no token | invalid link page |
| `/password/reset` | no passwords | the form again: "The password must be at least 6 characters long." |
| `/password/forgot` | no name | "If the account exists, an email is on its way." |
| `/signup` | no fields | the form with "Required." at the username |
| `/logout`, `/oauth2/logout` (signed in) | no `csrf` | 403 "This form has expired. Reload the page and try again." |

That is exactly the owner's "answered like any other invalid input", with no new code path per form.

Rejected:

- **A 413 page.** A new template and status that a browser user never sees for any other reason; and
  for `/login` a response different from a failed sign-in, which the owner ruled out.
- **`http.MaxBytesHandler` around the whole mux** (the finding's suggestion, one line in
  `server.New`). It would cap the avatar (256 KiB) and theme image (2 MiB) uploads too, which must keep
  their limits; carving them out again costs more than the two wrapper lines.
- **Capping in each handler.** Twelve places to remember, and the next form forgets.

The cap also covers what the wrappers do before the handler: `pageClient` (`web/theme.go`) reads
`client_id` and `return` with `r.FormValue` to pick the page's theme.

### 3. Sign-in: an over-long name or password is a wrong password

`auth.Service.Login` gets, before the throttle:

```go
acct := "login:" + db.Key(login)
if login == "" || utf8.RuneCountInString(login) > directory.MaxLogin ||
	utf8.RuneCountInString(password) > MaxPasswordLen {
	acct, login, password = "", "", "" // counted on the address only; nothing looked up
}
```

and then runs the ordinary path: `throttle.Attempt(acct, addr)` (an empty key is not counted, see
`Throttle.Attempt`), `UserByLogin("")` finds nobody, `hasher.Verify(ctx, "", "")` runs the one dummy
Argon2id verification against `Hasher.dummy` that every unknown name already costs, and the result is
`ErrBadCredentials` → 401 "Wrong username or password.". The order matters: `db.Key` is computed only
for an accepted name (in the real code the check comes first).

`directory.MaxLogin` is `MaxEmail` (254): a sign-in name is a username (≤ 64) or an address (≤ 254),
so nothing longer can name a user.

**The owner's two sentences, read together.** "Every text field … refused before any lookup or hash"
and "for sign-in: same response and timing class as a failed sign-in". The dummy Argon2id run is a
hash, but not of the oversized input: it hashes the empty string against a fixed dummy, exactly what a
sign-in for an unknown name does today. The oversized value is never folded (`db.Key`), never sent to
the database, never fed to HMAC or Argon2id, never kept. So both sentences hold.

**Why the dummy run at all**, when a 300-character name cannot be an account and saying so quickly
would leak nothing? Because a fast path is a distinguishable path: a client could tell "the idp
considered my input" from "the idp refused it by length", and a later change to the length rules could
quietly turn that into an oracle. Keeping one failure shape is cheaper to reason about than proving a
second one harmless. The CPU cost is the cost of any failed sign-in, and the attempt is counted on the
address like one.

**The empty name** joins the over-long one on the address only. Today every attempt with an empty name
counts on the one shared account key `"login:"`; nobody can sign in with an empty name, so that key
only ever slows down… other people's empty-name posts, including the over-cap bodies of Decision 2.

**Before and after, for the reproduction's attacker** (14 admitted attempts per address in 15
minutes):

| | per attempt kept | per address | ten addresses |
|---|---|---|---|
| before | 10 MiB key | ~140 MiB | ~1.4 GB |
| after | nothing (no account key); the address counter exists anyway | one counter, ~100 B | ~1 KB |

The largest account key that can still be stored is `"login:"` plus a 254-character name of four-byte
characters: ~1 KB.

Rejected:

- **Hashing the throttle key** (`"login:" + sha256(db.Key(login))`, the finding's alternative). Bounds
  the key but still folds 64 KiB of input on every attempt and still sends it to the database; with a
  maximum in place it is a second mechanism for a solved problem.
- **A fast refusal** (no Argon2id run). See above.
- **Counting an over-long name nowhere.** It would make over-long posts a free way to probe whether
  the address is throttled; counting it on the address, like any failed sign-in, keeps the address
  throttle honest.

### 4. Every field's maximum, and where it is checked

Characters are counted as the directory and password rules count them: Unicode code points
(`utf8.RuneCountInString`), so a 254-character internationalised address is not refused for being
600 bytes. On a body of at most 64 KiB the count costs microseconds.

| field (forms) | maximum | source | checked in | over the maximum |
|---|---|---|---|---|
| `login` (`/login`) | 254 | `directory.MaxLogin` = `MaxEmail` | `auth.Login` | Decision 3 |
| `login` (`/password/forgot`) | 254 | same | `auth.RequestReset`, before the background job is queued | same answer as today, no job, counted on the address as today |
| `password` (`/login`) | 1024 | `MaxPasswordLen` | `auth.Login` | Decision 3 |
| `password` (`/signup/verify`) | 1024 | same | `auth.CompleteSignUp`, after the throttle | wrong password: the form again, counted |
| `new`, `repeat` (`/password/reset`, `/signup`) | 1024 | same | `CheckNew` (exists) before any hash; `repeat` only compared | "The password must be at most 1024 characters long." / "differ" |
| `username` (`/signup`) | 64 | `MaxUsername` | `directory.ValidateUserInput` (exists) | "Too long." at the field |
| `email` (`/signup`) | 254 | `MaxEmail` | `auth.RequestSignUp` chooses the throttle key; `ValidateUserInput` refuses | "Too long." at the field; counted on the address only |
| `display_name` (`/signup`) | 128 | `MaxName` | `ValidateUserInput` (exists) | "Too long." at the field |
| `code` (`/login/mfa`, `/login/email`) | 32 | new `auth.maxCode` | `SecondFactor`, `VerifyCode`, after the throttle | wrong code, counted; no TOTP secret or recovery code read, no HMAC |
| `token` (`/password/reset`, `/login/email/verify`, and their GETs) | 100 | exists: `validReset`, `validVerification` (`len(token) > 100`) | unchanged | invalid link; no SHA-256, no query |
| `token` (`/signup/verify`, and its GET) | exactly 43 | exists: `openSignUp` (`signupTokenLen`) | unchanged | invalid link; no SHA-256, no query |
| `credential` (`/login/passkey`, `/login/mfa`) | 16 KiB | new `auth.maxCredential` | `PasskeyLogin`, `checkPasskey`, before parsing | "not accepted", counted as today |
| `state` (`/login/passkey`, `/login/mfa`) | the body cap | Decision 6 | — | — |
| `method` (`/login/mfa`) | — | an enumeration: anything but `totp`, `recovery`, `passkey` is no method | exists | wrong code |
| `return` (`/login`, `/login/passkey`, `/signup`) | 2048 | `maxReturn` (exists) | `safeReturn` | `/profile/` |
| `csrf` (`/logout`, `/oauth2/logout`) | — | compared with `hmac.Equal`, never looked up | exists | 403 |
| `client_id` (`/oauth2/logout`) | 64 | `maxSlug` | `rpLogout`, and Decision 5 | error page (Decision 7) |
| `post_logout_redirect_uri` | 512 | `maxURILen` | `rpLogout` | error page |
| `state` (`/oauth2/logout`) | 512 | as the authorization request's `state` | `rpLogout` | error page |
| `id_token_hint` | the body cap / header limit | Decision 6 | — | — |

**Why the new numbers.** A TOTP code is 6 digits, typed as `123 456`; a recovery code is 10 letters
and digits shown as `abcde-fghij` and accepted with any spaces and hyphens (`normaliseCode`); an email
code is 6 digits. 32 leaves room for any reasonable paste and is far below anything worth hashing. Link
tokens are 32 random bytes in base64url (`newToken`, 43 characters); the reset and verification lookups
already refuse anything over 100 and the sign-up lookup anything but 43, so the tokens need no change —
the spec now states the 100 as the rule, which the stricter sign-up check satisfies. 16 KiB is about
three times the worst passkey answer of Decision 1.

Rejected: **exact lengths for codes** (exactly 6 digits, exactly 10 letters). Exact matching couples the
limit to today's formats and to how forgiving the code input is, and buys nothing over a maximum: a
shorter value is already rejected by the comparison. Rejected as well: **unifying the token checks** to
one new constant — three working checks would change for no gain.

**Why in `auth` and not in the web layer.** The service functions are where throttle keys are built,
users looked up and values hashed — the things the owner's rule guards. A check there also covers the
GET handlers that pass a token to the same functions (`resetForm` → `ValidResetToken`,
`signupVerifyForm` → `OpenSignUp`, `emailVerifyForm` → `ValidVerifyToken`) and any future caller.
Rejected: **a table of field maxima per route in `web`**, checked in the wrapper. It would duplicate
the directory's limits, could not see GET query values without growing further, and would leave the
service functions trusting their callers.

### 5. Two choke points in the directory

- `directory.UserByLogin` returns `ErrNotFound` without a query for a name over `MaxLogin`.
  Callers: `auth.Login` (already guarded, Decision 3), the background job of `RequestReset`, the
  username check of `RequestSignUp` (after validation).
- `directory.ClientBySlug` returns `ErrNotFound` without a query for a `client_id` over `maxSlug`
  (64). Callers: the token endpoint's client authentication (where `client_id` may come from the
  `Authorization: Basic` header, outside any body cap), the authorization request, `rpLogout`, and
  `PageSettings` behind `pageTheme` — every page's theme lookup, fed from the query or form by
  `pageClient`.

Both are one comparison each and close the class for every caller present and future. The limits are
exported from `directory/validate.go` (`MaxName`, `MaxUsername`, `MaxEmail`, `MaxLogin`) so that `auth`
and `web` use the same numbers; `maxSlug` stays where it is.

### 6. Values with no maximum of their own: sealed state and ID token hints

The owner's rule says every text field gets an explicit maximum. Two fields get the body cap and
nothing smaller, recorded here as a deliberate deviation:

- **The passkey `state`.** Its worst case is ~49 KB (Decision 1) and its size depends on the user's
  passkeys; any smaller maximum would refuse a legitimate state, any larger one is the body cap. It is
  opened by `Keyring.Open` — one AES-GCM authentication over at most 64 KiB, failing on any byte the idp
  did not produce — before anything is looked up. Nothing is kept.
- **`id_token_hint`** of RP-initiated logout. It is an ID token the idp signed; its size depends on the
  user's `groups` claim (`oidc/claims.go`: up to every group the client lists, names up to 128
  characters each), so the idp cannot promise a bound short of "what it issued". It is checked by RS256
  signature verification (`LogoutHint` → `verifyToken`) before any lookup. On `GET` it is bounded by
  `net/http`'s 1 MiB header limit (finding P9 may lower that).

Rejected: **a fixed 16 KiB for the hint.** It would make a user with many groups unable to sign out of
an application that sends a hint — a failure the idp itself causes.

### 7. Nothing oversized is shown back

The pages that show input back today:

- **The 401 sign-in page** fills the name field with `Login: login` (`pages.go`). It now shows the name
  only when it is within `MaxLogin`, otherwise an empty field — the user's next attempt is typed fresh
  anyway.
- **The sign-up form shown again** keeps `username`, `email`, `display_name` (`signup.go`,
  `signupView`). Each is now kept only when within its maximum. Because `ValidateUserInput` stops at the
  first refusal, a refused short username can come with an over-long address that was never looked at;
  the rule is per field, not per refusal, so that address is dropped too.
- **The sign-out confirmation of `/oauth2/logout`** writes `client_id`, `post_logout_redirect_uri`,
  `state` and `id_token_hint` into hidden fields. Today a `client_id` is echoed even when no hint
  checked it (`GET /oauth2/logout?client_id=<anything>` from a signed-in browser). With the maxima of
  Decision 4 checked first in `rpLogout`, an over-long `client_id`, URI or `state` gets the existing
  "This sign-out link is invalid." page with status 400, in the default theme (`client: new(string)`),
  and nothing is written back. The hint was verified, so it is the idp's own token.

Everything else a page shows is either the idp's own text, a value that was checked (the masked address
of `/login/email`, the address in "We sent a link to …" after the sign-up form validated it, a token
that `ValidResetToken` accepted), or a return target through `safeReturn`.

### 8. The JSON APIs: same 64 KiB, answered 413

`web.decode` keeps `http.MaxBytesReader(w, r.Body, maxJSON)` with `maxJSON` 64 KiB and learns one case:

```go
var mbe *http.MaxBytesError
if errors.As(err, &mbe) {
	apiError(w, http.StatusRequestEntityTooLarge, "too_large", "the body must be at most 64 KiB", "")
	return false
}
```

Why 64 KiB stays: the largest legitimate JSON body is the passkey registration of `POST
/api/me/mfa/passkeys`, whose attestation can carry a certificate chain (a TPM attestation: a few KiB,
base64 in JSON), plus a sealed state like Decision 1's; the theme `PATCH` with a 500-character message
and the ACL and membership bodies are far smaller. 64 KiB covers all of them; lowering it would save
nothing measurable.

Why **413** and not today's 400: the avatar and theme uploads already answer a too-large body with 413
`too_large` (`me.go` `putAvatar`, `admin_theme.go`), and the apps show the code's message. One answer
for "too large" across the API; "malformed JSON" for a body that is too large was simply wrong.

The text fields inside JSON bodies already go through the directory's rules (`PATCH /api/me`,
`PATCH /api/objects/{id}` …) or `CheckPasskeyName`, `CheckNew`. One gap: the **current password** of
`POST /api/me/password` goes to `hasher.Verify` at any length. `auth.ChangePassword` now treats one over
1024 characters as wrong: counted by the throttle as today, then refused before `storedHash` reads the
row. Timing is not a concern there (the caller is signed in and knows their own account exists).

**The OIDC endpoints** keep `maxForm` (64 KiB) and their answer, 400 `invalid_request`: RFC 6749 §5.2
fixes the token endpoint's error codes, and a client library expects one of them; there is no "too
large". The spec now says so. `POST /oauth2/userinfo` never reads its body (the token comes in the
`Authorization` header), so it needs no cap: `net/http` discards at most 256 KiB of an unread body and
then closes the connection.

### 9. No setting

The cap and the maxima are constants. An operator has no legitimate reason to accept a 100 KiB sign-in
form, and every new setting is one more thing to document and get wrong. A proxy in front may set its
own body limit, but not below 64 KiB on the idp's routes (Decision 1's forms need up to ~54 KiB), and
not below the image limits on the upload routes.

Rejected: **an `IDP_MAX_FORM_BODY` setting.** Nobody could set it lower without breaking Decision 1's
forms, and setting it higher protects nothing.

## Risks / Trade-offs

- **The passkey worst case is close to the cap** (~54 KiB of 64). It needs 20 passkeys, all with
  credential ids near the 1023-byte maximum — authenticators in use today produce 16 to 64 bytes, a few
  security keys up to ~128. The test of Decision 1 pins the arithmetic, so raising `MaxPasskeys` must
  revisit the cap.
- **An over-cap body reads as an empty form**, so a user who somehow produced one sees an ordinary
  "wrong" message, not "too long". No browser form of the idp can produce one within the field
  maxima (the HTML `maxlength` attributes are stricter still), so the only way there is a hand-built
  request.
- **A password over 1024 characters stops working at sign-in.** None can be stored (Context: every
  write path runs `CheckNew`), so this affects nobody.
- **Per-field maxima live in three packages** (`directory`, `auth`, `web`). They are named constants
  with one meaning each, and Decision 5 exports the directory's so that the others do not copy numbers.

## Migration Plan

Nothing to migrate: no schema, no setting. A deployment upgrades the binary. Rollback is the previous
image; nothing is stored differently.

## Open Questions

None. The detail the owner's decisions left open — the size of the cap, the maxima of codes, tokens and
the passkey answer, what an over-cap body becomes, where the checks live — is decided above.
