## MODIFIED Requirements

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (for a user holding no second factor, the time of the sign-in's last factor; a recovery
code only together with the mail code its flow used, and never in a step-up) and, for
the user's own overview, the client address and user agent. A session SHALL end when it has been idle
longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has
passed since authentication, when its user is no longer active, when its user is deleted, or when it
was made without a password and passkeys may no longer sign in on their own; a session ended this way
SHALL NOT become valid again when the user is re-enabled. A session found ended on use SHALL be
deleted; the others SHALL be deleted by a periodic purge.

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
- **WHEN** bob, who holds no second factor, signs in with his password
- **THEN** his session records when the password was checked

#### Scenario: Recovery code alone proves nothing
- **WHEN** alice, whose session proved nothing recently, completes a step-up with a recovery code
- **THEN** the new session records no proof

### Requirement: Step-up
`GET /login/mfa` with a valid session, a `return` target and no valid pending sign-in SHALL serve the
step-up for that target, taken under the return target rules. What the target needs SHALL be, for an
authorization request, what the `oidc` sign-in policy requires with `mfa` from its `acr_values`, and for
any other, nothing. Where the target needs nothing or the
session's stored factor kinds meet it, the response SHALL redirect to the target. Otherwise the page
SHALL offer exactly the user's factors that would count: a TOTP code and a recovery code while any
remains, while `totp` is on, and the passkeys, while `passkey` is on; where the user has none, the
response SHALL redirect to the target. It SHALL say what the application requires, a passkey where it
offers only passkeys, naming the administration for the built-in admin client's authorization request, and SHALL
offer signing in again through `/login`. `POST /login/mfa` SHALL decide what is needed again in the
same way. A correct factor SHALL complete the step-up by a new session of the same user with the old
session's authentication time, its methods those of the old session together with the factor's, and
its factor kinds the old session's with the factor's kind added, replacing the old session as a
sign-in does, and SHALL redirect to the target. The step-up SHALL require the old session to hold
`password`. A passkey answer SHALL be accepted only for a challenge the step-up issued to that
session. A wrong factor SHALL be answered with 401 and change nothing. The step-up SHALL be
throttled, counted and audited as the second-factor step; a completed step-up SHALL be counted and
audited as a completed sign-in, its event marked as a step-up.

#### Scenario: Second factor added
- **WHEN** a second factor is required, alice's session's factors are `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session is replaced by one with the methods `pwd otp mfa`, the factors `password totp` and the same authentication time, and the response redirects to the authorization request

#### Scenario: Only factors that count
- **WHEN** `second_factors` is `[passkey]`, and alice, holding a session of `password totp` and having a TOTP secret and a security key, opens the step-up for crm
- **THEN** the page offers only her security key, and a posted TOTP code is answered with 401

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session meets the setting and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, a second factor is required, and alice, holding a session of `password` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Sign-ins kept
- **WHEN** alice holds a code-flow sign-in of wiki made in her session and completes a step-up for crm
- **THEN** wiki's next refresh succeeds

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and factor kinds of the new session and the passkey kind, and marks it as a step-up

#### Scenario: Admin path not a target
- **WHEN** alice, holding a session of `password` while a second factor is required, opens `/login/mfa?return=/admin/`
- **THEN** the response redirects to `/admin/`

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues an authorization request, being that request on `/oauth2/authorize` or
carrying it as its return target, and the request names a client and one of that client's registered
redirect URIs, as the authorization endpoint identifies them at the time the page is served. Any other
page, the sign-out pages, the page reporting an internal error, and a page whose request names the
built-in admin client SHALL show no band; a band whose client cannot be read SHALL be left out and the
page served otherwise unchanged. The band SHALL show the client's logo, or a generic application icon
when it has none, then the client's display name on one line, cut with an ellipsis when it does not
fit, and no other visible text; it SHALL be no link. Assistive technology SHALL read it as "Creating an
account for" followed by the name on the sign-up pages and as "Signing in to" followed by the name on
every other page, the logo being decorative. The band SHALL take no colour from the page's theme, and
the theme's logo SHALL stay in the page header. The name SHALL reach the page only as escaped text, and
the logo only as an image at the client's host-relative logo URL, under the pages' unchanged
Content-Security-Policy.

#### Scenario: Client with a logo
- **WHEN** `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…` is served, `jellyfin` has the built-in logo `jellyfin` and `https://jellyfin.example/sso/cb` is one of its redirect URIs
- **THEN** the card begins, above the heading, with a band showing `/static/app-logos/jellyfin.svg` with an empty text alternative and the name `Jellyfin`, read by assistive technology as "Signing in to Jellyfin"

#### Scenario: Client without logo shows the generic disc
- **WHEN** the same page is served for the client `wiki`, named `Company Wiki`, which has no logo
- **THEN** the band shows the generic application icon on a muted disc and `Company Wiki`

