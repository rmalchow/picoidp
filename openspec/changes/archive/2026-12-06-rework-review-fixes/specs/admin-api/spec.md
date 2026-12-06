## MODIFIED Requirements

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Strict) holding 256 random bits, stored only as a hash, and SHALL be made only by
redeeming a code of the built-in admin client whose idp session proved a factor its user holds within
the last 5 minutes. It SHALL record the factor kinds of the sign-in it was made from. It SHALL end after
1 hour without a request, 8 hours after it was made, with the idp session it was made from, whichever
way that session ends, when its user is no longer active, when the browser holding it enters the
administration again, and when a password of its user is set or deleted or a factor added, replaced or
removed, or recovery codes issued, whoever does it and from whichever session, except that a change in
My profile keeps the admin sessions made from the idp session making it; it SHALL NOT become valid
again. Each use of an admin session SHALL count as a use of that idp session. Its code
SHALL be usable once. An admin session whose factor kinds do not meet the setting SHALL NOT make its
user the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin app for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart, within 8 hours of entering
- **THEN** her idp session and her admin session are both still valid

#### Scenario: An hour away
- **WHEN** alice's admin session made no request for an hour
- **THEN** a request carrying it is answered with 401

#### Scenario: Eight hours
- **WHEN** an admin session was made 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was made from her password and TOTP code, and `second_factors` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Factor removed in My profile
- **WHEN** alice removes her authenticator app in My profile, from the idp session her admin session was made from
- **THEN** her admin session and her idp session remain

#### Scenario: Factor removed by an administrator
- **WHEN** carol removes alice's second factors while alice has an admin session
- **THEN** alice's admin session has ended

#### Scenario: Entered again
- **WHEN** alice's browser holds an admin session and enters the administration again
- **THEN** the earlier admin session has ended

#### Scenario: Proof too old
- **WHEN** alice's idp session last proved a factor 6 minutes ago and a code of `idp-admin` issued earlier is redeemed
- **THEN** no admin session is made
