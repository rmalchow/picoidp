## MODIFIED Requirements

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
input, and a code field SHALL be as wide as that button and show a faint example of its format as
its placeholder, an authenticator code SHALL be taken in six boxes of one digit, falling back to one
field without script, except on the account choice, which has no input and no such button: its cards are its controls,
and it SHALL NOT show the theme's message; and except on the consent page, which has no input,
whose Deny and Allow share one row, and whose heading is read only by assistive technology.

The second-factor page SHALL show, beside its heading "Confirm it's you", a decorative mark naming the proof it asks for: a phone for the authenticator app's code, a fingerprint where it asks only for a passkey, a shield for a recovery code or when no factor is accepted.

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
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a message
- **THEN** the page shows its heading, the card with its ×, the card "Another account", and no input, no full-width button, no message and no other sentence

#### Scenario: Consent in few words
- **WHEN** the consent page is served for Notes's request for `openid email`
- **THEN** it shows no visible heading, no sentence, the row Email, and Deny and Allow side by side, Allow filled

#### Scenario: Proof mark on the second-factor page
- **WHEN** `/login/mfa` is served to alice, holding an authenticator app, and to bob, holding only passkeys
- **THEN** alice's heading has a phone beside it and bob's a fingerprint, each hidden from assistive technology