#### Scenario: Unvalidated request shows no band
- **WHEN** `/login?return=/oauth2/authorize?client_id=payroll` is served and no client is `payroll`, or `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://evil.example/cb` is served
- **THEN** the page shows no band, and the second page still shows jellyfin's theme

#### Scenario: Later pages of the flow
- **WHEN** alice signs in from jellyfin's validated request and is sent to `/login/mfa`, bob is sent to `/login/code` or `/login/password-new` from it, or carol's session is stepped up at `/login/mfa?return=` that request
- **THEN** that page shows the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Sign-up pages
- **WHEN** nina opens `/signup` with jellyfin's validated request as return target, and later the link of the sign-up message she requested there
- **THEN** both pages show the band for `Jellyfin`, read as "Creating an account for Jellyfin"

#### Scenario: Pages without a band
- **WHEN** `/login` without a return target, `/login?return=/profile/`, or the sign-out confirmation for jellyfin is served
- **THEN** the page shows no band

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and the admin app's sign-in serves `/login?return=/oauth2/authorize?client_id=idp-admin&redirect_uri=…/admin/login/callback…`
- **THEN** the page shows no band

#### Scenario: Client changed during the flow
- **WHEN** jellyfin's redirect URI is removed while alice is on the second-factor page and she submits a wrong code
- **THEN** the page served again shows no band

#### Scenario: Band beside a themed page
- **WHEN** jellyfin's theme has a logo and an accent, jellyfin has an uploaded logo, and jellyfin's sign-in page is served
- **THEN** the header shows the theme's logo, the band shows `/client-logos/{id}?v=…` on the page's own origin with its name not drawn in the accent, and the Content-Security-Policy is the one of the same page without a band

#### Scenario: Name escaped and cut
- **WHEN** a client is named `<b>Wiki</b>` followed by 110 more characters and its sign-in page is served
- **THEN** the band shows the characters `<b>Wiki</b>` literally on one line ending in an ellipsis, and the full name is in the page's text

### Requirement: Bootstrap administrator's password
When the bootstrap creates the first administrator, the binary SHALL email that user a welcome naming
the sign-in page and carrying no code, token or other secret. While that account, the one the bootstrap
username names, has no password and its address is the bootstrap address, that address SHALL be able to
receive `sign-in` codes whether or not it is verified; no other account SHALL be. A failure to send SHALL
be logged and SHALL NOT stop the binary.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with the bootstrap settings
- **THEN** an email to the bootstrap address names `/login` and carries no secret, and posting the bootstrap username to `/login` mails it a `sign-in` code

#### Scenario: Another account at the bootstrap address
- **WHEN** the bootstrap administrator's address was changed and carl, created later without a password, has the old bootstrap address, unverified, and no open code window
- **THEN** posting `carl` to `/login` mails nothing

### Requirement: Pending sign-in flow
A sign-in SHALL keep its progress in one cookie `__Host-idp_signin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax), encrypted and authenticated under the key encryption key, with no server-side
state but its mail code. The flow SHALL hold the name as entered, the step it waits for and the return
target and, once a step proved the user, the user and the user's credential stamp: a digest of the
password hash, the email address, the TOTP secret and the passkeys. It SHALL expire 15 minutes after its
last step. Its steps SHALL be taken only in their order. A flow whose user is no longer active or whose
credential stamp changed SHALL end, and a page of the flow without a valid flow at its step SHALL clear the
cookie and redirect to `/login`. No write SHALL happen in a flow unless the stamp still matches and
every earlier step passed. A completed sign-in SHALL clear the cookie. A return target longer than 1024
bytes as the flow holds it SHALL be refused with 400 where a flow would carry it, setting no cookie.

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

### Requirement: Mail code
A mail code SHALL be six random digits, mailed to the user's address and stored only as an HMAC under a
key derived from the key encryption key, bound to the flow that asked for it, its purpose, the user and
the address. It SHALL be valid for 10 minutes, only for that flow and its purpose (`sign-in`, `confirm`
or `second-factor`, never one in place of another), only while the user is active, the address is the
one it was sent to and the user's credential stamp is unchanged. A flow SHALL hold at most one code: a
new one replaces it. A correct code SHALL be used up by a conditional update, so that it is accepted
once, and SHALL mark the address verified. Every entry SHALL be counted before the code is compared,
so that at most five entries are ever compared, parallel ones included; the fifth wrong entry SHALL end
the flow's code. A change of
the user's address, a password write and the ending of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` and `second-factor` codes each at
one a minute and ten a day per user. A capped send SHALL send nothing and leave the response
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

### Requirement: Code step
`/login/code` SHALL say "Check your email" and that the code is valid for 10 minutes, without naming the
address, and SHALL take the code, offer sending a new code and offer a way back to `/login`. It SHALL
work without scripts. An empty code SHALL be answered with 401 and not counted. A wrong code SHALL be
answered with 401 and no session. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
complete the sign-in with the methods and factor kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while `mail` is off, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out; beyond 30 requests a minute
from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Code by mail switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

