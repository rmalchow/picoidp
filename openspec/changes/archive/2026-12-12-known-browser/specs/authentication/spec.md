## ADDED Requirements

### Requirement: Known networks
A network SHALL be the IPv4 /24 or the IPv6 /48 of the client address as the idp determines it
under its trusted proxies. The idp SHALL keep, per user, the networks the user signed in from, each
stored only as HMAC-SHA-256 under the key encryption key's purpose `idp/remember-device` of the user's
id, the bytes `net` and the network's prefix, with its last use, and SHALL NOT store the address or the
prefix. Every completed sign-in except a resume and a step-up SHALL make its network known or refresh
its last use, in the transaction that makes its session; a resume that passes its checks SHALL refresh
it. A network SHALL be known while it was used within the last 14 days. A user SHALL hold at most 20
known networks, a further one ending the least recently used. A user's known networks SHALL be
forgotten when the user is deleted and under the rules on credential changes; those unused for 14
days SHALL be deleted by the periodic purge.

#### Scenario: Learned at a sign-in
- **WHEN** alice signs in with her password from 203.0.113.17
- **THEN** a resume of her remembered sign-in from 203.0.113.200 passes the network check

#### Scenario: Step-up learns nothing
- **WHEN** alice, signed in from home, steps up for GitLab from 198.51.100.4, a network she never signed in from
- **THEN** 198.51.100.0/24 is not among her known networks

#### Scenario: Forgotten after 14 days
- **WHEN** alice last signed in or resumed from her office network 15 days ago
- **THEN** a resume of her remembered sign-in from the office fails the network check, and the purge has deleted that network

#### Scenario: Twenty-first network
- **WHEN** alice holds 20 known networks and signs in from a 21st
- **THEN** her least recently used network is no longer known and she holds 20

#### Scenario: Nothing reversible stored
- **WHEN** the `known_networks` table is read
- **THEN** no column holds an address or a prefix, and alice's and bob's rows for the same network hold different hashes

## MODIFIED Requirements

### Requirement: Password set ends other sign-ins
A password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, a factor removed or a set of recovery codes issued in My profile, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, those of the
same browser for other applications included, the user's remembered sign-ins except the one the browser
making the change holds, every grant of the user made with `offline_access`, and
the user's mail codes, SHALL forget the user's known networks except the network the change is made from,
and SHALL mail the user that the sign-in settings changed, naming no secret. The
session making the change, or the session the sign-in makes, SHALL stay, and so SHALL that browser's
remembered sign-in; an administrator's change keeps no session, no remembered sign-in and no known network of the user. A removal that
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

#### Scenario: Known networks forgotten
- **WHEN** alice knows her home and office networks and removes her authenticator app in My profile from home
- **THEN** her home network is still known and her office network is not

#### Scenario: Administrator's change forgets every network
- **WHEN** carol deletes the password of alice, who knows two networks
- **THEN** alice knows no network

### Requirement: Remember me
`/login`, `/login/password` and `/login/password-new` SHALL offer a checkbox "Remember me", unticked
unless the pending sign-in flow holds the choice; the pages of an enrolment link's flow SHALL NOT offer
it. The box SHALL be rendered hidden and shown only by the page's script where it can hold a browser
key; without that, the page SHALL say nothing about it. Every form of these pages that starts or
completes a sign-in, the passkey sign-in included, SHALL carry the choice and, once the browser key is
ready, the browser's public key and the device value. The idp SHALL accept a posted public key only when it decodes to at most
91 bytes forming an SPKI encoding of a point on P-256, decided before it enters the flow, and SHALL
otherwise treat the post as carrying no key; it SHALL accept a posted device value only when it is 43
base64url characters decoding to 32 bytes. The choice last posted SHALL be kept in the pending sign-in
flow until the sign-in completes, with the last accepted key and the device value posted beside that key; a post with the choice and no key SHALL keep the key and device value the flow holds. A
sign-in completed with the choice, a key and a device value SHALL, in the transaction that makes its session, end the
browser's remembered sign-in, whoever's, and make the browser's remembered sign-in from that session,
without the factor kind `mail` and the method `mail`, holding that key and the device value's keyed hash; when the user then holds more
than 20 remembered sign-ins, the least recently used SHALL end. A sign-in completed without the choice,
without a key or without a device value SHALL make its session alone and SHALL leave the browser's remembered sign-in,
whoever's, as it is. A sign-in that makes no session SHALL make no remembered sign-in.

