## ADDED Requirements

### Requirement: Account choice on the sign-in page
`GET /login` SHALL show the account choice for a return target that asks for the account under the
`oidc` account choice for authorization, without `prompt=login` and outside an enrolment link's flow,
whenever it has an account to offer, in place of the name form, the passkey sign-in, "Remember me"
and the sign-up link: first the card of the browser's valid remembered sign-in with its ×, under
the rules on the remembered account on the sign-in page; then, when the browser holds a valid session
for the target's application whose user is not the remembered one, that user's card, the avatar or
else initial, display name and username, as a link to the return target named to assistive technology
"Continue as" and the username, without ×; and last a card "Another account", a link to `/login`
with `prompt=login` and the return target. The page SHALL keep its heading and SHALL add no sentence.
Without an account to offer it SHALL be the sign-in page as for any other target.

#### Scenario: Account choice
- **WHEN** Harbor asks every time, alice, display name `Alice Smith`, is remembered, and `/login` is served with Harbor's request and its mark as return target
- **THEN** under Harbor's band the page shows alice's card, read as "Continue as alice", with its ×, read as "Forget alice on this browser", and a card "Another account" linking to `/login` with `prompt=login` and the same return target; it shows no name field, no passkey button, no "Remember me" and no sentence

#### Scenario: Continue as the remembered account
- **WHEN** alice presses her card on that page while her browser holds no session for Harbor
- **THEN** her remembered sign-in is resumed for Harbor, and Harbor's request with its mark issues a code without the account choice

#### Scenario: Continue with a session for the application
- **WHEN** alice is remembered, her browser holds her valid session for Harbor meeting Harbor's requirement, and she presses her card on the account choice
- **THEN** the response leads through `/login/mfa` to Harbor's request with its mark, which issues a code without a form

#### Scenario: Another account for this application only
- **WHEN** alice is remembered and holds a session for wiki, chooses "Another account" on Harbor's account choice, and signs in as `deploy-bot` without ticking "Remember me"
- **THEN** the browser holds deploy-bot's session for Harbor, Harbor's request issues a code for deploy-bot, alice's session for wiki has ended, and alice's remembered sign-in is still valid

#### Scenario: Two accounts offered
- **WHEN** Harbor then sends a new authorization request while deploy-bot's session for Harbor is valid
- **THEN** the account choice shows alice's card with its × first, then deploy-bot's card without ×, linking to Harbor's new request with its mark, then "Another account"

#### Scenario: Another account remembered
- **WHEN** alice is remembered, chooses "Another account" on Harbor's account choice, and signs in as `deploy-bot` with "Remember me" ticked
- **THEN** alice's remembered sign-in has ended, deploy-bot's is the browser's, and Harbor's next account choice shows deploy-bot's card alone with its ×

#### Scenario: Forget on the account choice
- **WHEN** alice, remembered and holding sessions for wiki and Harbor, presses × on Harbor's account choice
- **THEN** her remembered sign-in and both sessions have ended, and the page served next for Harbor's request is the sign-in page with the name field and no card

#### Scenario: Session without a remembered sign-in
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's valid session for Harbor
- **THEN** Harbor's account choice shows bob's card without ×, linking to Harbor's request with its mark, and "Another account"

#### Scenario: Nothing to offer
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's session for My profile only
- **THEN** `/login` with Harbor's request is the sign-in page with the name field

#### Scenario: Forced sign-in shows no choice
- **WHEN** alice is remembered and `/login?prompt=login` is served with Harbor's request and its mark
- **THEN** the page shows the name field and no card

## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show, except where it shows the account choice, the remembered
account under the rules on the remembered account on the sign-in page, a form taking only a username or email, and, while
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

