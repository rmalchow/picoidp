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
parse error. It is worse for a body sent as `multipart/form-data` (the encoding a browser uses for
file uploads; no template of the idp uses it, but a hand-built request may): `PostFormValue` then
calls `ParseMultipartForm(32 MiB)`, which keeps up to 32 MiB of parts in memory and writes larger file
parts to **temporary files on disk** for the duration of the request. Nothing else bounds the body: there is no `http.MaxBytesReader` on these routes, the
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
| `/login/mfa` (passkey) | `state` | see below | ~36 950 |
| | `credential` | see below | ~6 300 |
| | `method` and the rest | | ~40 |
| | **total** | | **~43 300 (42.3 KiB)** |
| `/password/reset` | `new` + `repeat` + `token` | 2 × 12 288 + 43 | ~24 650 |
| `/login` | `password` + `login` + `return` | 12 288 + 3 048 + 6 144 | ~21 500 |

**The passkey state.** The second-factor passkey form carries `state`, the request options the idp
issued, **sealed** — serialised to JSON and encrypted with authentication by `kek.Keyring.Seal`
(`backend/internal/kek/kek.go`), so the idp can trust it when it comes back without storing it. For
`/login/mfa` it holds go-webauthn's `SessionData`, which includes the ids of every passkey of the user
(`BeginLogin` in `auth/pending.go`). A user may have 20 passkeys (`MaxPasskeys`); WebAuthn allows a
credential id of up to 1023 bytes. Worst case:

```
20 ids × base64(1023 B) = 20 × 1 364 chars, quoted     ≈ 27 340
+ challenge, user id, rp id, expiry, user verification ≈    300   → SessionData JSON ≈ 27 650
Seal: envelope{"v": <the JSON, raw>, "exp": …}         +     20   ≈ 27 670
Encrypt: nonce + ciphertext + tag (28 B), base64url    × 4/3   ≈ 36 930, plus the key id
```

(`envelope.V` is a `json.RawMessage`, so the inner JSON is embedded as it is, not base64-encoded a
second time — the first draft of this design counted a second × 4/3 there and arrived at ~49 KB.)
Base64url characters pass form encoding unchanged, so ~36 950 bytes on the wire. Typical: two
passkeys with 16-byte ids, under 1 KiB.

**The passkey answer.** `credential` is `JSON.stringify(credential.toJSON())`: `id` and `rawId` (the
credential id, base64url, up to 1 364 characters each), `response.clientDataJSON` (~250 bytes raw,
~350 base64url), `response.authenticatorData` (37 bytes plus any extensions, generously 500),
`response.signature` (an RSA-4096 signature is 512 bytes, 683 base64url), `response.userHandle` (up to
64 bytes, 86), `type`, `authenticatorAttachment`, `clientExtensionResults`. About 5 KB of JSON at
worst; its ~80 `{ } " : ,` become `%XX`, ~6 300 bytes on the wire.

So the largest legitimate form is ~42.3 KiB, the next ~35.3 KiB. (Measured during implementation by
the end-to-end tests below: the worst-case `/login/mfa` form of `authtest.SoftKey` answers is 40 274
bytes, ~39.3 KiB — the estimate above is generous on the passkey answer, whose P-256 signature is
~70 bytes rather than RSA's 512. The worst-case `/signup` form, with an internationalised address the
directory accepts, is above 32 KiB, as estimated.) Rounded up to the next power of two:
**64 KiB** — which is also the value of the two caps that already exist, so the binary has one number
for "a request body that is not an image".

Rejected:

