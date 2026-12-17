## MODIFIED Requirements

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing. While the browser holds a session for the return target's
application, the page SHALL show that session's user's name as the chip of the sign-in page wording,
leading where "Cancel" leads, in place of the name field. In place of the sign-in page's sign-up link,
its heading SHALL say what the link is for ("Change your password", "Confirm
it's you", …), with no sentence under it.

Its form SHALL start a sign-in that asks the first factor and one held factor as always, then adds what
the link names where its method is among the server's `second_factor_methods`, then makes the session
for the return target's application as a sign-in does. `proof` ("Confirm it's you") SHALL add nothing
beyond what the sign-in itself requires: the session records the held factor proved or, after a
recovery code, the time of the `confirm` code that followed it.

With a session for the return target's application, only that session's user SHALL complete the flow:
another user's correct password or passkey SHALL be refused as a wrong one. A session for another
application SHALL neither lock the flow nor be changed by it.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` under a new browser token

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

#### Scenario: Method switched off
- **WHEN** `second_factor_methods` is `[passkey]` and alice, signed in, follows `/login?enrol=totp` and posts her password and her passkey
- **THEN** no authenticator app is enrolled

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security`, her session for My profile recording the code as proved

#### Scenario: Says what it is for
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a wordmark and an accent
- **THEN** the page is headed "Change your password" with no sentence under it, shows alice's chip read as "Cancel, alice", and has no "Create account"

#### Scenario: Session of another application
- **WHEN** alice's browser holds only her session for wiki and opens `/login?enrol=password&return=/profile/security`
- **THEN** the page shows the name field, not alice's chip

### Requirement: Sign-in page wording
The server-rendered sign-in, sign-up and notice pages SHALL say what is asked or shown by what they
show: at most one heading, naming what the page is for, the controls of one question, and no explanatory
sentence under the heading. The sign-in page itself has no heading. The
only exception SHALL be one short sentence for what the page cannot show (that only a passkey is
accepted where a held factor is left out, what an application requires of a signed-in user). Further
detail SHALL be given only in the page's error or notice, or in an accessible name where assistive
technology needs words the eye does not. Every icon SHALL be hidden from assistive technology beside
visible words, or carry an accessible name of its own.

A page that continues a flow for a known name SHALL show that name at the top of the card as a chip: a
link holding the name's initial and the name, leading where the page's way back leads, which it
replaces. The chip SHALL be named to assistive technology by "Not" and the name, or by "Cancel" and the
name where the way back leaves for the return target (an enrolment link of a signed-in user). A chip
without a name SHALL read "Back".

The primary action SHALL be the full-width button under the input. A code field SHALL be as wide as
that button and show a faint example of its format as its placeholder. An authenticator code SHALL be
taken in six boxes of one digit, falling back to one field without script. The account choice and the
consent page, which have no input, SHALL instead follow "Account choice on the sign-in page" and
"Consent page".

The second-factor page SHALL show, beside its heading "Confirm it's you", a decorative mark naming the
proof it asks for: a phone for the authenticator app's code, a fingerprint where it asks only for a
passkey, a shield for a recovery code or when no factor is accepted.

#### Scenario: Name as a chip
- **WHEN** the password page is served for `alice` with the return target `/profile/`
- **THEN** the card begins with a link to `/login?return=%2Fprofile%2F` showing `A` and `alice`, read as "Not alice?", and the page has no other link back to `/login`

#### Scenario: Locked name
- **WHEN** alice, signed in, opens `/login?enrol=totp&return=/profile/security`
- **THEN** the chip shows `alice`, leads to `/profile/security` and is read as "Cancel, alice"

#### Scenario: Locked name on later pages
- **WHEN** alice, signed in and holding a TOTP secret, follows `/login?enrol=password&return=/profile/security` and reaches `/login/mfa` after her password, or bob, signed in with his password alone and holding no second factor, follows `/login?enrol=totp&return=/profile/security` and reaches `/login/code` for the confirm code
- **THEN** that page's chip leads to `/profile/security` and is read as "Cancel, alice" or "Cancel, bob"

#### Scenario: Name not held
- **WHEN** the password page is served for a name over its maximum, held as an empty name
- **THEN** its chip shows "Back" and no initial, and leads to `/login`

#### Scenario: No explanation under the heading
- **WHEN** the authenticator app's set-up page is served
- **THEN** it shows the heading "Add an authenticator app", the QR code, the key behind "Can't scan? Show the key" and the field "Code from your authenticator app", and no sentence under the heading

#### Scenario: Detail in the error
- **WHEN** a wrong code is posted to `/login/code`
- **THEN** the error, not the page before it, says that a code is valid for 10 minutes

#### Scenario: Decorative icons
- **WHEN** the code page is served
- **THEN** its envelope icon is hidden from assistive technology, and the code fields are named "Code, 8 characters" as a group, and "First 4 characters" and "Last 4 characters" each

#### Scenario: Code placeholders
- **WHEN** the code page and the authenticator app's code page are served
- **THEN** the mail code's fields show `ab2c` and `d3ef`, and the authenticator code's field `123456`, as faint placeholders

#### Scenario: Authenticator code in six boxes
- **WHEN** `/login/mfa` asks alice for her authenticator code in a browser running the page's script
- **THEN** the code is taken in six boxes of one digit, named "Code from your authenticator app, 6 digits" as a group and "Digit 1 of 6" to "Digit 6 of 6" each, showing `1` to `6` as faint placeholders, and `482913` pasted into any box fills all six and is posted as `code`

#### Scenario: Authenticator code without script
- **WHEN** `/login/enrol/totp` is served to a browser without script
- **THEN** the code is taken in one field named `code`

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence

#### Scenario: Account choice in few words
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a wordmark
- **THEN** the page shows the card with its ×, the card "Another account", and no input, no full-width button and no other sentence

#### Scenario: Consent in few words
- **WHEN** the consent page is served for Notes's request for `openid email`
- **THEN** it shows no visible heading, no sentence, the row Email, and Deny and Allow side by side, Allow filled

#### Scenario: Proof mark on the second-factor page
- **WHEN** `/login/mfa` is served to alice, holding an authenticator app, and to bob, holding only passkeys
- **THEN** alice's heading has a phone beside it and bob's a fingerprint, each hidden from assistive technology

### Requirement: Form errors
A page's error SHALL be shown above its form and, where the page has a heading, below it. When the error is about
one input, that input SHALL be marked invalid to assistive technology, described by the error, and drawn
with the error colour.

#### Scenario: Wrong password
- **WHEN** alice posts a wrong password on `/login/password`
- **THEN** "Wrong username or password." stands above the form, and the password field carries `aria-invalid="true"` and points to the error

#### Scenario: Passwords differ
- **WHEN** a new password and its repetition differ on `/login/password-new`
- **THEN** the error stands above the form and the repetition field is marked invalid

#### Scenario: Error not about a field
- **WHEN** a passkey is refused on the second-factor page
- **THEN** the error stands below the heading and no field is marked invalid

### Requirement: Remembered account on the sign-in page
`GET /login` SHALL show, while the remembered cookie names a valid remembered sign-in, except with
`prompt=login`, with `other=1` and in an enrolment link's flow, the remembered account as a card, first in
the account choice and otherwise alone. The card SHALL show the user's avatar or else initial, display
name and username, and SHALL be a button posting to `/login/continue` with the page's return target,
named to assistive technology "Continue as" and the username. Beside it SHALL stand an icon button
without visible words, named "Forget", the username and "on this browser", posting to `/login/forget`
with the return target. The page SHALL add no sentence for them.

Outside the account choice the page SHALL show, besides its messages and an enrolment link's own heading,
only the card and a link "Use a different account" to `/login` with `other=1`, `noresume=1` and the return
target: no name field, no passkey sign-in, no "Remember me" and no "Create account". `GET /login`
with `other=1` SHALL show the sign-in form without the card and SHALL NOT resume. A failed attempt on
the sign-in form SHALL render the form again without the card.

`POST /login/forget` SHALL end the remembered sign-in its cookie names and every session of that
remembered sign-in's user the browser holds, revoking every grant made in them. It SHALL clear the
remembered cookie and, when the browser then holds no valid session, the session cookie, and SHALL
redirect to `/login` with the return target and `noresume=1`. Without a valid remembered sign-in it
SHALL end nothing and redirect the same way.

#### Scenario: Card
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with wiki's request as return target
- **THEN** the page shows a card that shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with wiki's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

#### Scenario: The card alone
- **WHEN** that page is served
- **THEN** it shows the card with its ×, and a link "Use a different account" to `/login` with `noresume=1`, `other=1` and wiki's request, and no name field, no passkey button and no "Remember me"

#### Scenario: Use a different account
- **WHEN** alice follows "Use a different account"
- **THEN** the page shows the name field and no card, and a wrong password typed there for `bob` renders the name field again without the card

#### Scenario: Forget
- **WHEN** alice presses × on that page
- **THEN** her remembered sign-in has ended, the remembered cookie is cleared, and the page served next shows the name field and no card

#### Scenario: Forget ends this browser's sessions
- **WHEN** alice, resumed this morning for wiki and Grafana in a shared browser, presses × on the sign-in page
- **THEN** her sessions for wiki and Grafana in that browser have ended, wiki's refresh token from that session is refused, and her remembered sign-in has ended

#### Scenario: Forced sign-in
- **WHEN** alice is remembered and `/login?prompt=login` is served with wiki's request as return target
- **THEN** the page shows the name field and no card

#### Scenario: Nothing remembered
- **WHEN** `/login` is served to a browser without a valid remembered cookie
- **THEN** the page shows no card and no ×

### Requirement: Account choice on the sign-in page
`GET /login` SHALL show the account choice for a return target that asks for the account under the
`oidc` account choice for authorization, without `prompt=login` and outside an enrolment link's flow,
whenever it has an account to offer, in place of the name form, the passkey sign-in, "Remember me" and the
sign-up link. The account choice SHALL offer:
- first, the card of the browser's valid remembered sign-in with its ×, under the rules on the
  remembered account on the sign-in page;
- then, when the browser holds a valid session for the target's application whose user is not the
  remembered one, that user's card (the avatar or else initial, display name and username) as a button
  posting to `/login/choose` with the return target, named to assistive technology "Continue as" and
  the username, without ×;
- last, a card "Another account", a link to `/login` with `prompt=login`, `another=1` and the return
  target.

The page SHALL show no heading and SHALL add no sentence. Without an account to offer it SHALL be the
sign-in page as for any other target. The sign-in page opened with `prompt=login` and `another=1` for a
target that asks SHALL begin with a chip without a name, read "Back", leading to `/login` with the
return target and `noresume=1`.

The idp SHALL add a fresh choice mark to a return target that asks, replacing any it carries, only on
the user's answer:
- `POST /login/continue`, for the remembered user, before it decides where the browser goes: every
  target it leads to, the resume's included, SHALL carry the mark;
- `POST /login/choose`, for the user of the browser's valid session for the target's application,
  redirecting to the target; without such a session it SHALL redirect to `/login` with the target and
  `noresume=1`, adding nothing;
- every completed sign-in and enrolment link, whichever step completes it, for the user signed in.

#### Scenario: Account choice
- **WHEN** Harbor asks every time, alice, display name `Alice Smith`, is remembered, and `/login` is served with Harbor's request as return target
- **THEN** under Harbor's band the page shows alice's card, read as "Continue as alice", with its ×, read as "Forget alice on this browser", and a card "Another account" linking to `/login` with `prompt=login`, `another=1` and the same return target; it shows no name field, no passkey button, no "Remember me" and no sentence

#### Scenario: Continue as the remembered account
- **WHEN** alice presses her card on that page while her browser holds no session for Harbor
- **THEN** the resume page's return target is Harbor's request with a mark made for alice, her remembered sign-in is resumed for Harbor, and the request issues a code without the account choice

#### Scenario: Continue with a session for the application
- **WHEN** alice is remembered, her browser holds her valid session for Harbor meeting Harbor's requirement, and she presses her card on the account choice
- **THEN** the response leads through `/login/mfa` to Harbor's request with a mark made for alice, which issues a code without a form

#### Scenario: Session card
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's valid session for Harbor
- **THEN** Harbor's account choice shows bob's card without ×, posting to `/login/choose`, and "Another account"; pressing the card redirects to Harbor's request with a mark made for bob, which issues a code

#### Scenario: Session card after the session ended
- **WHEN** bob's session for Harbor ends while his card is shown, and he then presses it
- **THEN** the response redirects to `/login` with Harbor's request and `noresume=1`, and the target carries no mark

#### Scenario: Another account
- **WHEN** alice follows "Another account" on Harbor's account choice
- **THEN** the page shows the name field, no card, and at the top a chip read "Back" leading to `/login` with Harbor's request and `noresume=1`, which shows the account choice again

#### Scenario: Another account for this application only
- **WHEN** alice is remembered and holds a session for wiki, follows "Another account" on Harbor's account choice, and signs in as `deploy-bot` without ticking "Remember me"
- **THEN** the sign-in redirects to Harbor's request with a mark made for deploy-bot, which issues a code for deploy-bot; the browser holds deploy-bot's session for Harbor, alice's session for wiki has ended, and alice's remembered sign-in is still valid

#### Scenario: Two accounts offered
- **WHEN** Harbor then sends a new authorization request while deploy-bot's session for Harbor is valid
- **THEN** the account choice shows alice's card with its × first, then deploy-bot's card without ×, then "Another account"

#### Scenario: Another account remembered
- **WHEN** alice is remembered, follows "Another account" on Harbor's account choice, and signs in as `deploy-bot` with "Remember me" ticked
- **THEN** alice's remembered sign-in has ended, deploy-bot's is the browser's, and Harbor's next account choice shows deploy-bot's card alone with its ×

#### Scenario: Forget on the account choice
- **WHEN** alice, remembered and holding sessions for wiki and Harbor, presses × on Harbor's account choice
- **THEN** her remembered sign-in and both sessions have ended, and the page served next for Harbor's request is the sign-in page with the name field and no card

#### Scenario: Nothing to offer
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's session for My profile only
- **THEN** `/login` with Harbor's request is the sign-in page with the name field and no chip

#### Scenario: Forced sign-in shows no choice
- **WHEN** alice is remembered and `/login?prompt=login` is served with Harbor's request, without `another=1`
- **THEN** the page shows the name field, no card and no chip

### Requirement: Consent page
The consent page SHALL be served with status 200 and SHALL show, in its card, the client band, a
downward arrow hidden from assistive technology, the user's card (avatar or else initial, display
name and username, no control), one row for each effective scope of the request except `openid`, in
the order `profile`, `email`, `groups`, `offline_access`, each an icon hidden from assistive technology
beside its words (Name, Email, Groups, Stay signed in), and one form with the buttons Deny and Allow
side by side, Allow the primary. Its heading, read only by assistive technology, and its title SHALL
ask whether to allow the client by its name. It SHALL show no other text. The
form SHALL post to `POST /oauth2/consent` the form token bound to the browser token, the answer, and,
sealed by the idp for one hour, the authorization request with its `max_age` and choice mark, the
session the page was shown to, that session's user and the effective scopes shown. A post SHALL be
refused with 403, storing nothing, when it is cross-origin, when its sealed value does not
authenticate as one the idp sealed for this form, and when the browser holds a valid session for the
request's client other than the sealed one. A post whose sealed value has expired, or whose form token
does not match while the browser's valid session for the client is the sealed one, SHALL store
nothing and redirect with 303 to the sealed request with its `max_age` and without its choice mark;
any other post whose form token does not match SHALL be refused with 403 as an expired form.

