## Why

The server-rendered sign-in pages (`backend/internal/web/templates/*.html`, rendered by `html/template`
with one stylesheet, `backend/internal/web/static/idp.css`) explain themselves in sentences. Each page
has a short heading, and under it a grey "lede" paragraph that tells the user why they are there, what
the next page will do, or how long something lasts. Two examples, as served today:

```
/login/code after "Forgot your password?"        /login/password-new for bea

  Check your email                                 Choose a password
  To reset your password, enter the code we        Your username is bea.tanaka133. At least
  sent. Valid for 10 minutes.                      8 characters. Not your name or email.
  Code  [ 6 digits          ]                      New password [            ]
  [        Continue         ]                      Repeat       [            ]
  [     Send a new code     ]                      [         Continue          ]
            Cancel                                           Cancel
```

The owner's rule for these pages (shaping proposal `docs/proposals/sign-in-redesign`, §5a and
`pages.html`; carried here as change S4 of its `changes.html`), verbatim:

> do not rely too much on explanations and words. make sure it is clear from the situation what is
> asked / shown

> you CAN add explanations, but adding more usually doesnt make it clearer. 'Check your mail' is clear

The user who pressed "Forgot your password?" a second ago does not need to be told that the code is for
resetting the password. The heading says what to do; the field and the button are the question. What a
page cannot show (a code's 10-minute life) matters only when something went wrong, so it belongs in
the error.

## What Changes

**Words used below.**

- **Lede**: the grey sentence under a page's heading (`<p class="lede">`). Most of them go.
- **Chip**: a small rounded link at the top of the card holding a person's initial in a disc and their
  name, e.g. `‹ (A) alice`. It replaces the "alice · Not you?" line and the "Cancel" link at the bottom:
  going back is always the chip at the top. Its accessible name, the text a screen reader announces
  for it, is "Not alice?" (or "Cancel, alice" on an enrolment link for a signed-in user).
- **Accessible name**: what assistive technology reads for a control, here set with `aria-label` or a
  visually hidden `<span class="visually-hidden">`. Words the eye does not need (", 6 digits" after
  "Code") go there.
- **Mark**: a decorative icon in a tinted disc above a heading (an envelope on "Check your email", a
  shield on "Set up two-step sign-in", a no-entry sign on the 403 page), hidden from assistive
  technology because the heading beside it already says the same.

**The same two pages after this change:**

```
/login/code after "Forgot your password?"        /login/password-new for bea

  ‹ (A) alice                                      ‹ (B) bea.tanaka133
  (✉)                                              Choose a password
  Check your email                                 New password [            ]
  Code  [        · · ·        ]                    At least 8 characters. Not your name or email.
  [        Continue         ]                      Repeat       [            ]
       ↻ Send a new code                           [         Continue          ]
```

A wrong code now answers "That code was not accepted. A code is valid for 10 minutes."

**Per page, in short** (the full sentence-by-sentence table is in `design.md`):

- The code step drops its four "why" ledes and "Valid for 10 minutes"; the validity moves to the
  wrong-code error. "Send a new code" becomes a quiet link with a ↻ icon under the one full-width
  button; its notice shrinks to "If we can reach your address, a new code is on its way. Use the
  newest one."
- The password page, the code page, the second-factor page and the new-password page show the name
  as the chip at the top instead of "alice · Not you?" or a bottom "Cancel".
- An enrolment link ("Change your password" …) drops "First confirm it's you." and shows the signed-in
  user as the chip leading to Cancel.
- "Choose a password" drops "Your username is …" (the chip shows it) and moves the password rule under
  the field as a hint the field is described by.
- The enrolment choice drops "A passkey is required.", "A second step after your password is
  required." and "You used a recovery code. Set up your new phone or key now, or skip it."; its buttons
  gain icons. The authenticator set-up drops "Scan this with an authenticator app …" and its field
  becomes "Code from your app". The recovery codes page drops "Each works once …".
- Sign-up drops "We email you a link. It leads you to choose a password."; its confirmation shows the
  account as a card (initial, username, address) instead of "Create the account … ? Next you choose
  its password."; "No account? Create one" becomes "Create account"; the sent page says "Check your
  email: nina@example.org".
- The 403 page ("You have no access to Wiki. If you are signed in with the wrong account, sign out and
  try again.") becomes a no-entry mark, the user's card and "No access to Wiki", with "Sign out". The
  page for an application needing a second factor drops the list of ways ("Add an authenticator app or
  a passkey, or use a code by mail.").
- Code fields (mail code, authenticator code) lose the "6 digits" placeholder: they are drawn as a
  code field (large, monospaced, spaced, centred), and ", 6 digits" moves into their accessible name.

Behaviour does not change: the same forms post the same fields to the same endpoints, every way back
leads where it led, no JavaScript is added and the Content-Security-Policy is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: "Sign-in" (the chip on the password page), "Code step" (no why, no validity on the
  page; validity in the error; the chip as way back; shorter resend notice), "New password step" (chip,
  rule as a field hint), "Enrolment step" (the passkey-only scenario), "Enrolment links" (chip, no
  "First confirm it's you."); ADDED "Sign-in page wording", the rule itself.

## Impact

- `backend/internal/web/templates/` (every sign-in page and `layout.html`), `static/idp.css`, the
  message constants in `web/code.go`, `web/oidc.go`, `web/signup.go`, `web/web.go`; `auth.FlowPage`
  (code page) and `auth.Pending` (second-factor page) carry the flow's name for the chip.
- Golden files `backend/internal/web/testdata/golden/`, web tests quoting old sentences.
- `docs/users/signing-in.md`, `docs/users/self-sign-up.md`, `docs/development.md` where they quote page
  text; `CHANGELOG.md`.
- Not touched: "Remember me" and the remembered-account card (S3), the account chooser (S5), consent
  (S6), the Angular apps, mail templates.
