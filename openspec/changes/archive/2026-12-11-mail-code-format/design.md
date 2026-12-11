## Context

A mail code is the one-time code the idp emails for three purposes: `sign-in` (no password, or "Forgot your
password?"), `confirm` (proving the address before an enrolment, and My profile's proof for a user holding no
second factor), and `second-factor` (the mail fallback after a password). Until now it was `%06d` of a random
number below 1 000 000, exactly like a TOTP code from an authenticator app. The stored form is an HMAC over
flow, user, purpose, address and code (`mailCodeHash` in `backend/internal/auth/codes.go`). At most five
entries are compared per code (`codeWrongMax`), and it lives ten minutes (`CodeTTL`).

## Decisions

### 1. Alphabet and length: 31 symbols, eight characters, a letter first

```
mailCodeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"   // 31 symbols
mailCodeLetters  = "abcdefghjkmnpqrstuvwxyz"            // 23 letters, for the first position
```

The alphabet leaves out `0` and `o` (read as each other), and `1`, `i` and `l` (likewise). It is lower case
only, because a code is read off a mail and typed on a phone, where switching case costs a key press. The
input is case-insensitive anyway (Decision 2), so `KP7M` works.

The first character is always a letter. That is what lets the page and the server tell a mistyped TOTP code
(six digits) from a mail code at its first keystroke.

Strength: 23 · 31⁷ ≈ 6.3 · 10¹¹ codes, about 39.2 bits, against 10⁶ (about 19.9 bits) before. Guessing was
already bounded by five compared entries per code, so the old strength was adequate. The new format is about
recognisability, and the gain in strength comes for free.

Rejected:

- **Six characters (`xxx-xxx`).** Too close to six digits, which is the confusion we are removing. The owner
  asked for 4 + 4.
- **Upper case (Crockford-style base32).** It reads well on paper, but on a phone it means caps-lock or
  shift. Lower case with case-insensitive comparison gives both.
- **Letter-only codes.** These would also tell a code from TOTP, but give fewer bits per character, and
  digits in the middle are fine: only the first character has to be a letter.

### 2. Comparison form: lower case, no white space, no dashes

`normMailCode` maps an entry to lower case and removes white space and `-`. The HMAC is taken over that
form, at send time and at check time alike, so these all match the mailed `kp7m-x2ae`:

| entered                    | normalised |
|----------------------------|------------|
| `kp7m-x2ae`                | `kp7mx2ae` |
| `KP7M X2AE`                | `kp7mx2ae` |
| `kp7m` + `x2ae` (two boxes)| `kp7mx2ae` |

Normalising inside `mailCodeHash` rather than in each caller means that `sendCode`, the sign-in code step
and My profile's proof (`profile_factors.go`) cannot drift apart.

### 3. A digit first: refused before the throttle, never counted

`checkCode` already answered an empty entry with `ErrWrongCode` before `admit` (the throttle) and before any
row was read. An entry whose normalised form starts with a digit now takes the same path. It can never be a
mail code, so comparing it would only spend one of the code's five attempts on a known mistake. Skipping the
throttle for it is safe: it reaches no database row and no HMAC.

The web layer sees `ErrWrongCode` as before and picks the message from the entry itself:

| entry      | message                                                                                    |
|------------|--------------------------------------------------------------------------------------------|
| empty      | Enter the code from the mail.                                                              |
| `123456`   | That looks like a code from an authenticator app. The code from the mail starts with a letter. |
| `zzzz-zzzz`| That code was not accepted. A code is valid for 10 minutes.                               |

This hint is no help to an attacker. It describes the format, which is public, and says nothing about the
user or the code.

### 4. Two boxes, one posted name, a script only to make it pleasant

The page renders:

```
Code
[ kp7m ] - [ x2ae ]
[        Continue        ]
```

Both inputs are named `code`. The handler joins `r.PostForm["code"]` without a separator, so:

- **Without script**, a user can type `kp7m` and `x2ae` into the two boxes, or paste the whole
  `kp7m-x2ae` into the first. That is why the first box has `maxlength="9"`, and why the second is not
  `required`.
- **With script** (`static/code.js`, about 60 lines, no dependencies), the boxes behave as one code: typing
  moves on after four characters, a pasted code is spread over both, an autofilled one too (the first box
  carries `autocomplete="one-time-code"`, so a phone may offer the code from the mail), Backspace at the
  start of the second box goes back, characters outside the alphabet are dropped, and leading digits are
  dropped.

This adds a script to the sign-in pages. AGENTS.md lists the pages' few scripts (passkeys, recovery copy,
Remember me), and this one has the same shape: progressive enhancement, served from `/static/` under
`script-src 'self'`, no inline script. The code template now renders with `cspScripts`.

Rejected:

- **One field with a dash drawn into it** (a background or a `::after`). Pasting is trivial, but a typed
  dash or space breaks the drawn alignment, and the owner asked for two boxes.
- **Eight single-character boxes.** These are the most "code-like", but need far more script to be usable
  (paste, autofill, arrow keys, deletion across boxes), and without script they are unusable.
- **A separate name for the second box (`code2`).** That would need a server change for every caller. One
  repeated name is joined in one place.

My profile (Angular) gets the same two boxes in its inline "Confirm it's you" form when the proof is a
mailed code. The logic lives in `Mfa` (`mailInput`, `mailPaste`, `mailBack`) and posts `${a}-${b}`. The
authenticator-code field there is unchanged.

### 5. Alignment: code fields as wide as the button

`input.code` loses its `max-width: 12rem`. The six spaced digits of a TOTP code stay centred, in a field as
wide as the Continue button under it. The two mail-code boxes share the width with the dash between them
(`.code-pair`, `flex: 1 1 0`). My profile's inline form keeps its compact field, because there the field sits
in one row with Cancel and Confirm. Nothing below it was misaligned.

### 6. The mark leads the heading's line

```
before                         after
( ✉ )                          ( ✉ )  Check your email
Check your email
```

`.headline` wraps mark and `<h1>` in one flex row, and the disc shrinks from 3 rem to 2.5 rem so that it
matches the heading's height. This applies to the two form pages that had a mark (`code.html`,
`enrol.html`). The centred notice pages keep the large mark above the text, because there it is the page's
main statement (a no-entry sign), not a decoration beside a heading.

## Risks

- **Codes in flight during the upgrade.** A six-digit code mailed by the previous version starts with a digit
  and is now refused before comparison. The window is the ten minutes of `CodeTTL`, and "Send a new code" is
  on the same page.
- **Autofill into a field limited to four characters.** The script leaves the first box at
  `maxlength="9"` and splits an overlong value on `input`, so a browser that respects `maxlength` during
  autofill still receives the whole code.
