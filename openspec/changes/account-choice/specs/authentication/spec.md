## ADDED Requirements

### Requirement: Account choice on the sign-in page
`GET /login` SHALL show the account choice for a return target that asks for the account under the
`oidc` account choice for authorization, without `prompt=login` and outside an enrolment link's flow,
whenever it has an account to offer, in place of the name form, the passkey sign-in, "Remember me",
the sign-up link and the theme's message: first the card of the browser's valid remembered sign-in
with its ×, under the rules on the remembered account on the sign-in page; then, when the browser
holds a valid session for the target's application whose user is not the remembered one, that user's
card, the avatar or else initial, display name and username, as a button posting to `/login/choose`
with the return target, named to assistive technology "Continue as" and the username, without ×; and
last a card "Another account", a link to `/login` with `prompt=login`, `another=1` and the return
target. The page SHALL keep its heading and SHALL add no sentence. Without an account to offer it
SHALL be the sign-in page as for any other target. The sign-in page opened with `prompt=login` and
`another=1` for a target that asks SHALL begin with a chip without a name, read "Back", leading to
`/login` with the return target and `noresume=1`.
The idp SHALL add a fresh choice mark to a return target that asks, replacing any it carries, only on
the user's answer: `POST /login/continue`, for the remembered user, before it decides where the
browser goes, so that every target it leads to, the resume's included, carries the mark;
`POST /login/choose`, for the user of the browser's valid session for the target's application,
redirecting to the target, or without such a session to `/login` with the target and `noresume=1`,
adding nothing; and every completed sign-in and enrolment link, whichever step completes it, for the
user signed in.

#### Scenario: Account choice
- **WHEN** Harbor asks every time, the theme has a message, alice, display name `Alice Smith`, is remembered, and `/login` is served with Harbor's request as return target
- **THEN** under Harbor's band the page shows alice's card, read as "Continue as alice", with its ×, read as "Forget alice on this browser", and a card "Another account" linking to `/login` with `prompt=login`, `another=1` and the same return target; it shows no name field, no passkey button, no "Remember me", not the theme's message and no sentence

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
redirecting to `/login` with the target and `noresume=1` where one fails, the condition on the account
choice included, except that, for a target that does not ask for the account, a valid session of the
remembered user for the target's application SHALL redirect to `/login/mfa` with the target.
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

#### Scenario: Own session and an application that asks
- **WHEN** alice is remembered, her browser holds her valid session for Harbor, which asks every time, and `GET /login/resume` is requested with Harbor's request
- **THEN** the response redirects to `/login` with the request and `noresume=1`, not to `/login/mfa`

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
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with wiki's request as return target
- **THEN** above the name field a card shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with wiki's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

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

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The forms that
act on a session (sign-out, and the session card of the account choice) SHALL also carry a token bound
to the browser token, the same for the forms of every application in that browser, and SHALL be refused with 403 without a matching one; a form
loaded before a sign-in in another tab issued a new browser token SHALL be refused that way, as an
expired form. The forms of the sign-in page's remembered account (Continue and forget) SHALL also
carry a token bound to that remembered sign-in's id under a key of the idp, which stays valid while the
remembered sign-in does, and SHALL be refused with 403 without a matching one. The sign-in,
second-factor, passkey sign-in, code, "Forgot your
password?", new-password, resume and sign-up forms, the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or not the request carries a
session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Cross-site email code
- **WHEN** `POST /login/code` arrives with a valid pending sign-in flow, the correct code and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is created and the email stays unverified

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

#### Scenario: Cross-site sign-up confirmation
- **WHEN** `POST /signup/verify` arrives with a valid token and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, and no user and no session are created

#### Scenario: Form older than another tab's sign-in
- **WHEN** alice opens the sign-out form of My profile, signs in for wiki in another tab, and then posts the first form
- **THEN** it is refused with 403 as an expired form and her session for My profile still exists

#### Scenario: Cross-site resume
- **WHEN** `POST /login/resume` arrives with a valid challenge and signature and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is made and the challenge stays unused

#### Scenario: Forget without its token
- **WHEN** `POST /login/forget` arrives from the same origin with alice's remembered cookie and no matching token
- **THEN** it is refused with 403 and her remembered sign-in is still valid

#### Scenario: Forget after a resume in another tab
- **WHEN** alice opens the sign-in page with her card, her remembered sign-in is resumed in another tab, and she then presses × on the first page
- **THEN** her remembered sign-in is forgotten

#### Scenario: Continue without its token
- **WHEN** `POST /login/continue` arrives from the same origin with alice's remembered cookie and no matching token
- **THEN** it is refused with 403 and no challenge is issued

#### Scenario: Session card without its token
- **WHEN** `POST /login/choose` arrives from the same origin with Harbor's request, from a browser holding bob's session for Harbor, and no matching token
- **THEN** it is refused with 403 and no mark is made

### Requirement: Pending sign-in flow
A sign-in SHALL keep its progress in one cookie `__Host-idp_signin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax), encrypted and authenticated under the key encryption key, with no server-side
state but its mail code. The flow SHALL hold the name as entered, the step it waits for, the return
target, whether its first page was opened with `prompt=login` and with `another=1`, the "Remember me" choice with the
browser's public key and, once a step proved the user, the user and the user's credential stamp: a digest of the
password hash, the email address, the TOTP secret and the passkeys. It SHALL expire 15 minutes after its
last step. Its steps SHALL be taken only in their order. A flow whose user is no longer active or whose
credential stamp changed SHALL end, and a page of the flow without a valid flow at its step SHALL clear the
cookie and redirect to `/login`. No write SHALL happen in a flow unless the stamp still matches and
every earlier step passed. A completed sign-in SHALL clear the cookie. A return target longer than 1024
bytes as the flow holds it SHALL be refused with 400 where a flow would carry it, setting no cookie.
The flow's links back to `/login` SHALL carry `noresume=1`, `prompt=login` when its first page had
it, and `another=1` when its first page had that.

#### Scenario: Credential changed meanwhile
- **WHEN** carl passes the code step, a passkey is then added to his account, and he posts a new password
- **THEN** no password is written, no session is created and the response redirects to `/login`

#### Scenario: Step skipped
- **WHEN** a flow waiting for a code is posted to `/login/password-new`
- **THEN** no password is written and the response redirects to `/login`

#### Scenario: Idle flow
- **WHEN** carl posts the correct code sixteen minutes after his name
- **THEN** no session is created and the response redirects to `/login`

#### Scenario: Return target too long
- **WHEN** a password is posted for an application whose return target holds 600 `&` characters
- **THEN** the response is 400, says the link is too long, and sets no flow cookie

#### Scenario: Forced sign-in kept
- **WHEN** alice, remembered, posts her name on `/login?prompt=login` with wiki's request as return target and follows the chip on the password page back
- **THEN** the chip leads to `/login` with `prompt=login` and `noresume=1`, and that page shows no remembered account

#### Scenario: Another account kept
- **WHEN** alice follows "Another account" on Harbor's account choice, posts `deploy-bot`, and follows the chip on the password page back
- **THEN** the chip leads to `/login` with `prompt=login`, `another=1` and `noresume=1`, and that page shows no card and the chip "Back" to the account choice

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
input, except on the account choice, which has no input and no such button: its cards are its controls,
and it SHALL NOT show the theme's message.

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
- **THEN** its envelope icon is hidden from assistive technology, and the code field's accessible name is "Code, 6 digits"

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence

#### Scenario: Account choice in few words
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a message
- **THEN** the page shows its heading, the card with its ×, the card "Another account", and no input, no full-width button, no message and no other sentence