#### Scenario: Off by default
- **WHEN** `/login` is served to a browser that holds no pending sign-in flow
- **THEN** it carries "Remember me" unticked and hidden until the page's script shows it

#### Scenario: Remembered
- **WHEN** alice ticks "Remember me" on `/login/password` for wiki and posts her password and then her authenticator's code
- **THEN** her browser holds a session for wiki and a remembered sign-in of alice with the factors `password totp`, and the response sets `__Host-idp_remember` for 30 days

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
- **WHEN** alice ticks "Remember me" on `/login` with her browser's key and device value, and the password page posts the choice before its script has a key ready
- **THEN** the flow keeps the key and device value posted on `/login`, and her completed sign-in makes a remembered sign-in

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

#### Scenario: No device value
- **WHEN** alice posts her correct password with "Remember me" ticked, a valid key and an empty device value, or one of 12 characters
- **THEN** her session is made and no remembered sign-in is made

#### Scenario: Twenty-first browser
- **WHEN** alice holds 20 remembered sign-ins and signs in with "Remember me" in a 21st browser
- **THEN** her least recently used remembered sign-in has ended and she holds 20

### Requirement: Browser key
The pages offering "Remember me" and the resume page SHALL carry a script served by the idp that keeps
one ECDSA P-256 key pair per browser, created with WebCrypto, its private key not extractable, stored
in the browser's IndexedDB for the idp's origin. A page offering "Remember me" SHALL create a new key
pair once the box is ticked, replacing the stored one, and post its public key; the resume page SHALL
never create one. The public key SHALL be posted as its SPKI encoding in base64url. The same pages SHALL
post a device value: the SHA-256, in base64url, of the logical core count, the platform (the user-agent
client hints' platform, else `navigator.platform`), the graphics card's vendor and model taken from
WebGL's renderer string without versions, driver, kernel or backend text (`-` where WebGL fails or the
renderer is a software one), and the time zone, joined in that order with `|`; in a browser exposing
`navigator.brave` the core count and the graphics card SHALL be `-`. The script SHALL read these
properties only on a page offering "Remember me" while the box is ticked and on the resume page, and
SHALL store neither the properties nor the device value. A signature SHALL be ECDSA with SHA-256 over
the UTF-8 bytes of the challenge, a colon and the remembered sign-in's id as a lowercase UUID, posted as
the 64-byte concatenation of `r` and `s` in base64url; a resume page whose browser holds no key SHALL
post the signature `nokey`. The idp SHALL accept as a signature only 64 bytes verifying under the
remembered sign-in's stored key, whose curve it SHALL check to be P-256 when storing and when
verifying. No private key SHALL leave the browser or be stored by the idp.

#### Scenario: A new key each time
- **WHEN** alice ticks "Remember me" in a sign-in, and a week later bob ticks it in a sign-in in the same browser
- **THEN** the two sign-ins post different public keys, and the browser holds only the second key pair

#### Scenario: Device value
- **WHEN** alice ticks "Remember me" in Chrome on a Linux laptop with 16 logical cores, an AMD Radeon 780M reported as `ANGLE (AMD, AMD Radeon 780M Graphics (radeonsi phoenix ACO), OpenGL 4.6)` and the time zone Europe/Berlin
- **THEN** the posted device value is the base64url SHA-256 of `16|Linux|AMD Radeon 780M|Europe/Berlin`, and neither it nor the properties are in the browser's storage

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
encryption key and lasts 30 days; whenever the remembered sign-in is resumed, the same value SHALL be sent
again with a new lifetime of 30 days. The cookie SHALL NOT sign anyone in by itself: a remembered sign-in
SHALL be used only through a resume signed by the key it was made with. A remembered sign-in SHALL record
its user, the methods, factor kinds, authentication time and proof time of the sign-in that made it, the
factor kinds upgrades add, the browser's public key, the device value's keyed hash (HMAC-SHA-256 under
the key encryption key's purpose `idp/remember-device` of the remembered sign-in's id and the device
value, never the value), when it was made and last resumed, and the client
address and user agent of its last use. It SHALL be valid while its user is active and not expired, and
it SHALL end 30 days after it was made or last resumed, with no maximum age; when its user is no longer
active or is deleted; when it was made by a passkey alone and passkeys may no longer sign in on their
own, at the moment that is switched off; when it is forgotten; when a resume's signature fails; when a
resume's device or network check fails; when a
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
- **WHEN** alice was remembered 25 days ago and resumes for wiki today, and then does not use the browser for 31 days
- **THEN** her remembered sign-in was valid 30 days after today's resume and has ended after them, and her next request for wiki gets the sign-in page without her card

