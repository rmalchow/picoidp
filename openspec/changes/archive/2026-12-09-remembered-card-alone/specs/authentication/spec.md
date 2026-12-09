## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show, except where it shows the account choice or the remembered account alone
under the rules on the remembered account on the sign-in page, a form taking only a username or email, and, while
passkeys can sign in on their own, the passkey sign-in, with "Remember me" under its rules. `POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor, one with no password and no passkey that may
sign in on its own for the return target, whose address may receive sign-in codes, it SHALL continue with the code step for a
`sign-in` code. Every other name SHALL be answered alike, in content, flow cookie size and timing: a
redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name as
the chip of the sign-in page wording, leading back to the first page, a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in on the same condition, "Remember me"
under its rules, and "Forgot your password?". Without a
valid pending sign-in flow at that step, `/login/password` SHALL redirect to `/login` with the return target. `POST
/login/password` SHALL check the password for the cookie's name, and `POST /login` with a name and a
password together SHALL check that password for that name. A password check SHALL succeed only for an
active user whose password matches. Every failure (unknown name, wrong password, inactive user, no
password set) SHALL produce the same response, the page the password was posted from with the same
message, and SHALL take comparable time, except that a user awaiting approval who is enabled and not
expired and whose password matches SHALL be answered with 403 and a page saying that the account
awaits approval, and SHALL get no session. A name posted with a password to an account without one
SHALL be such a failure and SHALL send nothing. A name or password over its maximum under the form
request limits SHALL be such a failure, decided without looking the name up; a name over its maximum
posted alone SHALL be held as an empty name. A successful password check of a user without a second
factor SHALL complete the sign-in. A successful password check of a user with a second factor SHALL
create no session and SHALL continue with the second-factor step. Every completed sign-in SHALL clear
the flow cookie. Completing a sign-in SHALL, for a user whose email is verified, make the browser's
session for the return target's application under the session rules, keep the browser's sessions of
the same user for other applications, end those of other users, make or leave the browser's remembered
sign-in under the rules of "Remember me", and redirect to the return target; for a user whose email is not
verified it SHALL create no session and SHALL continue with the code step for a `confirm` code.

#### Scenario: Sign-in by email
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** alice's browser, holding her sessions for My profile and for wiki, signs in again at `/login?return=/profile/`
- **THEN** the response sets a different cookie value, the previous value is accepted for nothing, and her session for wiki is valid under the new value

#### Scenario: Sign-in for one application
- **WHEN** bob, whose browser holds no session, signs in at `/login?return=/profile/`
- **THEN** his browser holds a session for My profile and none for any other application

#### Scenario: Second factor required
- **WHEN** alice, who has a TOTP secret, posts her correct password to `/login`, also while no second factor is required
- **THEN** no session is created and the response redirects to `/login/mfa`

#### Scenario: Email not verified
- **WHEN** bob, who has no second factor and whose email is not verified, posts his correct password to `/login`
- **THEN** no session is created, a `confirm` code is mailed to bob and the response redirects to `/login/code`

#### Scenario: Awaiting approval
- **WHEN** nina, who awaits approval, posts her correct password to `/login`
- **THEN** the response is 403 with a page saying that her account awaits approval, and no session is created

#### Scenario: Awaiting approval, wrong password
- **WHEN** nina, who awaits approval, posts a wrong password to `/login`
- **THEN** the response is the same as for an unknown username

#### Scenario: Over-long name
- **WHEN** a name of 300 characters and any password are posted to `/login`
- **THEN** the response is the same as for an unknown username, in comparable time, the name field of the page is empty, and no user is looked up

#### Scenario: Over-long password
- **WHEN** alice's username and a password of 1025 characters are posted to `/login`
- **THEN** the response is the same as for a wrong password, the attempt counts against `alice` like a wrong password, and no session is created

#### Scenario: Name first
- **WHEN** `alice` alone is posted to `/login` with the return target `/profile/`
- **THEN** a flow cookie is set and the response redirects to `/login/password?return=%2Fprofile%2F`

#### Scenario: Same answer for every name
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`, each with "Remember me" ticked and the same public key
- **THEN** the three responses have the same status and redirect, and their flow cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and shows it as a chip leading back to `/login`, read by assistive technology as "Not alice?" and "Not nobody?"

#### Scenario: Password on the second page
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts her password to `/login/password` with her flow cookie
- **THEN** a new session cookie is set, the flow cookie is cleared and the response redirects to the return target

#### Scenario: Wrong password on the second page
- **WHEN** a wrong password is posted to `/login/password` for `alice`, and any password for `nobody`
- **THEN** both are answered with the password page and the same message, with status 401

#### Scenario: No name
- **WHEN** `/login/password?return=%2Fprofile%2F` is requested without a flow cookie, or with an expired one
- **THEN** the response redirects to `/login?return=%2Fprofile%2F`

#### Scenario: Account without a password
- **WHEN** `carl`, who has no password, and any password are posted together to `/login`
- **THEN** the response is the same as for a wrong password and no email is sent

#### Scenario: No first factor
- **WHEN** `carl`, an active user an administrator created yesterday without a password, is posted alone to `/login`
- **THEN** a `sign-in` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Passkey alone refused by the application
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and `erin`, who has a passkey, no password and a verified address, is posted alone to `/login` with Harbor's authorization request as return target
- **THEN** a `sign-in` code is mailed to erin, the response redirects to `/login/code`, and after the code and her passkey she chooses a password

#### Scenario: No first factor, address not usable
- **WHEN** `carl` is posted alone to `/login` ten days after he was created, his address unverified, no sign-in sent since
- **THEN** the response is the one `nobody` gets and no email is sent

#### Scenario: Passkey sign-in remembered
- **WHEN** `passkey_first_factor` is on and erin ticks "Remember me" on `/login` and signs in with her passkey and its PIN
- **THEN** her browser holds a session and a remembered sign-in with the factors `passkey_alone`

### Requirement: Remembered account on the sign-in page
`GET /login`, except with `prompt=login`, with `other=1` and in an enrolment link's flow, SHALL show, while the
remembered cookie names a valid remembered sign-in, the remembered account, first in the account choice and
otherwise alone, as a card: the user's avatar or else initial, display name and username, as a button posting to
`/login/continue` with the page's return target, named to assistive technology "Continue as" and the
username; and beside it, whenever the card is shown, an icon button without visible words, named
"Forget", the username and "on this browser", posting to `/login/forget` with the return target. The
page SHALL add no sentence for them. Outside the account choice the page SHALL show, besides its heading
and messages, only the card and a link "Use a different account" to `/login` with `other=1`, `noresume=1`
and the return target: no name field, no passkey sign-in, no "Remember me", no theme message and no
"Create account". `GET /login` with `other=1` SHALL show the sign-in form without the card and SHALL NOT
resume. A failed attempt on the sign-in form SHALL render the form again without the card. `POST /login/forget` SHALL end the remembered sign-in its cookie
names and every session of that remembered sign-in's user the browser holds, revoking every grant made
in them, SHALL clear the remembered cookie and, when the browser then holds no valid session, the
session cookie, and SHALL redirect to `/login` with the return target and `noresume=1`; without a valid
remembered sign-in it SHALL end nothing and redirect the same way.

#### Scenario: Card
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with wiki's request as return target
- **THEN** the page shows a card that shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with wiki's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

#### Scenario: The card alone
- **WHEN** that page is served
- **THEN** it shows the heading, the card with its ×, and a link "Use a different account" to `/login` with `noresume=1`, `other=1` and wiki's request, and no name field, no passkey button and no "Remember me"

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
