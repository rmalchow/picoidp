## MODIFIED Requirements

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check of such a user, the response SHALL set a pending sign-in cookie `__Host-idp_mfa`
(host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/mfa`. The cookie SHALL be
encrypted and authenticated under the key encryption key, SHALL name the user, the password hash that was
verified, the return target and whether only a passkey completes it, and SHALL expire five minutes after
the password check; no session or other server-side state SHALL exist for it. Only a passkey SHALL
complete it when, at the password check, the sign-in policy that governs the return target requires a
passkey and the user has one; the policy that governs a return target SHALL be, for an authorization request, the effective
policy of the client it names, or the default's when it names no directory client; for a path of the admin
app on the same host, the default's; and for any other, none. `/login/mfa` SHALL offer exactly the factors the user has: a
TOTP code, a passkey, a recovery code while any remains; where only a passkey completes the sign-in, it
SHALL offer only the passkey, say that the application requires one (the administration, for a path of
the admin app), refuse any other factor as wrong, and offer a way out that ends the pending sign-in and
leads to `/login` with `/profile/security` as return target. A correct factor SHALL create the session as
sign-in does, clear the pending cookie and redirect to the return target. A wrong factor SHALL be answered
with 401 and no session. A pending sign-in that is missing, expired or altered, whose user is no longer
active, or whose user's password changed since SHALL create no session; `GET /login/mfa` without a valid
pending sign-in SHALL redirect to `/login`.

#### Scenario: TOTP accepted
- **WHEN** alice, after her password, posts the current code of her authenticator app to `/login/mfa`
- **THEN** a session is created, the pending cookie is cleared and the response redirects to the return target

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Expired
- **WHEN** alice posts a correct code six minutes after her password
- **THEN** no session is created and she is sent to `/login`

#### Scenario: Password reset meanwhile
- **WHEN** alice's password is reset between her password step and her correct code
- **THEN** no session is created

#### Scenario: Passkey only
- **WHEN** crm's effective policy requires a passkey, and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers only her passkey and says that the application requires one

#### Scenario: Code refused where a passkey is required
- **WHEN** alice's pending sign-in can be completed only by a passkey and she posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: No passkey to require
- **WHEN** crm's effective policy requires a passkey, and bob, who has only a TOTP secret, posts his password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers his TOTP code, and after it crm's authorization answers with the page saying that crm needs a passkey

#### Scenario: Lost passkey
- **WHEN** alice's pending sign-in can be completed only by a passkey and she follows "Lost your passkey?" on `/login/mfa`
- **THEN** the pending cookie is cleared and the response redirects to `/login?return=/profile/security`

#### Scenario: Profile sign-in unaffected
- **WHEN** the default requires a passkey and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers her TOTP code and her passkey

