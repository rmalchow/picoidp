## ADDED Requirements

### Requirement: Remember me
`/login`, `/login/password` and `/login/password-new` SHALL offer a checkbox "Remember me", unticked
unless the pending sign-in flow holds the choice; the pages of an enrolment link's flow SHALL NOT offer
it. The box SHALL be rendered hidden and shown only by the page's script where it can hold a browser
key; without that, the page SHALL say nothing about it. Every form of these pages that starts or
completes a sign-in, the passkey sign-in included, SHALL carry the choice and, once the browser key is
ready, the browser's public key. The idp SHALL accept a posted public key only when it decodes to at most
91 bytes forming an SPKI encoding of a point on P-256, decided before it enters the flow, and SHALL
otherwise treat the post as carrying no key. The choice last posted SHALL be kept in the pending sign-in
flow until the sign-in completes; a post with the choice and no key SHALL keep the key the flow holds. A
sign-in completed with the choice and a key SHALL, in the transaction that makes its session, end the
browser's remembered sign-in, whoever's, and make the browser's remembered sign-in from that session,
without the factor kind `mail` and the method `mail`, holding that key; when the user then holds more
than 20 remembered sign-ins, the least recently used SHALL end. A sign-in completed without the choice,
or without a key, SHALL make its session alone and SHALL leave the browser's remembered sign-in,
whoever's, as it is. A sign-in that makes no session SHALL make no remembered sign-in.

#### Scenario: Off by default
- **WHEN** `/login` is served to a browser that holds no pending sign-in flow
- **THEN** it carries "Remember me" unticked and hidden until the page's script shows it

#### Scenario: Remembered
- **WHEN** alice ticks "Remember me" on `/login/password` for wiki and posts her password and then her authenticator's code
- **THEN** her browser holds a session for wiki and a remembered sign-in of alice with the factors `password totp`, and the response sets `__Host-idp_remember` for 7 days

#### Scenario: Not ticked
- **WHEN** bob signs in for wiki without ticking "Remember me"
- **THEN** his browser holds a session for wiki, no remembered sign-in is made, and no `__Host-idp_remember` cookie is set

#### Scenario: Another user's remembered sign-in replaced
- **WHEN** bob is remembered in a browser and alice signs in there with "Remember me" ticked
- **THEN** bob's remembered sign-in has ended and the browser's remembered sign-in is alice's

#### Scenario: Another user's remembered sign-in kept
- **WHEN** bob is remembered in a browser and alice signs in there without ticking "Remember me"
- **THEN** bob's remembered sign-in is still valid, and bob's sessions in that browser have ended

#### Scenario: Choice carried through the flow
- **WHEN** a second factor is required, and carl, who has no password, ticks "Remember me" on `/login`, posts his name, enters the `sign-in` code, chooses a password and adds an authenticator app
- **THEN** the session made at the end and a remembered sign-in of `password totp` are made together

#### Scenario: Key kept from an earlier page
- **WHEN** alice ticks "Remember me" on `/login` with her browser's key, and the password page posts the choice before its script has the key ready
- **THEN** the flow keeps the key posted on `/login`, and her completed sign-in makes a remembered sign-in

#### Scenario: Mail fallback not remembered
- **WHEN** GitLab requires a second factor, `mail_fallback` is on, and carl, who holds no second factor, signs in for GitLab with "Remember me" ticked and passes with "Email me a code instead"
- **THEN** his session for GitLab has the factors `password mail`, and his remembered sign-in the factors `password` and the methods `pwd`

#### Scenario: Browser that cannot hold a key
- **WHEN** `/login` is served to a browser without scripts, or whose script finds no WebCrypto or no IndexedDB
- **THEN** no "Remember me" is shown, no sentence stands in its place, and a sign-in from that page makes no remembered sign-in

