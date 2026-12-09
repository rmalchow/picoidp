## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and, while passkeys can sign in on their own, the passkey sign-in. `POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor, one with no password and no passkey that may
sign in on its own for the return target, whose address may receive sign-in codes, it SHALL continue with the code step for a
`sign-in` code. Every other name SHALL be answered alike, in content, flow cookie size and timing: a
redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name with a
link back to the first page ("Not you?"), a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in on the same condition, and "Forgot your password?". Without a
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
the same user for other applications, end those of other users, and redirect to the return target; for a user whose email is not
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
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`
- **THEN** the three responses have the same status and redirect, and their flow cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and offers "Not you?"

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

### Requirement: Sessions
A browser SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax, without an expiry, so that it ends with the browser) holding 256 random bits, the browser
token; the database SHALL store only its SHA-256 hash, with each of the browser's sessions. A browser
SHALL hold at most one session per application. Every completed sign-in and step-up SHALL issue a new
browser token, under which the browser's other valid sessions of the same user SHALL stay valid; the
browser's sessions of any other user SHALL end, and the previous token SHALL name no session afterwards.
A sign-in or step-up of the user a valid session belongs to, for its application in its browser, SHALL
keep the session's id; any other sign-in for that application SHALL end the browser's session for it, if
any, and make a new one. A session SHALL record its application, the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (for a user holding no second factor, the time of the sign-in's last factor; a recovery
code only together with the mail code its flow used, and never in a step-up) and, for
the user's own overview, the client address and user agent. A session SHALL end when it has been idle
longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has
passed since authentication, when its user is no longer active, when its user is deleted, when its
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

### Requirement: Root page
`GET /` SHALL redirect to `/profile/` when the browser holds a valid session for My profile and to
`/login` otherwise.

#### Scenario: Not signed in
- **WHEN** `GET /` arrives without a session cookie
- **THEN** the response redirects to `/login`

#### Scenario: Signed in
- **WHEN** `GET /` arrives from a browser holding a valid session for My profile
- **THEN** the response redirects to `/profile/`

#### Scenario: Signed in to another application only
- **WHEN** `GET /` arrives from a browser holding only a session for wiki
- **THEN** the response redirects to `/login`

### Requirement: Sign-out
`/logout` SHALL act on the browser's session for the application of its `return` target, taken under
the return target rules, My profile's without one. `GET /logout` SHALL show a confirmation form headed
by the question naming that application ("Sign out of My profile?", "Sign out of Wiki?"), with no
further sentence, a "Sign out" button and "Cancel"; `POST
/logout` SHALL end that session and revoke every grant made in it, an admin session included, SHALL
clear the admin session cookie of the base host when the admin app's session ended, and SHALL redirect
to `/login` carrying the return target. The browser's sessions for other applications SHALL stay; the
session cookie SHALL be cleared only when the browser then holds no valid session. Without a session for
that application, `GET` and `POST /logout` SHALL redirect to `/login` with the return target and end
nothing.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for wiki, posts the sign-out form of `/logout`
- **THEN** her session for My profile no longer exists, her session for wiki is valid, and the response redirects to `/login`

#### Scenario: Sign-out of an application
- **WHEN** bob, refused by wiki's client gate, follows "Sign out" to `/logout?return=` wiki's authorization request and posts the form
- **THEN** his session for wiki and its grants have ended, his session for My profile is valid, and the response redirects to `/login` with wiki's request as return target

#### Scenario: Confirmation names the application
- **WHEN** alice opens `/logout?return=` the authorization request of the client named "Wiki"
- **THEN** the page asks "Sign out of Wiki?" and offers "Sign out" and "Cancel", and says nothing more

#### Scenario: Last session
- **WHEN** alice, whose browser holds only her session for My profile, posts the sign-out form
- **THEN** that session no longer exists and the session cookie is cleared

### Requirement: Sign-in events audited
The binary SHALL record an audit event for every completed sign-in (`signin.success`), every failed
password, passkey, second-factor or mail code check of an attempt the throttle admitted
(`signin.failure`), every "Forgot your password?" request the throttle admitted
(`user.password.reset.request`), and a refusal by the throttle (`signin.throttled`) when one of the keys
refusing it has not been refused since its last admitted attempt. Input refused before the throttle is
asked SHALL record nothing. An event SHALL target the user when the entered name, the pending sign-in,
the passkey or the session resolves to one, and SHALL have no target otherwise; a refusal of the first
sign-in page, whose name is never looked up, SHALL have no target and SHALL name the step `password`. Its actor SHALL be the user for a completed sign-in and for a
signed-in user's own request, and anonymous otherwise. Its detail SHALL name the step and MAY name the
reason or the factor; it SHALL NOT contain the entered name, a password, code, token, link or cookie.
A completed sign-in's detail SHALL name the application of its session: `profile`, `admin`, or the
client's client id. A completed sign-in's event SHALL be recorded in the transaction that creates the session; any other
event that cannot be recorded SHALL be logged and SHALL NOT change the response. Recording SHALL NOT
make the responses or their timing differ where the sign-in and "Forgot your password?" rules require them to be the
same.

#### Scenario: Wrong password
- **WHEN** a wrong password for `alice` is posted to `/login`
- **THEN** a `signin.failure` event targets alice with an anonymous actor and the step `password`

#### Scenario: Unknown name
- **WHEN** `hunter2` is posted as the name to `/login` and names no user
- **THEN** a `signin.failure` event without target is recorded, and no event contains `hunter2`

#### Scenario: Completed sign-in
- **WHEN** alice signs in with her password and TOTP code at wiki's authorization request
- **THEN** one `signin.success` event targets alice, names her as actor and records the methods `pwd otp mfa` and the application `wiki`

#### Scenario: Wrong second factor
- **WHEN** alice posts a wrong TOTP code to `/login/mfa`
- **THEN** a `signin.failure` event targets alice with the step `second_factor` and does not contain the code

#### Scenario: Wrong email code
- **WHEN** bob posts a wrong code to `/login/code`
- **THEN** a `signin.failure` event targets bob with the step `code`

#### Scenario: Throttle refusals recorded once
- **WHEN** ten sign-ins for `alice` are refused with 429 within the delay after her fifth failure
- **THEN** one `signin.throttled` event targets alice

#### Scenario: Self-service reset request
- **WHEN** alice chooses "Forgot your password?" on the password page for `alice`
- **THEN** a `user.password.reset.request` event targets alice with an anonymous actor and `{"via":"forgot"}`, and the page is the same as for an unknown name

#### Scenario: Refused before the throttle
- **WHEN** bob posts an empty code to `/login/code` twenty times
- **THEN** no `signin.failure` event is recorded for these posts

### Requirement: Step-up
`GET /login/mfa` with a `return` target and no valid pending sign-in SHALL serve the step-up for that
target, taken under the return target rules, of the browser's session for the target's application;
the browser's sessions for other applications SHALL NOT be stepped up or consulted, and without a
session for that application the response SHALL redirect to `/login` with the target. What the target needs SHALL be its
effective requirement under the `oidc` capability: for an authorization request its client's, with
`mfa` from its `acr_values`, and for any other target the server's sign-in setting. Where the session's
stored factor kinds meet it, the response SHALL redirect to the target. Otherwise the page SHALL offer
exactly the user's factors that would count: a TOTP code and a recovery code while any remains, while
`totp` is among the requirement's methods, and the passkeys, while `passkey` is, asked with user
verification `required` where the requirement asks it; where the user has none, the response SHALL
redirect to the target. It SHALL say what the application requires, a passkey where it
offers only passkeys, naming the administration for the built-in admin client's authorization request, and SHALL
offer signing in again through `/login`. `POST /login/mfa` SHALL decide what is needed again in the
same way. A correct factor SHALL complete the step-up on the same session, keeping its id and its
authentication time, its methods becoming those it held together with the factor's and its factor
kinds those it held with the factor's kind added, under a new browser token as a sign-in issues, and
SHALL redirect to the target. The step-up SHALL require the session to hold `password`. A passkey answer SHALL be accepted only for a challenge the step-up issued to that
session. A wrong factor SHALL be answered with 401 and change nothing. The step-up SHALL be
throttled, counted and audited as the second-factor step; a completed step-up SHALL be counted and
audited as a completed sign-in, its event marked as a step-up.

#### Scenario: Second factor added
- **WHEN** crm requires a second factor, alice's session's factors are `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session for crm keeps its id and the same authentication time and now has the methods `pwd otp mfa` and the factors `password totp`, and the response redirects to the authorization request