### Requirement: Password set ends other sign-ins
A password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, a factor removed or a set of recovery codes issued in My profile, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, every
application sign-in of the user made with `offline_access`, and the user's mail codes, and SHALL mail the
user that the sign-in settings changed, naming no secret. The session making the change, or the session
the sign-in creates, SHALL stay; an administrator's change keeps no session of the user. A removal that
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

#### Scenario: New recovery codes
- **WHEN** alice, signed in on her laptop, issues a new set of recovery codes in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

### Requirement: Enrolment step
After the first factor, every factor the user holds and a password the flow asks for, a sign-in SHALL
add, before its session, a second factor where the flow's factor kinds do not meet what its return
target needs: a choice among the second-factor methods switched on of an authenticator app and a
passkey, and, while `mail` is on and the user holds no TOTP secret and no passkey of a method switched
on, "Email me a code instead", which mails a `second-factor` code and completes the sign-in with it. It SHALL also add what
an enrolment link names while that method is on, `second-factor` offering the same choices, and after
a recovery code SHALL offer a replacement among the methods switched on, which the user MAY decline
when the setting is met. A password SHALL be added first where an enrolment link names it, or where
the user has none and `passkey_sign_in` is off or the user has no passkey. Nothing SHALL be enrolled
before every earlier step passed. The choices SHALL be posted, never followed by a link. A new
authenticator SHALL replace the user's TOTP secret; a passkey SHALL never be removed by the flow.
Adding a factor SHALL create the session with the factor's kind added, recording the factor as
proved; the user's first second factor SHALL issue a set of recovery codes, shown once after it. A
passkey added without user verification SHALL be followed by the advice to give the key a PIN to sign
in with it alone, only while `passkey_sign_in` is on.

#### Scenario: Second factor required
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Only a passkey on
- **WHEN** `second_factors` is `[passkey]` and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the sign-in says that the server requires a passkey and offers only adding one

#### Scenario: Code by mail offered
- **WHEN** `second_factors` is `[totp, mail]` and carl, who has only a password and a verified address, posts his password
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", mails nothing yet, and choosing the mail code mails a `second-factor` code and redirects to `/login/code`

#### Scenario: Code by mail not offered to a holder
- **WHEN** `second_factors` is `[totp, mail]` and bob, who has only a password and a TOTP secret, signs in with his password and code
- **THEN** a session is created without an enrolment, and the mail code is offered nowhere in the sign-in

#### Scenario: Code by mail offered to a holder of a factor switched off
- **WHEN** `second_factors` is `[passkey, mail]` and bob, who has only a TOTP secret, signs in for crm with his password and code
- **THEN** the sign-in offers adding a passkey and "Email me a code instead", and the mailed code completes a session of `password totp mail`

#### Scenario: Nothing to add
- **WHEN** a second factor is required and alice, who has a TOTP secret, signs in with her password and code while `totp` is on
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** `second_factors` is `[totp, passkey]` and alice signs in with her password, a recovery code and the confirm code
- **THEN** the sign-in offers a new authenticator app or a passkey and "Not now", and a new authenticator replaces her old TOTP secret

#### Scenario: PIN hint
- **WHEN** `passkey_sign_in` is on and alice adds a security key that answers without user verification
- **THEN** the sign-in says the key was added as a second factor and that it signs in alone only with a PIN

#### Scenario: No PIN hint while passkeys may not sign in alone
- **WHEN** `passkey_sign_in` is off and alice adds the same key
- **THEN** no PIN advice is shown

### Requirement: Confirm code before enrolment
A sign-in SHALL require a correct `confirm` code before its enrolment step when the address is not
verified and when a user who proved only a password is about to add a first second factor, and, after a
recovery code, before its session, its password write or its enrolment step, whatever the sign-in
adds; unless the flow already used a mail code. Where "Email me a code instead" is among the
choices, the `confirm` code a first second factor after a password alone requires SHALL be sent only
once the user chooses an authenticator app or a passkey.

#### Scenario: Password alone, first factor
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password, posts her password
- **THEN** a `confirm` code is mailed and nothing is offered for enrolment until it is entered

#### Scenario: Deferred while a mail code is offered
- **WHEN** `second_factors` is `[totp, mail]`, carl, who has only a password and a verified address, posts his password and chooses "Add an authenticator app"
- **THEN** a `confirm` code is mailed then, and the authenticator app is offered after it

#### Scenario: After a sign-in code
- **WHEN** carl, without a password, passes the `sign-in` code and chooses a password, and a second factor is required
- **THEN** the enrolment step follows without a further code

#### Scenario: Recovery code with nothing to add
- **WHEN** `second_factors` is empty, alice holds a TOTP secret, and she follows `/login?enrol=password` and posts her password and a recovery code
- **THEN** a `confirm` code is mailed and no password can be chosen before it is entered