#### Scenario: Not on an enrolment link
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security`
- **THEN** the page carries no "Remember me"

#### Scenario: Key not valid
- **WHEN** alice posts her correct password with "Remember me" ticked and a public key on the curve P-384, or one of 4 000 bytes
- **THEN** the key is not stored in the flow, her session is made and no remembered sign-in is made

#### Scenario: Twenty-first browser
- **WHEN** alice holds 20 remembered sign-ins and signs in with "Remember me" in a 21st browser
- **THEN** her least recently used remembered sign-in has ended and she holds 20

### Requirement: Browser key
The pages offering "Remember me" and the resume page SHALL carry a script served by the idp that keeps,
once per browser, an ECDSA P-256 key pair created with WebCrypto, its private key not extractable,
stored in the browser's IndexedDB for the idp's origin and reused for every later remembered sign-in in
that browser; the script SHALL create one only on a page offering "Remember me" while the box is ticked
and none exists, and never on the resume page. The public key SHALL be posted as its SPKI encoding in
base64url. A signature SHALL be ECDSA with SHA-256 over the UTF-8 bytes of the challenge, a colon and
the remembered sign-in's id as a lowercase UUID, posted as the 64-byte concatenation of `r` and `s` in
base64url; a resume page whose browser holds no key SHALL post the signature `nokey`. The idp SHALL
accept as a signature only 64 bytes verifying under the remembered sign-in's stored key, whose curve it
SHALL check to be P-256 when storing and when verifying. No private key SHALL leave the browser or be
stored by the idp.

#### Scenario: One key per browser
- **WHEN** alice ticks "Remember me" in a sign-in, and a week later bob ticks it in a sign-in in the same browser
- **THEN** both sign-ins post the same public key, and the browser holds one key pair for the idp

#### Scenario: Private key not extractable
- **WHEN** a script of the idp's origin asks WebCrypto to export the private key of the browser key
- **THEN** the export fails

#### Scenario: Signature format
- **WHEN** a resume posts, for a valid challenge, the browser key's signature over the challenge and the remembered sign-in's id in ASN.1 DER form instead of the 64-byte form
- **THEN** the signature is treated as not verifying

#### Scenario: Message bound to the remembered sign-in
- **WHEN** a resume posts the browser key's signature over the challenge and the id of another remembered sign-in
- **THEN** the signature is treated as not verifying

#### Scenario: No key in the browser
- **WHEN** the resume page's script finds no key in the browser's IndexedDB
- **THEN** it creates none and posts the signature `nokey`

### Requirement: Remembered sign-in
A browser SHALL hold at most one remembered sign-in, named by a cookie `__Host-idp_remember` (host-only,
`Path=/`, Secure, HttpOnly, SameSite=Lax) that holds the remembered sign-in's id sealed under the key
encryption key and lasts 7 days; whenever the remembered sign-in is resumed, the same value SHALL be sent
again with a new lifetime of 7 days. The cookie SHALL NOT sign anyone in by itself: a remembered sign-in
SHALL be used only through a resume signed by the key it was made with. A remembered sign-in SHALL record
its user, the methods, factor kinds, authentication time and proof time of the sign-in that made it, the
factor kinds upgrades add, the browser's public key, when it was made and last resumed, and the client
address and user agent of its last use. It SHALL be valid while its user is active and not expired, and
it SHALL end 7 days after it was made or last resumed, with no maximum age; when its user is no longer
active or is deleted; when it was made by a passkey alone and passkeys may no longer sign in on their
own, at the moment that is switched off; when it is forgotten; when a resume's signature fails; when a
sign-in with "Remember me" in its browser replaces it or the user's cap of 20 drops it; and under the
rules on credential changes. An ended remembered sign-in SHALL NOT become valid again. A remembered
sign-in SHALL be resumable only while it is valid and its user's email is verified. A cookie that names
no valid remembered sign-in SHALL be cleared by a page that reads it and SHALL otherwise be ignored.
Ended remembered sign-ins, those of expired users, and expired challenges SHALL be deleted by the
periodic purge.

#### Scenario: Cookie alone
- **WHEN** alice's `__Host-idp_remember` cookie is copied into a browser that does not hold her browser key, and that browser requests an authorization for wiki
- **THEN** no session is made for alice in that browser

#### Scenario: Sliding expiry
- **WHEN** alice was remembered 6 days ago and resumes for wiki today, and then does not use the browser for 8 days
- **THEN** her remembered sign-in was valid 7 days after today's resume and has ended after them, and her next request for wiki gets the sign-in page without her card

#### Scenario: Same cookie value renewed
- **WHEN** alice's remembered sign-in is resumed
- **THEN** the response sends `__Host-idp_remember` with the value it had and a lifetime of 7 days

#### Scenario: No maximum age
- **WHEN** alice was remembered two months ago with her password and authenticator code and has resumed at least every 5 days since
- **THEN** her remembered sign-in is valid and still records the authentication time of two months ago

#### Scenario: User disabled and re-enabled
- **WHEN** alice is remembered, her account is disabled and then re-enabled
- **THEN** her remembered sign-in has ended and her next request for wiki gets the sign-in page without her card

#### Scenario: User expired
- **WHEN** alice is remembered and her account's expiry passes
- **THEN** her remembered sign-in is not valid, and the purge deletes it

#### Scenario: Forged cookie
- **WHEN** a request carries a `__Host-idp_remember` cookie holding a remembered sign-in's id that the idp did not seal
- **THEN** it is treated as no remembered sign-in and the page that reads it clears it

#### Scenario: Stolen database
- **WHEN** the `remembered_sign_ins` table is read
- **THEN** no column holds a value accepted as a remembered cookie or a private key

#### Scenario: Passkey alone switched off
- **WHEN** erin was remembered after signing in with her passkey alone, and `passkey_first_factor` is switched off
- **THEN** her remembered sign-in has ended, and alice's, made with her password, is still valid

#### Scenario: Email no longer verified
- **WHEN** alice is remembered and an administrator changes her email, which is then unverified
- **THEN** her remembered sign-in is not resumed, and choosing her card leads to the password page with her name

### Requirement: Resuming a remembered sign-in
`GET /login` with a return target SHALL redirect to `/login/resume` with that target, in place of the
sign-in page, only when all of these hold: the request carries neither `prompt=login`, nor `enrol`, nor
`noresume=1`; the remembered cookie names a resumable remembered sign-in; the target's application is
not the admin app; the browser holds no valid session of another user and no valid session, whoever's,
for the target's application; judged as a session for the target, the remembered sign-in would not
force a sign-in under the `oidc` capability (the target's `max_age`, a passkey alone its requirement
refuses) and, where the target is My profile, its factor kinds meet the server's sign-in setting; and the
client address's resume count is not exhausted. `GET /login/resume` SHALL apply the same conditions,
redirecting to `/login` with the target and `noresume=1` where one fails, except that a valid session
of the remembered user for the target's application SHALL redirect to `/login/mfa` with the target.
The card's Continue (`POST /login/continue`) SHALL start a resume by the user's choice: it SHALL apply
none of the conditions on another user's session, the admin app and the resume count, and SHALL apply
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

### Requirement: Remembered account on the sign-in page
`GET /login`, except with `prompt=login` and in an enrolment link's flow, SHALL show, while the
remembered cookie names a valid remembered sign-in, the remembered account above the name field as a
card: the user's avatar or else initial, display name and username, as a button posting to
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

### Requirement: Upgrades reach the remembered sign-in
A remembered sign-in SHALL gain the factor kinds its user proves or adds in its browser: a completed
step-up, a sign-in that adds a factor, and "Confirm it's you", completed in a browser whose remembered
sign-in is of the same user, SHALL in the same transaction add to that remembered sign-in the factor
kinds and methods the session gained there, except the kind `mail` and the method `mail`; its proof
time, authentication time and end SHALL NOT change. No other sign-in without "Remember me" SHALL change
a remembered sign-in.

#### Scenario: Step-up written back
- **WHEN** alice is remembered with the factors `password`, resumes for GitLab, which requires a second factor, and completes the step-up with her authenticator's code
- **THEN** her session for GitLab and her remembered sign-in both have the factors `password totp`, and the remembered authentication time and proof time are unchanged

#### Scenario: Next resume brings it along
- **WHEN** alice then opens crm, which also requires a second factor
- **THEN** the resume for crm makes a session of `password totp` and crm's authorization issues a code without a step-up

#### Scenario: Recent proof stays with its application
- **WHEN** alice proves her authenticator's code at "Confirm it's you" for the admin app, and a minute later is resumed for My profile and removes a passkey
- **THEN** the removal is refused with `proof_required`

#### Scenario: A resumed session holds no proof
- **WHEN** alice signs in to My profile with her password and authenticator code and "Remember me", and a minute later, the browser restarted, is resumed for My profile and removes her authenticator app
- **THEN** the removal is refused with `proof_required`, and her Continue for the admin app leads to "Confirm it's you"

#### Scenario: Mail fallback not written back
- **WHEN** carl is remembered with the factors `password`, resumes for GitLab, which requires a second factor and allows the mail fallback, and passes with "Email me a code instead"
- **THEN** his session for GitLab has the factors `password mail` and his remembered sign-in still `password`

#### Scenario: Another user's remembered sign-in untouched
- **WHEN** bob is remembered in a browser where alice completes a step-up for wiki
- **THEN** bob's remembered sign-in is unchanged

### Requirement: Remembered sign-ins audited
The binary SHALL record, in the transaction that makes the change, `remember.create` when a remembered
sign-in is made, naming the application of the sign-in and whether it replaced the browser's previous
one; `remember.resume` when one is resumed, naming the application; and `remember.forget` when one is
forgotten on the sign-in page (`via` `page`) or in My profile (`profile`), or ended by a signature of
`nokey` or one that did not verify (`signature`). These events SHALL target the remembered sign-in's
user, SHALL name that user as actor except after a signature failure, where the actor SHALL be
anonymous, and SHALL NOT contain a key, challenge, signature or cookie. A resume SHALL record no
`signin.success` and SHALL NOT count as a completed sign-in. A remembered sign-in that ends by expiry, a
credential change, its user becoming inactive or deleted, `passkey_first_factor` switched off, the cap or
replacement, and a resume posted without a signature, SHALL record no `remember.forget`.

#### Scenario: Made
- **WHEN** alice signs in for wiki with "Remember me" in a browser where bob was remembered
- **THEN** a `remember.create` event targets alice, names her as actor, and records the application `wiki` and that it replaced the previous one

#### Scenario: Resumed
- **WHEN** alice's remembered sign-in is resumed for Grafana
- **THEN** a `remember.resume` event targets alice and records the application `grafana`, and no `signin.success` event is recorded

#### Scenario: Failed signature
- **WHEN** a resume of alice's remembered sign-in posts a signature that does not verify
- **THEN** a `remember.forget` event targets alice with an anonymous actor and `{"via":"signature"}`, and contains no signature or challenge

## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show the remembered account under the rules
on the remembered account on the sign-in page, a form taking only a username or email, and, while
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

### Requirement: Sessions
A browser SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax, without an expiry, so that it ends with the browser) holding 256 random bits, the browser
token; the database SHALL store only its SHA-256 hash, with each of the browser's sessions. A browser
SHALL hold at most one session per application. Every completed sign-in, resume of a remembered sign-in
and step-up SHALL issue a new browser token, under which the browser's other valid sessions of the same
user SHALL stay valid; the browser's sessions of any other user SHALL end, and the previous token SHALL
name no session afterwards. A sign-in, resume or step-up of the user a valid session belongs to, for its
application in its browser, SHALL keep the session's id; any other sign-in or resume for that application
SHALL end the browser's session for it, if any, and make a new one. A session SHALL record its application, the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (for a user holding no second factor, the time of the sign-in's last factor; a recovery
code only together with the mail code its flow used, and never in a step-up) and, for
the user's own overview, the client address and user agent; a session made by a resume SHALL record
those of the remembered sign-in. A session SHALL end when it has been idle
longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has
passed since its authentication or, for a session made by a resume, since that resume, when its user is
no longer active, when its user is deleted, when its
client is deleted, or when it was made without a password and passkeys may no longer sign in on their
own; a session ended this way SHALL NOT become valid again when the user is re-enabled. Each session's
idle time SHALL be counted from its own last use. A session found ended on use SHALL be deleted; the
others SHALL be deleted by a periodic purge. A cookie that names no valid session SHALL be ignored, not
cleared; the next sign-in replaces it.

#### Scenario: Idle timeout
- **WHEN** a session was last used 9 hours ago with the default settings
- **THEN** a request carrying its cookie is treated as signed out

#### Scenario: User disabled
- **WHEN** alice's account is disabled while she has a session
- **THEN** her next request is treated as signed out

#### Scenario: User re-enabled
- **WHEN** alice's account is disabled and re-enabled while she has a session that made no request in between
- **THEN** a request carrying that session's cookie is treated as signed out

#### Scenario: Stolen database
- **WHEN** the `sessions` table is read
- **THEN** no column holds a value that is accepted as a session cookie

#### Scenario: Factor kinds recorded
- **WHEN** alice signs in with her password and the current code of her authenticator app
- **THEN** her session records the factors `password totp`

#### Scenario: Proof recorded
- **WHEN** alice signs in with her password and her authenticator's code
- **THEN** her session records when the code was checked

#### Scenario: Proof without a second factor
- **WHEN** no second factor is required and bob, who holds no second factor, signs in with his password
- **THEN** his session records when the password was checked

#### Scenario: Recovery code alone proves nothing
- **WHEN** alice, whose session proved nothing recently, completes a step-up with a recovery code
- **THEN** her session still records no recent proof

#### Scenario: Idle counted per application
- **WHEN** alice's browser holds sessions for My profile and for wiki, and only My profile is used for 9 hours
- **THEN** her session for wiki has ended and her session for My profile is valid

#### Scenario: Client deleted
- **WHEN** carol deletes the client `wiki` while alice's browser holds a session for it
- **THEN** that session no longer exists and alice's session for My profile is valid

#### Scenario: Another user on a shared browser
- **WHEN** bob left his session for wiki in a shared browser, and alice signs in there at `/login?return=/profile/`
- **THEN** bob's session for wiki no longer exists, the browser holds alice's session for My profile, and alice opening wiki gets the sign-in page

#### Scenario: Ended session not revived
- **WHEN** alice's session for wiki in her browser idled out, and she signs in for wiki there again
- **THEN** the browser holds a new session for wiki with a new id

#### Scenario: Resumed session outlives the remembered authentication time
- **WHEN** alice was remembered 10 days ago, has resumed since, and resumes for wiki today with the default settings
- **THEN** her session for wiki is valid, records the authentication time of 10 days ago, and ends at the latest 168 hours after today's resume

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on a session (sign-out) SHALL also carry a token bound to the browser token, the same for the forms
of every application in that browser, and SHALL be refused with 403 without a matching one; a form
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

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the pages
offering a passkey, the pages offering "Remember me", the resume page and the recovery codes page SHALL
allow scripts from the idp itself, and no inline script. Without scripts, every
sign-in method except passkeys SHALL work, "Remember me" SHALL NOT be shown, a resume SHALL lead to the
password page, and the recovery codes page SHALL work except its copy
button, which SHALL then not be shown.

#### Scenario: Code page
- **WHEN** `/login/code` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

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

### Requirement: Pending sign-in flow
A sign-in SHALL keep its progress in one cookie `__Host-idp_signin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax), encrypted and authenticated under the key encryption key, with no server-side
state but its mail code. The flow SHALL hold the name as entered, the step it waits for, the return
target, whether its first page was opened with `prompt=login`, the "Remember me" choice with the
browser's public key and, once a step proved the user, the user and the user's credential stamp: a digest of the
password hash, the email address, the TOTP secret and the passkeys. It SHALL expire 15 minutes after its
last step. Its steps SHALL be taken only in their order. A flow whose user is no longer active or whose
credential stamp changed SHALL end, and a page of the flow without a valid flow at its step SHALL clear the
cookie and redirect to `/login`. No write SHALL happen in a flow unless the stamp still matches and
every earlier step passed. A completed sign-in SHALL clear the cookie. A return target longer than 1024
bytes as the flow holds it SHALL be refused with 400 where a flow would carry it, setting no cookie.
The flow's links back to `/login` SHALL carry `noresume=1`, and `prompt=login` when its first page had
it.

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