#### Scenario: Page in few words
- **WHEN** the consent page is served for `notes`, named `Notes`, and alice, display name `Alice Smith`, for `openid profile email offline_access`, under a theme that sets a wordmark
- **THEN** the card shows the band for `Notes`, an arrow, alice's card with `Alice Smith` and `alice`, the rows Name, Email and Stay signed in in that order, Deny and Allow, a heading read only by assistive technology as "Allow Notes?", the title "Allow Notes?", and no other sentence

#### Scenario: openid alone
- **WHEN** the consent page is served for a request of `notes` for `openid`
- **THEN** it shows the band, the arrow, the user's card and the buttons, and no row

#### Scenario: Scopes in the form cannot be changed
- **WHEN** alice's consent page for `notes` for `openid email` is open and the sealed value is posted with one byte altered and Allow
- **THEN** the post is refused with 403 and no consent is stored

#### Scenario: Another session
- **WHEN** alice's consent page for `notes` is open in one tab, she signs in as bob in another, and then chooses Allow in the first
- **THEN** the post is refused with 403, and no consent is stored for alice or bob

#### Scenario: Token stale, session unchanged
- **WHEN** alice's consent page for `notes` is open in one tab, she signs in as alice for wiki in another, and then chooses Allow in the first
- **THEN** no consent is stored and the response redirects with 303 to `notes`'s request, which shows the consent page again

#### Scenario: Expired form
- **WHEN** alice chooses Allow on a consent page served 61 minutes earlier for Harbor's request with `max_age=86400` and her choice mark
- **THEN** no consent is stored and the response redirects with 303 to Harbor's request with `max_age=86400` and without `idp_chosen`

#### Scenario: Forged seal
- **WHEN** a same-origin post to `/oauth2/consent` with a matching form token carries a value sealed under another key
- **THEN** it is refused with 403 and no consent is stored
