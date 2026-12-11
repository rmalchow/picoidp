## MODIFIED Requirements

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the pages
offering a passkey, the pages offering "Remember me", the resume page, the recovery codes page and the code page
SHALL allow scripts from the idp itself, and no inline script. Without scripts, every
sign-in method except passkeys SHALL work, "Remember me" SHALL NOT be shown, a resume SHALL lead to the
password page, and the recovery codes page SHALL work except its copy
button, which SHALL then not be shown.

#### Scenario: Code page
- **WHEN** `/login/code` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Recovery codes page
- **WHEN** the recovery codes are shown after a first second factor
- **THEN** the page's Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and its copy button is hidden until the script shows it

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`

#### Scenario: Resume and new password pages
- **WHEN** `/login/resume` or `/login/password-new` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and the page loads its script from `/static/remember.js`

### Requirement: Mail code
A mail code SHALL be eight random characters, lower-case letters and digits without `0`, `1`, `i`, `l`
and `o`, the first a letter, written as two groups of four joined by a dash (`kp7m-x2ae`); mailed to the user's address and stored only as an HMAC under a
key derived from the key encryption key, bound to the flow that asked for it, its purpose, the user and
the address. It SHALL be valid for 10 minutes, only for that flow and its purpose (`sign-in`, `confirm`
or `second-factor`, never one in place of another), only while the user is active, the address is the
one it was sent to and the user's credential stamp is unchanged. A flow SHALL hold at most one code: a
new one replaces it. A correct code SHALL be used up by a conditional update, so that it is accepted
once, and SHALL mark the address verified. An entry SHALL be compared without case, white space and dashes. An entry starting with a digit SHALL
be refused as wrong without being counted or compared. Every other entry SHALL be counted before the code is compared,
so that at most five entries are ever compared, parallel ones included; the fifth wrong entry SHALL end
the flow's code. A change of
the user's address, a password write and the ending of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` and `second-factor` codes each at
one per 30 seconds and thirty a day per user. A capped send SHALL send nothing and leave the response
unchanged. The mail SHALL carry the code in its body only, not in its subject, and no link; the code
SHALL NOT be logged. Each send SHALL record a `signin.code.send` event naming its purpose.

#### Scenario: Used once
- **WHEN** carl's correct code is posted twice in parallel
- **THEN** one post is accepted and the other is refused as a wrong code

#### Scenario: Purposes kept apart
- **WHEN** a `sign-in` code is posted to a flow waiting for a `confirm` or `second-factor` code
- **THEN** it is refused as a wrong code

#### Scenario: Fifth wrong entry
- **WHEN** carl posts five wrong codes and then the correct one after the throttle's delay
- **THEN** the correct one is refused as a wrong code

#### Scenario: Resend within a minute
- **WHEN** carl asks for a new code 20 seconds after the first was sent
- **THEN** the page is the same as when a mail is sent, no email is sent and the first code stays valid

#### Scenario: Stored form
- **WHEN** the table holding mail codes is read
- **THEN** no column holds a code in plain text

#### Scenario: Parallel wrong entries
- **WHEN** fifteen wrong codes for carl's flow are posted at once from fifteen addresses
- **THEN** at most five are compared and carl's code is ended

#### Scenario: Typed any way
- **WHEN** carl's code is `kp7m-x2ae` and he posts `KP7M X2AE`
- **THEN** the code is accepted

#### Scenario: Authenticator code by mistake
- **WHEN** carl posts `123456` for his mail code five times, then his correct code
- **THEN** the five entries are refused without being counted, and the correct code is accepted

