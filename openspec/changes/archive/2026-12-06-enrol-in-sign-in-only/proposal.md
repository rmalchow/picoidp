## Why

A user test (`findings/persona-regular-person.html`, Bea from sales, who has never heard the word
"factor") turned up four snags in the sign-in and in My profile › Security. The owner decided each:

1. **"Add an authenticator app" in My profile looked like being signed out.** The button is a link
   into the sign-in flow (`/login?enrol=totp&return=/profile/security`), which starts at the normal
   "Sign in to ACME" page. Decision: second factors are added **only where a sign-in asks for one**
   (the *enrolment step* of the sign-in: after the password and every factor the user already holds,
   the sign-in offers to add what the sign-in setting requires and the user lacks). My profile stops
   offering to add them.
2. **One mistyped code made the authenticator app useless.** On `/login/enrol/totp` a wrong code
   re-rendered the page with a *new* secret and QR code, silently, so the entry Bea's phone had
   already saved could never match, while the message told her to check her phone's clock.
3. **"Send a new code" answered "If a mail can go out, a new code is on its way."** Bea did not
   understand it, and within the once-a-minute limit no mail came at all.
4. **Four "Check your email" pages in one afternoon, never saying why.** The page must keep not
   naming the address (that would tell anyone typing a name which address belongs to it), but it can
   say why the code is asked where the user's own last action already says it.

("Too many attempts" leading back to the first page was also reported; the owner keeps it as it is.)

## What Changes

- **My profile › Security** drops "Add an authenticator app", "Replace" on the authenticator's line
  and "Add a passkey". Everything else stays: the list with chips, removal, renaming, recovery codes,
  "Confirm it's you" (`/login?enrol=proof`) and "Change password" (`/login?enrol=password`). Note
  that "Change password" still starts at the sign-in page with the user's name and Cancel: the same
  look that confused Bea for the authenticator app; making that page say what it is for is not part
  of this change. The footnote under the list becomes "Changing the password asks you to sign in
  again first, then returns here."
- **The server keeps every enrolment link.** `/login?enrol=totp|passkey|second-factor` are not
  profile-only: the authorization gate links `…?enrol=passkey` ("crm needs a passkey") and
  `…?enrol=second-factor`, and the enrolment step's own chooser runs through the same code. The
  `totp` link is now linked from nowhere but stays valid; refusing it would buy nothing (it adds a
  factor only after every held factor, exactly like the sign-in's own enrolment) and would need its
  own spec and tests. Rejected: refusing `enrol=totp|passkey` to users who already hold a second
  factor, because the gate's passkey link is meant precisely for users who hold an authenticator
  app but whose application needs a passkey.
- **Consequences, from the review, for the owner to weigh** (the decision stands as given):
  - A user can no longer add a second factor on their own initiative while no sign-in asks for
    one. "Your next sign-in asks you to add one." at a removal becomes "Your next sign-in to an
    application asks you to add one.": a sign-in to My profile itself asks for nothing.
  - **A passkey is also a first factor.** A user who holds an authenticator app and wants to sign
    in with a passkey alone (`passkey_sign_in` on) gets no offer to add one: the sign-in offers a
    passkey to a holder of an authenticator app only when the setting or an application needs one.
    The same holds for the documented move from the authenticator app to passkeys (Example setups,
    "Before switching the authenticator app off") and for the administrator whose change to
    `second_factors: [passkey]` is refused until their own sign-in used a passkey. The link
    `/login?enrol=passkey` still works when typed or sent; the docs now say to send it. Rejected
    here, left to the owner: keeping "Add a passkey" in Security, or linking `…?enrol=passkey` from
    the admin app's refusal (the admin app is outside this change).
  - **Replacing an authenticator app gets weaker.** "Replace" asked for the current authenticator
    code before the new one. Now a new phone means "Remove" in My profile (needs a recent proof,
    and deletes the recovery codes with the last second factor); until the next sign-in that asks
    for one adds a factor, the account has a password only, and that next sign-in adds a *first*
    second factor behind the password and a mailed `confirm` code. Losing the phone is unchanged:
    a recovery code at the second step, after which the sign-in offers a replacement.
- **The authenticator set-up keeps its QR code after a wrong code.** The page shows the same secret
  again with "That code was not accepted. The QR code is the same: enter the code your app shows
  now." Only once the set-up has expired (5 minutes) does the page show a new QR code, and then it
  says so: "This set-up has expired, so here is a new QR code. Delete the entry you added in your
  app, then scan this one." The secret is still stored on the user only after a correct code.
- **"Send a new code" answers** "If we can reach your address, a new code is on its way (at most one
  a minute, a few a day). Use the newest code you got, and check your spam folder." It still reads the same
  whether the name exists, the address can receive codes, or the limit held the mail back.
- **"Check your email" says why**, in its first line, by the flow's purpose:

  | The flow | Line |
  |---|---|
  | "Forgot your password?" | To reset your password, enter the code we sent. Valid for 10 minutes. |
  | First sign-in of an account without a password | You have no password yet. Enter the code we sent. Valid for 10 minutes. |
  | `confirm` code (unconfirmed address, recovery code, first second factor) | To make sure it's you, enter the code we sent. Valid for 10 minutes. |
  | "Email me a code instead" (`second-factor` code) | For your second step, enter the code we sent. Valid for 10 minutes. |

  None of these tells a stranger anything the page sequence did not already: "Forgot" shows the same
  line for every name (known or not, verified or not); the no-password line appears only where the
  first page already sent the browser to the code page instead of the password page; `confirm` and
  `second-factor` codes come only after the user's own password or passkey.