### Requirement: Resuming a remembered sign-in
`GET /login` with a return target SHALL redirect to `/login/resume` with that target, in place of the
sign-in page, only when all of these hold: the request carries neither `prompt=login`, nor `enrol`, nor
`noresume=1`; the remembered cookie names a resumable remembered sign-in; the target's application is
not the admin app; the target does not ask for the account under the `oidc` account choice for
authorization; the browser holds no valid session of another user and no valid session, whoever's,
for the target's application; judged as a session for the target, the remembered sign-in would not
force a sign-in under the `oidc` capability (the target's `max_age`, a passkey alone its requirement
refuses) and, where the target is My profile, its factor kinds meet the server's sign-in setting; and the
client address's resume count is not exhausted. `GET /login/resume` SHALL apply the same conditions,
redirecting to `/login` with the target and `noresume=1` where one fails, except that a valid session
of the remembered user for the target's application SHALL redirect to `/login/mfa` with the target.
The card's Continue (`POST /login/continue`) SHALL start a resume by the user's choice: it SHALL apply
none of the conditions on another user's session, the admin app, the account choice and the resume
count, and SHALL apply
the others. Where a resume is started for a remembered sign-in that is valid but not resumable, or whose
factor kinds do not meet the server's sign-in setting for My profile, the idp SHALL start a pending
sign-in flow for its user's username and the target and redirect to `/login/password`; where the
remembered sign-in would force a sign-in, to `/login` with `prompt=login` and the target. A resume
started SHALL issue a challenge of 256 random bits, stored only as its hash, bound to the remembered
sign-in and to the target, valid for 2 minutes and usable once, at most five being open for one
remembered sign-in, a further one replacing the oldest, and SHALL serve a page showing the remembered
account and a visible "Continue" button that posts the challenge without a signature. The page's script
SHALL hide the button when it starts, sign the challenge with the browser key and post it without any
action of the user, except on a page served again after a stale challenge, where it SHALL sign and post
only when the button is pressed.
`POST /login/resume` SHALL take its return target under the return target rules before anything else,
and SHALL be counted per client address on a count of its own, apart from every other count: at most
60 SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429
until that minute has passed. For a challenge that is unknown, expired, used, or bound to another
remembered sign-in or another target it SHALL change nothing and redirect to `GET /login/resume` with
the target, marked as served again after a stale challenge. Otherwise it SHALL use the challenge up
before looking at the signature. Without a signature it SHALL keep the remembered sign-in, record nothing
of it, and start a pending sign-in flow for the remembered user's username and the target, redirecting
to `/login/password`. A signature of `nokey`, or one that does not verify, SHALL end the remembered
sign-in, clear its cookie, and start that flow in the same way. A signature that verifies SHALL, where the
browser holds a valid session of the remembered user for the target's application, leave it unchanged
and redirect to `/login/mfa` with the target; and SHALL otherwise make the browser's session for the
target's application as a completed sign-in does, with the remembered user, methods, factor kinds and
authentication time and without a proof time (a recent proof stays with the application it was given
for), move the remembered sign-in's end to 7 days later, record this use,
renew its cookie, and redirect to the target. A remembered sign-in no longer valid at that moment SHALL
make nothing and redirect to `/login` with the target and `noresume=1`.

#### Scenario: Silent resume
- **WHEN** alice was remembered on Saturday with her password and authenticator code, starts her browser on Monday and opens wiki, whose requirement her factors meet
- **THEN** the authorization request redirects to `/login` with wiki's request as return target, which redirects to `/login/resume`, whose script posts the signature without her doing anything; her browser then holds a session for wiki with the factors `password totp` and Saturday's authentication time, and the authorization request issues a code

#### Scenario: Each application once
- **WHEN** alice, resumed for wiki, then opens Grafana
- **THEN** Grafana's authorization request is resumed the same way once, and later requests of wiki and Grafana issue codes without passing `/login`

#### Scenario: Copied cookie
- **WHEN** a browser carrying alice's remembered cookie but another browser key posts its signature for a valid challenge
- **THEN** no session is made, alice's remembered sign-in has ended, the response clears the remembered cookie and redirects to `/login/password`, whose chip shows `alice`

#### Scenario: Key lost
- **WHEN** alice's browser lost its IndexedDB but kept her remembered cookie, and the resume page posts the signature `nokey`
- **THEN** her remembered sign-in has ended and the response redirects to `/login/password` for `alice`

#### Scenario: Without scripts
- **WHEN** alice's remembered browser has scripts switched off, opens wiki and presses "Continue" on the resume page
- **THEN** the challenge is used up, her remembered sign-in is still valid, no `remember.forget` is recorded, and the response redirects to `/login/password` for `alice`

#### Scenario: Stale challenge
- **WHEN** a challenge already used is posted again with a valid signature
- **THEN** nothing changes, the remembered sign-in is still valid, and the response redirects to `/login/resume` with the posted return target, whose page waits for "Continue" to be pressed