#### Scenario: Only factors that count
- **WHEN** crm requires a second factor with `second_factor_methods` `[passkey]`, and alice, holding a session of `password totp` and having a TOTP secret and a security key, opens the step-up for crm
- **THEN** the page offers only her security key, and a posted TOTP code is answered with 401

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session meets the setting and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, no second factor is required by the server, and alice, holding a session of `password` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Grants kept
- **WHEN** alice holds a code-flow grant of crm made in her session for crm and completes a step-up for crm
- **THEN** crm's next refresh succeeds, and its ID token carries the same `sid`

#### Scenario: Other applications untouched
- **WHEN** alice's browser holds sessions of `password` for My profile and for crm, and she completes a step-up for crm with her authenticator's code
- **THEN** her session for My profile still has the factors `password`

#### Scenario: No session for the target's application
- **WHEN** alice's browser holds only a session for My profile and she opens `/login/mfa?return=` crm's authorization request
- **THEN** the response redirects to `/login` with crm's request as return target

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and factor kinds of the stepped-up session and the passkey kind, and marks it as a step-up

#### Scenario: Other targets judged by the server's setting
- **WHEN** alice, who has a TOTP secret, holds a session for My profile of `password` while the server requires no second factor, and opens `/login/mfa?return=/admin/`
- **THEN** the response redirects to `/admin/`, whose entry's authorization judges the admin app's requirement