### Recovery codes: Copy, and "Yes, I stored these safely" (added by the owner)

Bea saw her ten recovery codes after the authenticator app with one button, "I saved them", and no
way to copy them; most people click that button without saving anything. Wherever recovery codes
are shown, the sign-in flow's page after a first second factor and My profile's "New set":

- a **Copy** button with the copy icon (Lucide `copy`, drawn inline in `currentColor` like the
  sign-in pages' `plug` icon) copies all codes, one per line, and says "Copied" for a moment;
- a box **"Yes, I stored these safely"**; going on ("I saved them" in the sign-in, "I have saved
  them" in My profile) stays disabled until it is ticked.

The sign-in pages use JavaScript only for passkeys so far. Copying needs `navigator.clipboard`, so
the recovery page becomes the one deliberate exception: a small script of its own,
`/static/recovery.js`, served like `/static/passkey.js` under the same policy (`script-src 'self'`,
no inline script). Without JavaScript the page still works: the Copy button stays hidden, and the
checkbox gate is pure CSS (a disabled button is shown until the box is checked, then the link), so
it needs no script and no new endpoint. Rejected: a form posted to the server to check the box (a
new endpoint for a nudge that protects nothing: whoever wants to skip it ticks the box); a GET form
to the return target (it would replace the target's own query, e.g. an `/oauth2/authorize?…`
request); `user-select: all` on the codes instead of a script (one tap selects them, but copying
still needs the keyboard or the context menu, which is what Bea did not find; the owner asked for a
button). The profile app already had Copy and Download; it gains only the checkbox. `AGENTS.md`
still says "JavaScript only for passkeys"; it should name this exception too (left to the owner,
as it is the agents' instructions file).

### Plain words on the sign-in's own pages (added by the owner)

Small wording and layout fixes from the same user test (and `findings/persona-designer.html`), no
new behaviour:

- **An enrolment link says what it is for.** `/login?enrol=password` opened from My profile showed
  "Sign in to ACME", the theme's welcome line and "No account? Create one", so Bea thought she had
  been signed out. With an enrolment wish the page now says "Change your password" / "Add an
  authenticator app" / "Add a passkey" / "Set up two-step sign-in" with "First confirm it's you.",
  or just "Confirm it's you" for `enrol=proof`, and drops the theme's heading and message and the
  sign-up link.
- **No "factor".** The enrolment step's title and heading match ("Set up two-step sign-in", or "Add
  a passkey"; before: title "Add a sign-in factor", heading "Add a second factor"); "This server
  requires a second step after your password: a code from your phone or a passkey."; after a
  recovery code "You used a recovery code. Set up your new phone or key now, or skip it."; the
  recovery codes "Each works once, in place of your phone or key if you lose it."; My profile's
  footnote "We'll ask you to sign in again first, then bring you back here." The chips (`second
  factor`, `two factors`) stay: the spec names them.
- **"Not now" next to "Cancel"** after a recovery code become **"Skip, sign me in"** and **"Stop
  signing in"**.
- **The authenticator page** names what an authenticator app is ("such as Google or Microsoft
  Authenticator") and shows the key in groups of four (`JBSW Y3DP …`); apps accept it with or
  without the spaces.
- **"Choose a password" shows the username** ("Your username is bea.tanaka133."): the flow reaches
  that page only after the user's own code, and the username is already in the page's hidden field
  for password managers, so it reveals nothing new.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `profile`: Second factors overview (no add links), Recovery codes over the API (the checkbox)
- `authentication`: TOTP (same secret after a wrong code), Code step (why the code; the resend
  notice), Recovery codes (Copy, the checkbox), Page responses (the recovery page's script),
  Enrolment links (say what they are for), Enrolment step (plain titles, the two ways out), New
  password step (the username)
- `oidc`: Sign-in policy (scenario "Profile short of the setting" no longer has an add link)

## Impact

- `backend/internal/auth/enrol.go`, `totp.go`: `RetryEnrolTOTP` re-renders a still valid set-up.
- `backend/internal/auth/flow.go`, `signin.go`: `FlowPage.Reset` for the code page.
- `backend/internal/web/enrol.go`, `code.go`, `templates/code.html`, `templates/recovery.html`,
  `templates/login.html`, `enrol.html`, `enrol-totp.html`, `password-new.html`,
  new `static/recovery.js`; `web.go` (embed and route of the script, the page in the scripted
  set), `static/idp.css` (the gate), `templates/attributions.html` (the `copy` icon); golden pages.
- `frontend/projects/profile/src/app/mfa.ts`, `mfa.spec.ts`.
- Docs: `docs/users/signing-in.md`, `caveats-and-faq.md`, `example-setups.md`, `docs/admin/keys-and-secrets.md`, `configuration.md`, `docs/development.md` (one
  clause).
- No migration, setting, endpoint or dependency.
