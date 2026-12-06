## ADDED Requirements

### Requirement: Built-in admin client needs a recent proof
The authorization endpoint SHALL issue no code for the built-in client `idp-admin` to a session that
meets the sign-in setting but proved no factor its user holds within the last 5 minutes: it SHALL send
the browser to "Confirm it's you" (`/login?enrol=proof`) with the canonical request as the return
target, or, with `prompt=none`, answer `login_required` on the redirect URI. Other clients SHALL NOT ask
for it.

#### Scenario: Right after a sign-in
- **WHEN** alice signed in with her password and authenticator code 2 minutes ago and requests an authorization for `idp-admin`
- **THEN** a code is issued

#### Scenario: Later
- **WHEN** alice's session last proved a factor 20 minutes ago and she requests an authorization for `idp-admin`
- **THEN** no code is issued and the browser is sent to `/login?enrol=proof&return=%2Foauth2%2Fauthorize%3F…`

#### Scenario: Other clients
- **WHEN** the same session requests an authorization for `wiki`
- **THEN** a code is issued