### Requirement: Password set ends other sign-ins
A password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, a factor removed or a set of recovery codes issued in My profile, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, those of the
same browser for other applications included, every grant of the user made with `offline_access`, and
the user's mail codes, and SHALL mail the user that the sign-in settings changed, naming no secret. The
session making the change, or the session the sign-in makes, SHALL stay; an administrator's change
keeps no session of the user. A removal that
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

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; while the browser holds a session for the return target's application
it SHALL show that session's user's name with "Cancel" in place of the name field. In place of the sign-in page's heading, message and sign-up link it SHALL say what the
link is for ("Change your password", "Confirm it's you", …) and, unless it only proves, that the user
confirms it is them first. Its form SHALL start a sign-in that asks the first factor and one held factor as
always, then adds what the link names where its method is among the server's `second_factor_methods`,
then makes the session for the return target's application as a sign-in does. `proof` ("Confirm it's
you") SHALL add nothing beyond what the sign-in itself requires: the session records the held factor
proved; after a recovery code, the time of the `confirm` code that
followed it. With a session for the return target's application, the flow SHALL be completed only by
that session's user: another user's correct password or passkey SHALL be refused as a wrong one. A
session for another application SHALL neither lock the flow nor be changed by it.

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
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a heading and a message
- **THEN** the page says "Change your password" and "First confirm it's you.", without the theme's heading and message and without "No account? Create one"

#### Scenario: Session of another application
- **WHEN** alice's browser holds only her session for wiki and opens `/login?enrol=password&return=/profile/security`
- **THEN** the page shows the name field, not alice's name with "Cancel"

### Requirement: Page top bar
Every server-rendered page SHALL begin with a top bar across the window's full width, drawn to the same
written values as the profile and admin apps' top bar: height, padding, bottom border, opaque background,
no shadow. Its left SHALL hold the brand the theming capability defines, linking to `/`. When a page of the
sign-in flow is rendered for a browser holding a valid session for the page's application, that of its
return target, or for the session the response makes, its right SHALL hold
the user's avatar, or else their initials, and display name as one control that opens, without script, a
menu offering "My profile" (`/profile/`) and "Sign out" (`/logout`, carrying the page's return target
when it has one); otherwise, and on the attributions page,
which is the same for every visitor, the right SHALL be empty. The
card SHALL stay below the bar, the client band inside the card; on a narrow window the card SHALL start
directly below the bar.

#### Scenario: Signed out
- **WHEN** `/login` is served to a request without a session
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Signed in
- **WHEN** alice, signed in to My profile, opens `/logout`
- **THEN** the top bar's right holds her avatar or initials and display name, opening a menu with "My profile" and "Sign out"

#### Scenario: Signed in to another application only
- **WHEN** alice's browser holds only a session for wiki and opens `/login?return=/profile/`
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Session started by the page's response
- **WHEN** bob completes his first authenticator in a sign-in and is shown his recovery codes
- **THEN** that page carries the account menu

#### Scenario: Phone
- **WHEN** `/login` is shown 390 pixels wide
- **THEN** the card starts directly below the top bar, not centred in the window


### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on a session (sign-out) SHALL also carry a token bound to the browser token, the same for the forms
of every application in that browser, and SHALL be refused with 403 without a matching one; a form
loaded before a sign-in in another tab issued a new browser token SHALL be refused that way, as an
expired form. The sign-in, second-factor, passkey sign-in, code, "Forgot your
password?", new-password and sign-up forms, the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or not the request carries a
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

## ADDED Requirements

### Requirement: Session per application
Every session SHALL be for exactly one application: a client, the admin app (the built-in client
`idp-admin`), or My profile. The application of a return target SHALL be the client named by
`client_id` when the target is an authorization request (`/oauth2/authorize?…`) of a known client, the
admin app for `idp-admin`, and My profile for every other target. A sign-in, a step-up, an enrolment
link and `/logout` SHALL act on the browser's session for the application of their return target;
`/`, `/profile/` and `/api/me/` on the session for My profile; the authorization endpoint on the session
for its client. A session SHALL NOT be used for another application: a browser without a session for
an application SHALL be treated as signed out there, whatever other sessions it holds.

#### Scenario: My profile does not open the wiki
- **WHEN** bob signs in at `/login?return=/profile/` and then opens wiki, which sends him to `/oauth2/authorize?client_id=wiki…`
- **THEN** the response redirects to `/login` with wiki's request as return target

#### Scenario: Two applications, two sign-ins
- **WHEN** bob then signs in at that page
- **THEN** his browser holds a session for My profile and one for wiki, and wiki's next authorization request issues a code without a form

#### Scenario: Administration is its own application
- **WHEN** carol, holding a session for My profile, chooses "Administration" in My profile
- **THEN** the admin app's entry leads to the sign-in page whose return target is the admin app's authorization request

#### Scenario: Unknown client in the return target
- **WHEN** alice signs in at `/login?return=/oauth2/authorize?client_id=nosuch…`
- **THEN** the session made is for My profile