### Requirement: Password set ends other sign-ins
A password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, a factor removed or a set of recovery codes issued in My profile, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, those of the
same browser for other applications included, the user's remembered sign-ins except the one the browser
making the change holds, every grant of the user made with `offline_access`, and
the user's mail codes, and SHALL mail the user that the sign-in settings changed, naming no secret. The
session making the change, or the session the sign-in makes, SHALL stay, and so SHALL that browser's
remembered sign-in; an administrator's change keeps no session and no remembered sign-in of the user. A removal that
removes nothing SHALL end nothing and mail nothing.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Administrator deletes the password
- **WHEN** carol deletes the password of alice, who is signed in on her laptop
- **THEN** the laptop's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Factor added ends other sessions
- **WHEN** alice, signed in on her laptop, adds a passkey in a sign-in on her phone
- **THEN** the laptop's session ends, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Removal in My profile
- **WHEN** alice, signed in on her laptop, removes her authenticator app in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

#### Scenario: Same browser, other application
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, removes a passkey in My profile with a recent proof
- **THEN** her session for My profile stays, and her session for the admin app and the admin session made from it have ended

#### Scenario: New recovery codes
- **WHEN** alice, signed in on her laptop, issues a new set of recovery codes in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

#### Scenario: Other browsers forget
- **WHEN** alice is remembered on her laptop and on her phone, and chooses a new password after "Forgot your password?" on her phone
- **THEN** her laptop's remembered sign-in has ended and her phone's is still valid