#### Scenario: Same cookie value renewed
- **WHEN** alice's remembered sign-in is resumed
- **THEN** the response sends `__Host-idp_remember` with the value it had and a lifetime of 30 days

#### Scenario: No maximum age
- **WHEN** alice was remembered two months ago with her password and authenticator code and has resumed at least every 10 days since from her home network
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
- **THEN** no column holds a value accepted as a remembered cookie, a private key or a device value, and two remembered sign-ins made on the same machine hold different device hashes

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
SHALL hide the button when it starts, sign the challenge with the browser key and post it with the
device value without any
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
sign-in, clear its cookie, and start that flow in the same way, without looking at the device value.
After a signature that verifies, the posted device value SHALL match the remembered sign-in's keyed hash,
compared in constant time, and the client address's network SHALL be one of the user's known networks;
where the device value is missing, malformed or different, or the network is not known (a mismatch), the
idp SHALL end the remembered sign-in, clear its cookie, mail the user once that the browser no longer
remembers them, and start that flow in the same way. The mail SHALL name the browser and system of the
remembered sign-in's last use, when it was made and when the mismatch happened, and SHALL advise
changing the password or asking an administrator to end the sign-ins; it SHALL NOT contain a device
value, a hash or the client address. The device value SHALL NOT be logged, recorded in an audit event
or mailed. A signature that verifies and passes both checks SHALL, where the
browser holds a valid session of the remembered user for the target's application, leave it unchanged
and redirect to `/login/mfa` with the target; and SHALL otherwise make the browser's session for the
target's application as a completed sign-in does, with the remembered user, methods, factor kinds and
authentication time and without a proof time (a recent proof stays with the application it was given
for), move the remembered sign-in's end to 30 days later, record this use,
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
- **THEN** no session is made, alice's remembered sign-in has ended, the response clears the remembered cookie and redirects to `/login/password`, whose chip shows `alice`, and alice is not mailed

#### Scenario: Copied profile on another machine
- **WHEN** a copy of alice's browser profile, key included, resumes on a machine with another graphics card and posts a valid signature
- **THEN** no session is made, alice's remembered sign-in has ended, the response clears the remembered cookie and redirects to `/login/password` for `alice`, and alice is mailed that the browser no longer remembers her

#### Scenario: Unknown network
- **WHEN** alice's laptop, remembered at home, resumes from a café she has not signed in from within 14 days
- **THEN** her remembered sign-in has ended, she is mailed, and after signing in there with "Remember me" ticked she resumes from both home and the café

#### Scenario: Natural change
- **WHEN** alice's remembered laptop resumes after she travelled to New York and its time zone changed
- **THEN** her remembered sign-in has ended, she is mailed once, and her next request gets the password page with her name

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

### Requirement: Remembered sign-ins audited
The binary SHALL record, in the transaction that makes the change, `remember.create` when a remembered
sign-in is made, naming the application of the sign-in and whether it replaced the browser's previous
one; `remember.resume` when one is resumed, naming the application; `remember.forget` when one is
forgotten on the sign-in page (`via` `page`) or in My profile (`profile`), or ended by a signature of
`nokey` or one that did not verify (`signature`); and `remember.mismatch` when a resume's device or
network check ends one, naming only which check failed (`check` `device`, `network` or `both`). These events SHALL target the remembered sign-in's
user, SHALL name that user as actor except after a signature failure or a mismatch, where the actor SHALL be
anonymous, and SHALL NOT contain a key, challenge, signature, cookie, device value, hash or network. A resume SHALL record no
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

#### Scenario: Mismatch
- **WHEN** a resume of alice's remembered sign-in posts a valid signature and another device value from one of her known networks
- **THEN** a `remember.mismatch` event targets alice with an anonymous actor and exactly `{"check":"device"}`