- **8 KiB** (the owner's guess). Refuses a sign-up with a 1024-character password of anything but
  ASCII letters and digits (even all-ASCII punctuation is 3 × 1024 × 2 = 6 KiB for the two fields), a
  login with a long non-Latin password, and the second-factor passkey answer of a user with several
  passkeys with long ids. A body over the cap reads as an empty form (Decision 2), so such a user would
  be told "Wrong username or password" with no way to see why.
- **32 KiB**. Below the sign-up worst case and the passkey worst case.
- **48 KiB** (the smallest multiple of 16 KiB above 42.3 KiB). Leaves ~6 KiB of headroom on the
  passkey form for a later rule change, and a third number beside the existing 64 KiB caps; the
  saving per refused request is irrelevant (see "a cap per form").
- **A cap per form** (8 KiB for `/password/forgot`, 64 KiB for `/login/mfa` …). A table of numbers to
  keep in step with every template, for no protection a reviewer could name: what made P2 dangerous
  is that the input was *kept*, and Decisions 3–5 stop that for every field whatever the body cap. The
  difference between 8 KiB and 64 KiB read and dropped per request is noise beside one Argon2id run
  (19 MiB of memory).

The arithmetic goes into tests (tasks 2.6 and 3.5): the passkey worst case end to end — a user with 20
passkeys of the test authenticator `authtest.SoftKey`, each with a 1023-byte credential id, answers
`/login/mfa` through the real mux and is signed in — and the worst-case `/signup` form, built and
posted, reaching the sign-up logic rather than an empty form. Raising `MaxPasskeys` or the password
maximum later then fails a test rather than a user.

### 2. Where the cap sits, and what an over-cap body becomes

`handler.page` and `handler.plain` do, for every request with a body, before anything else:

```go
r.Body = http.MaxBytesReader(w, r.Body, maxFormBody) // 64 << 10
_ = r.ParseForm()
```

`ParseForm` reads the body through the limit. When the body is longer, the read fails and `r.PostForm`
stays **empty** — `net/http` drops the partial form on a read error — and `MaxBytesReader` tells the
server to close the connection after the response, so the rest of the body is never read.

**A body that is not form-encoded** becomes an empty form as well. `ParseForm` parses only
`application/x-www-form-urlencoded`; for `multipart/form-data` or any other type it reads nothing and
leaves `r.PostForm` an empty map. Because `r.PostForm` is then no longer `nil`, a later
`r.PostFormValue` does not fall back to `ParseMultipartForm` either, so the temporary files of Context
can no longer be produced. A worked example: `curl -F login=alice -F password=… /login` (curl's `-F`
sends multipart) is answered today like a form post and signs alice in; after the change it is a
sign-in with an empty name, 401. No template uses `enctype="multipart/form-data"`, so no browser form
is affected.

Every handler then sees a form without fields, and each already answers that as bad input:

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
- **Parsing multipart under the cap** (`r.ParseMultipartForm` after `MaxBytesReader`). Bounded, but it
  keeps a parser and a code path alive for an encoding no page of the idp sends.

The cap also covers what the wrappers do before the handler: `pageClient` (`web/theme.go`) reads
`client_id` and `return` with `r.FormValue` to pick the page's theme.

### 3. Sign-in: an over-long name or password is a wrong password

`auth.Service.Login` gets, before the throttle:

```go
acct := ""
if login != "" && utf8.RuneCountInString(login) <= directory.MaxLogin {
	acct = "login:" + db.Key(login) // folded only once known to be short enough
} else {
	login = "" // empty or over-long: counted on the address only
}
if utf8.RuneCountInString(password) > MaxPasswordLen {
	login, password = "", "" // nothing looked up, nothing of it hashed
}
```

and then runs the ordinary path: `throttle.Attempt(acct, addr)` (an empty key is not counted, see
`Throttle.Attempt`), `UserByLogin("")` answers not-found **without a query** (Decision 5),
`hasher.Verify(ctx, "", "")` runs the one dummy Argon2id verification against `Hasher.dummy` that
every unknown name already costs, and the result is `ErrBadCredentials` → 401 "Wrong username or
password.". `db.Key` is computed only for a name already known to be within `MaxLogin`.

**The two cases are not alike for the throttle.** An over-long or empty *name* has no account key:
nothing that long names an account, and keying on it is the bug. An over-long *password* typed with
an ordinary name keeps that name's key (`"login:alice"`), bounded by the name's maximum, and is counted
on it like any wrong password. Two-client walkthrough, after five wrong passwords for `alice` within a
second:

| next attempt | first draft (password blanks the key) | now |
|---|---|---|
| `alice` + an ordinary wrong password | 429 | 429 |
| `alice` + a 2000-character password | 401, counted on the address only | 429 |

The first draft gave a different answer to the two, contradicting "same response as a wrong password"
and the throttle requirement, which exempts only an empty or over-long *name* from the account count.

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

**What "comparable time" means here.** An unknown short name costs one indexed `SELECT` (well under a
millisecond on any of the three databases) plus the dummy Argon2id run (tens of milliseconds, 19 MiB);
an over-long name costs the Argon2id run alone. The difference is the same order as the existing one
between an unknown name and a known one (which adds the `storedHash` read), far below the jitter of a
network round trip, and it tells the client only that its input was over-long — which it knows.

**The empty name** joins the over-long one on the address only. Today every attempt with an empty name
counts on the one shared account key `"login:"`; nobody can sign in with an empty name, so that key
only ever slows down… other people's empty-name posts, including the over-cap bodies of Decision 2.
The sign-up form gets the same rule for its address (Decision 4): today every sign-up post with an
empty `email` counts on the one key `"signup:"`, so five over-cap or empty sign-up posts from anyone
would answer the next empty-address post from anyone with 429 instead of "Required.".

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
| `login` (`/password/forgot`) | 254 | same | `auth.RequestReset`, before the background job is queued; `UserByLogin` as well (Decision 5) | same answer as today, no job, counted on the address as today |
| `password` (`/login`) | 1024 | `MaxPasswordLen` | `auth.Login` | Decision 3: a wrong password, counted on the name's key |
| `password` (`/signup/verify`) | 1024 | same | `auth.CompleteSignUp`, after the throttle | wrong password: the form again, counted |
| `new`, `repeat` (`/password/reset`, `/signup`) | 1024 | same | `CheckNew` (exists) before any hash; `repeat` only compared | "The password must be at most 1024 characters long." / "differ" |
| `username` (`/signup`) | 64 | `MaxUsername` | `directory.ValidateUserInput` (exists) | "Too long." at the field |
| `email` (`/signup`) | 254 | `MaxEmail` | `auth.RequestSignUp` chooses the throttle key (empty or over-long: none); `ValidateUserInput` refuses | "Too long." (or "Required.") at the field; counted on the address only |
| `display_name` (`/signup`) | 128 | `MaxName` | `ValidateUserInput` (exists) | "Too long." at the field |
| `code` (`/login/mfa`, `/login/email`) | 32 | new `auth.maxCode` | `SecondFactor`, `VerifyCode`, after the throttle | wrong code, counted; no TOTP secret or recovery code read, no HMAC |
| `token` (`/password/reset`, `/login/email/verify`, and their GETs) | 100 | exists: `validReset`, `validVerification` (`len(token) > 100`), the literal becoming `auth.MaxLinkToken` | unchanged; and `web.reset` before it shows the form again (Decision 7) | invalid link; no SHA-256, no query |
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
already refuse anything over 100 and the sign-up lookup anything but 43, so the token checks need no
change. 16 KiB is about three times the worst passkey answer of Decision 1.

**What the spec says, and what stays here.** The requirement "Form request limits" states the rule —
every field has a maximum no shorter than its longest legitimate value; a field the directory or
password rules bound has that bound; a sign-in name has an email address's; a sealed or signed value
has the body cap — and its scenarios use values far over any maximum (a 300-character name, a
1 000-character code or token). The numbers 32, 100 and 16 KiB are this design's choice under that
rule, not spec: the first draft listed them in the requirement, which is the enumeration of
particulars the spec register avoids, and would have made a later tightening (say codes to 16) a spec
change for no behaviour anyone relies on.

Rejected: **exact lengths for codes** (exactly 6 digits, exactly 10 letters). Exact matching couples the
limit to today's formats and to how forgiving the code input is, and buys nothing over a maximum: a
shorter value is already rejected by the comparison. Rejected as well: **unifying all token checks**
into one rule — the sign-up link's exact-43 check is stricter and stays. The two literal `100`s of
`validReset` and `validVerification` do become one exported constant, `auth.MaxLinkToken`, because the
web layer now needs the same number (Decision 7's reset form); a third copy of the literal is what
the constant prevents.

**Why in `auth` and not in the web layer.** The service functions are where throttle keys are built,
users looked up and values hashed — the things the owner's rule guards. A check there also covers the
GET handlers that pass a token to the same functions (`resetForm` → `ValidResetToken`,
`signupVerifyForm` → `OpenSignUp`, `emailVerifyForm` → `ValidVerifyToken`) and any future caller.
Rejected: **a table of field maxima per route in `web`**, checked in the wrapper. It would duplicate
the directory's limits, could not see GET query values without growing further, and would leave the
service functions trusting their callers.

### 5. Choke points in the directory

- `directory.UserByLogin` returns `ErrNotFound` without a query for an empty name or one over
  `MaxLogin`. Callers: `auth.Login` (which hands it `""` for every refused name or password,
  Decision 3 — so the empty case must not reach the database either, or "no user is looked up" would
  be false), the background job of `RequestReset`, the username check of `RequestSignUp` (after
  validation).
- `directory.ClientBySlug` returns `ErrNotFound` without a query for an empty `client_id` or one over
  `MaxSlug` (64). Callers: the token endpoint's client authentication (where `client_id` may come from the
  `Authorization: Basic` header, outside any body cap), the authorization request and `rpLogout`.
- `directory.PageSettings`, behind `pageTheme` — every page's theme lookup, fed from the query or form
  by `pageClient` — does not go through `ClientBySlug`: it reads the default's and the client's
  settings in one statement with a `slug = ?` subquery. It gets the same check of its own: a
  `client_id` over `MaxSlug` is read as `""`, the default's settings alone. Found in verification:
  `GET /oauth2/authorize?client_id=` followed by 10 000 characters, or a `return` target of up to
  2048 bytes naming such a client on `/login`, sent the whole value to the database as the
  subquery's parameter. Rejected: routing `PageSettings` through `ClientBySlug` first — a second
  query on every page, to answer a question the length alone answers.
- All three also answer "not found" without a query for a value that is not valid UTF-8 or holds a NUL
  byte (`unstorable` in `directory/validate.go`). Found in verification, a dialect difference:
  PostgreSQL refuses such a parameter outright (`invalid byte sequence for encoding "UTF8": 0x00`,
  SQLSTATE 22021), so `POST /login` with `login=alice%00` and alice's password was a **500** on
  PostgreSQL and a 401 on SQLite and MariaDB — contradicting "every failure produces the same
  response". No stored name can hold such bytes: the directory's rules already refuse them ("not
  valid UTF-8", and NUL is a control character). Rejected: stripping or replacing the bytes before
  the lookup — `alice%00` would then sign alice in, a second spelling of her name.

Both are one comparison each and close the class for every caller present and future. The limits are
exported so that `auth` and `web` use the same numbers rather than copies: `MaxName`, `MaxUsername`,
`MaxEmail` and the new `MaxLogin` from `directory/validate.go`, `MaxSlug` and `MaxURILen` from
`directory/clients.go` (the post-logout URI bound `rpLogout` needs), and the authorization request's
`state` bound, today the literal `512` in `oidc/authorize.go`, as `oidc.MaxState`.

### 6. Values with no maximum of their own: sealed state and ID token hints

The owner's rule says every text field gets an explicit maximum. Two fields get the body cap and
nothing smaller, recorded here as a deliberate deviation:

- **The passkey `state`.** Its worst case is ~37 KB (Decision 1) and its size depends on the user's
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

**The OIDC machine endpoints' parameters** (`POST /oauth2/token`, `/oauth2/revoke`,
`/oauth2/introspect`) are bounded by their 64 KiB body cap and get no per-field maxima either. None of
them becomes a throttle key (these endpoints have no throttle), none is shown back, and none reaches a
query or a hash at its own length: `client_id` stops at Decision 5's choke point; `code` is SHA-256
hashed and looked up by the fixed-size hash; `refresh_token` must be exactly 64 characters
(`parseRefreshToken`); `client_secret` is SHA-256 hashed and compared in constant time; `code_verifier`
is SHA-256 hashed and compared; `redirect_uri` and `scope` are compared with stored values; an
introspected access token is a JWT whose signature is checked against the cached signing keys before
any grant is read, and a revoked token must be a 64-character refresh token. Hashing 64 KiB with SHA-256 costs microseconds. Rejected: **per-parameter maxima on the token
endpoint** — a table of numbers for RFC 6749 parameters that would protect nothing the choke point and
the hashes do not already protect, and would need their own error answers.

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
- **The reset form shown again** (`pages.go` `reset`). When the two passwords differ, or `CheckNew`
  refuses the new one, the form is rendered again with `Token: token` in its hidden field — **before**
  the token was checked (`ResetPassword` runs `CheckNew` first; the mismatch is caught in the handler).
  So `POST /password/reset` with `token=<60 KiB>&new=a&repeat=b` echoes 60 KiB today, and would after
  the body cap. `reset` now answers a token over `auth.MaxLinkToken` with the invalid-link page before
  comparing the passwords, which is how the form answers an invalid token anyway. A shorter token that
  is merely wrong is still shown back on a mismatch, as today: it is within its maximum, and the next
  submission reports the link as invalid. (The review of this change found this case; the first draft
  listed the reset token among the "checked" values below.)