#### Scenario: Administrator's change forgets everywhere
- **WHEN** carol removes the second factors of alice, who is remembered on her laptop
- **THEN** alice's remembered sign-in on her laptop has ended

### Requirement: Sign-out
`/logout` SHALL act on the browser's session for the application of its `return` target, taken under
the return target rules, My profile's without one. `GET /logout` SHALL show a confirmation form headed
by the question naming that application ("Sign out of My profile?", "Sign out of Wiki?"), with no
further sentence, a "Sign out" button and "Cancel"; `POST
/logout` SHALL end that session and revoke every grant made in it, an admin session included, SHALL
clear the admin session cookie of the base host when the admin app's session ended, and SHALL redirect
to `/login` carrying the return target and `noresume=1`, so that the remembered sign-in is offered but
not resumed. The browser's sessions for other applications and its remembered sign-in SHALL stay; the
session cookie SHALL be cleared only when the browser then holds no valid session. Without a session for
that application, `GET` and `POST /logout` SHALL redirect to `/login` with the return target and
`noresume=1` and end nothing.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for wiki, posts the sign-out form of `/logout`
- **THEN** her session for My profile no longer exists, her session for wiki is valid, and the response redirects to `/login` with `noresume=1`

#### Scenario: Sign-out of an application
- **WHEN** bob, refused by wiki's client gate, follows "Sign out" to `/logout?return=` wiki's authorization request and posts the form
- **THEN** his session for wiki and its grants have ended, his session for My profile is valid, and the response redirects to `/login` with `noresume=1` and wiki's request as return target

#### Scenario: Confirmation names the application
- **WHEN** alice opens `/logout?return=` the authorization request of the client named "Wiki"
- **THEN** the page asks "Sign out of Wiki?" and offers "Sign out" and "Cancel", and says nothing more

#### Scenario: Last session
- **WHEN** alice, whose browser holds only her session for My profile, posts the sign-out form
- **THEN** that session no longer exists and the session cookie is cleared

#### Scenario: Remembered sign-in offered after sign-out
- **WHEN** alice, remembered, signs out of My profile
- **THEN** her remembered sign-in is still valid, and the sign-in page served next shows her card and does not resume