### Requirement: Code step
`/login/code` SHALL say "Check your email", without naming the address and without saying why the code
is asked or how long it is valid, so that the page is the same whatever asked for the code and whether
or not an account has the name. It SHALL take the code in two fields of four characters joined by a dash, both posted as `code` and joined
by the server, the first also taking a whole code; its script SHALL spread a pasted or autofilled code
over both fields and drop a digit typed first. It SHALL offer sending a new code and offer a way back
to `/login`: the flow's name as the chip of the sign-in page wording where the flow holds a name, and
"Cancel" otherwise. It SHALL work without scripts. An empty code SHALL be answered with 401 and not
counted; a code starting with a digit SHALL be answered with 401, not counted, and an error saying that the
code from the mail starts with a letter. A wrong code SHALL be answered with 401, no session and an error saying that a code is valid
for 10 minutes. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
continue with the enrolment step where it applies, else complete the sign-in with the methods and factor
kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while the effective requirement of the flow's
return target does not accept the mail fallback, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out; beyond 30 requests a minute
from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Mail fallback switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail_fallback` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

#### Scenario: Same page whatever asked for the code
- **WHEN** "Forgot your password?" is pressed for `alice` and for a name no account has, and carl is mailed a `sign-in` code
- **THEN** the three code pages say "Check your email" with no sentence under it, and differ only in the name on the chip

#### Scenario: Wrong code
- **WHEN** carl posts a wrong code to `/login/code`
- **THEN** the response is 401 and the page says "That code was not accepted. A code is valid for 10 minutes.", the code field marked invalid

#### Scenario: Authenticator code on the code page
- **WHEN** carl posts `123456` to `/login/code`
- **THEN** the response is 401 and the page says "That looks like a code from an authenticator app. The code from the mail starts with a letter."

#### Scenario: Whole code in the first field
- **WHEN** carl, without scripts, types his whole code `kp7m-x2ae` into the first field and leaves the second empty
- **THEN** the code is accepted

#### Scenario: New code notice
- **WHEN** carl asks for a new code, whether or not a mail goes out
- **THEN** the page says "If we can reach your address, a new code is on its way. Use the newest one."

### Requirement: Sign-in page wording
The server-rendered sign-in, sign-up and notice pages SHALL say what is asked or shown by what they
show: one heading, the controls of one question, and no explanatory sentence under the heading, except
one short sentence for what the page cannot show (that only a passkey is accepted where a held factor
is left out, what an application requires of a signed-in user). A page that continues a flow for a
known name SHALL show that name at the top of the card as a chip, a link holding the name's initial and
the name, leading where the page's way back leads, which it replaces, and named to assistive technology
by "Not" and the name, or "Cancel" and the name where the way back leaves for the return target (an
enrolment link of a signed-in user); a chip without a name SHALL read "Back". Every icon SHALL be
hidden from assistive technology beside visible words, or carry an accessible name of its own. Further
detail SHALL be given only in the page's error or notice, or in an accessible name where assistive
technology needs words the eye does not. The primary action SHALL be the full-width button under the
input, and a code field SHALL be as wide as that button, except on the account choice, which has no input and no such button: its cards are its controls,
and it SHALL NOT show the theme's message; and except on the consent page, which has no input,
whose Deny and Allow share one row, and whose heading is read only by assistive technology.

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
- **THEN** it shows the heading "Add an authenticator app", the QR code, the key behind "Can't scan? Show the key" and the field "Code from your app", and no sentence under the heading

#### Scenario: Detail in the error
- **WHEN** a wrong code is posted to `/login/code`
- **THEN** the error, not the page before it, says that a code is valid for 10 minutes

#### Scenario: Decorative icons
- **WHEN** the code page is served
- **THEN** its envelope icon is hidden from assistive technology, and the code fields are named "Code, 8 characters" as a group, and "First 4 characters" and "Last 4 characters" each

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence

#### Scenario: Account choice in few words
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a message
- **THEN** the page shows its heading, the card with its ×, the card "Another account", and no input, no full-width button, no message and no other sentence

#### Scenario: Consent in few words
- **WHEN** the consent page is served for Notes's request for `openid email`
- **THEN** it shows no visible heading, no sentence, the row Email, and Deny and Allow side by side, Allow filled