Everything else a page shows is either the idp's own text, a value that was checked (the masked address
of `/login/email`, the address in "We sent a link to …" after the sign-up form validated it, a token
that `ValidResetToken`, `ValidVerifyToken` or `OpenSignUp` accepted on a GET, the sign-up confirmation's
token after `openSignUp` accepted it), or a return target through `safeReturn`.

**No `maxlength` attributes are added to the templates.** The sign-in name, the sign-in password, the
forgot-password name, the sign-up confirmation password and the recovery code have none today, and
they stay without. HTML's `maxlength` counts UTF-16 code units, not the Unicode characters the server
counts: a password of 600 emoji is 600 characters to the idp (allowed, settable through
`POST /api/me/password`) but 1200 units to the browser, so `maxlength="1024"` on the sign-in password
would make its owner unable to type it. The server-side maxima are the rule; the page needs no second,
differently counted copy. (The existing `maxlength` on the sign-up and reset forms have that mismatch
for astral characters already; that is pre-existing and left alone here.) The golden pages therefore do
not change.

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
/api/me/mfa/passkeys`: a name (≤ 64 characters), the sealed registration state (go-webauthn's
registration `SessionData` carries no credential ids — the user's existing passkeys go into the
options' `excludeCredentials`, which the browser does not send back — so well under 1 KiB) and the
attestation response. The idp asks for no attestation (`PreferNoAttestation`), so browsers send the
`none` format without a certificate chain: authenticator data with the credential id (≤ 1023 bytes)
and public key, ~2 KiB base64url at worst. The theme `PATCH` with a 500-character message and the ACL
and membership bodies are smaller still. 64 KiB covers all of them with room to spare; lowering it
would save nothing measurable, and one number for every non-image body is simpler than two.

Why **413** and not today's 400: the avatar and theme uploads already answer a too-large body with 413
`too_large` (`me.go` `putAvatar`, `admin_theme.go`), and the apps show the code's message. One answer
for "too large" across the API; "malformed JSON" for a body that is too large was simply wrong.

The text fields inside JSON bodies already go through the directory's rules (`PATCH /api/me`,
`PATCH /api/objects/{id}` …) or `CheckPasskeyName`, `CheckNew`. One gap: the **current password** of
`POST /api/me/password` goes to `hasher.Verify` at any length. `auth.ChangePassword` now treats one over
1024 characters as wrong: counted by the throttle as today, then refused before `storedHash` reads the
row. Timing is not a concern there (the caller is signed in and knows their own account exists). The
other free-text values in JSON bodies reach no lookup, key or hash at their own length: the TOTP
enrolment `code` of `POST /api/me/mfa/totp` is compared digit by digit with codes computed from the
sealed seed (`matchStep`), and the sealed `state` and passkey `credential` are bounded like Decision 6's.

**The OIDC endpoints** keep `maxForm` (64 KiB) and their answer, 400 `invalid_request`: RFC 6749 §5.2
fixes the token endpoint's error codes, and a client library expects one of them; there is no "too
large". The spec now says so. `POST /oauth2/userinfo` never reads its body (the token comes in the
`Authorization` header), so it needs no cap: `net/http` discards at most 256 KiB of an unread body and
then closes the connection.

### 9. No setting

The cap and the maxima are constants. An operator has no legitimate reason to accept a 100 KiB sign-in
form, and every new setting is one more thing to document and get wrong. A proxy in front may set its
own body limit, but not below 64 KiB on the idp's routes (Decision 1's forms need up to ~43 KiB), and
not below the image limits on the upload routes.

Rejected: **an `IDP_MAX_FORM_BODY` setting.** Nobody could set it lower without breaking Decision 1's
forms, and setting it higher protects nothing.

## Risks / Trade-offs

- **The passkey worst case uses two thirds of the cap** (~42 KiB of 64). It needs 20 passkeys, all
  with credential ids near the 1023-byte maximum — authenticators in use today produce 16 to 64 bytes,
  a few security keys up to ~128. The end-to-end test of Decision 1 pins it, so raising `MaxPasskeys`
  (to ~30 at the worst-case id length) fails a test before it fails a user.
- **An over-cap body reads as an empty form**, so a user who somehow produced one sees an ordinary
  "wrong" message, not "too long". A browser form of the idp filled within the field maxima stays under
  the cap by Decision 1's arithmetic; a value over a field's maximum (say a 300-character name pasted
  into the sign-in form, which has no `maxlength`) is refused by that field's own rule with that
  form's ordinary message. Only a hand-built request reaches the cap.
- **Multipart posts to the pages stop working** (Decision 2). Nothing of the idp sends them; a script
  that signs in with `curl -F` must switch to `--data-urlencode`. Recorded so the behaviour change is
  not a surprise.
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