#### Scenario: Challenge for another target
- **WHEN** a challenge issued for wiki's request is posted with My profile as return target
- **THEN** no session is made and the response redirects to `/login/resume` for My profile

#### Scenario: Expired challenge
- **WHEN** a challenge is posted 3 minutes after it was issued
- **THEN** no session is made and the remembered sign-in is still valid

#### Scenario: Foreign return target
- **WHEN** `POST /login/resume` arrives with the return target `//evil.example/` and a valid challenge and signature for `/profile/`
- **THEN** no response of it redirects to `evil.example`

#### Scenario: Session for the application exists
- **WHEN** alice's browser holds her valid session for GitLab, stepped up to `password totp`, and a resume for GitLab is posted with a valid signature for her remembered sign-in of `password`
- **THEN** her session for GitLab is unchanged and the response redirects to `/login/mfa` with GitLab's request

#### Scenario: Another user signed in
- **WHEN** bob is remembered in a browser, alice signed in there to My profile without "Remember me", and opens wiki
- **THEN** wiki's sign-in page shows bob's card and does not resume, and `GET /login/resume` with wiki's request redirects to `/login` with `noresume=1`

#### Scenario: Continue as the remembered user
- **WHEN** alice, on that page, chooses "Continue as bob" and the resume completes
- **THEN** her browser holds bob's session for wiki, and her session for My profile has ended

#### Scenario: Sign-out lands on the card
- **WHEN** alice, remembered, signs out of wiki
- **THEN** her session for wiki has ended, the response redirects to `/login` with `noresume=1` and wiki's request, that page shows her card, and nothing is resumed

#### Scenario: Admin app not resumed by itself
- **WHEN** carol, remembered, enters the admin app in a browser holding no session for it
- **THEN** the sign-in page for the admin app shows her card and does not resume, and her Continue resumes and leads to "Confirm it's you"

#### Scenario: My profile short of the setting
- **WHEN** a second factor is required by the server, bob is remembered with the factors `password`, and opens `/profile/` in a browser holding no session
- **THEN** the sign-in page for My profile shows his card and does not resume, and his Continue leads to `/login/password` for `bob`

#### Scenario: Remembered sign-in older than max_age
- **WHEN** alice's browser holds no session for wiki, her remembered sign-in authenticated three days ago, and wiki's request carries `max_age=86400`
- **THEN** the sign-in page shows her card and does not resume, and her Continue leads to `/login` with `prompt=login`

#### Scenario: No loop with a session short of the requirement
- **WHEN** bob holds a session for My profile short of the server's setting, the self-service API answers 401, and the app sends him to `/login` with its path
- **THEN** that page shows his card and does not resume

#### Scenario: Resume throttled
- **WHEN** a 61st `POST /login/resume` arrives from one client address within a minute of the first
- **THEN** it is refused with 429, and `/login` served to that address within the minute shows the card without resuming

#### Scenario: Not resumed by itself for an application that asks
- **WHEN** alice is remembered, her browser holds no session, and she opens Harbor, which asks every time
- **THEN** the sign-in page for Harbor's request shows the account choice and does not resume, and `GET /login/resume` with that request redirects to `/login` with `noresume=1`

### Requirement: Remembered account on the sign-in page
`GET /login`, except with `prompt=login` and in an enrolment link's flow, SHALL show, while the
remembered cookie names a valid remembered sign-in, the remembered account above the name field, or first in the
account choice, as a card: the user's avatar or else initial, display name and username, as a button posting to
`/login/continue` with the page's return target, named to assistive technology "Continue as" and the
username; and beside it, whenever the card is shown, an icon button without visible words, named
"Forget", the username and "on this browser", posting to `/login/forget` with the return target. The
page SHALL add no sentence for them. `POST /login/forget` SHALL end the remembered sign-in its cookie
names and every session of that remembered sign-in's user the browser holds, revoking every grant made
in them, SHALL clear the remembered cookie and, when the browser then holds no valid session, the
session cookie, and SHALL redirect to `/login` with the return target and `noresume=1`; without a valid
remembered sign-in it SHALL end nothing and redirect the same way.

#### Scenario: Card
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with Harbor's request as return target
- **THEN** above the name field a card shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with Harbor's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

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
