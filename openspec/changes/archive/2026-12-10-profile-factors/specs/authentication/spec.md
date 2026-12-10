## ADDED Requirements

### Requirement: Passkey hand-over
A page that asks the browser for a passkey SHALL show, from the user's action until the browser answers,
a modal panel over the page naming what the browser asks for ("Use your passkey", "Create your
passkey") with a Cancel that aborts the browser's request, as Escape does; this holds for signing in
with a passkey, the passkey second factor, adding a passkey, and the proof and adding in My profile.
When the browser returns no passkey, the page SHALL say that no passkey was used and keep its form.

#### Scenario: Sign in with a passkey
- **WHEN** alice presses "Sign in with a passkey" on `/login`
- **THEN** a panel "Use your passkey" covers the page until her browser answers

#### Scenario: Cancelled
- **WHEN** alice presses Cancel on that panel
- **THEN** the browser's request is aborted, the panel closes and the page says that no passkey was used
