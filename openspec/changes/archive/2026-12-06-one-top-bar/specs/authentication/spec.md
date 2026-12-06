## ADDED Requirements

### Requirement: Page top bar
Every server-rendered page SHALL begin with a top bar across the window's full width, drawn to the same
written values as the profile and admin apps' top bar: height, padding, bottom border, opaque background,
no shadow. Its left SHALL hold the brand the theming capability defines, linking to `/`. When a page of the
sign-in flow is rendered for a request with a valid session, or for the session the response starts, its
right SHALL hold
the user's avatar, or else their initials, and display name as one control that opens, without script, a
menu offering "My profile" (`/profile/`) and "Sign out" (`/logout`); otherwise, and on the attributions page,
which is the same for every visitor, the right SHALL be empty. The
card SHALL stay below the bar, the client band inside the card; on a narrow window the card SHALL start
directly below the bar.

#### Scenario: Signed out
- **WHEN** `/login` is served to a request without a session
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Signed in
- **WHEN** alice, signed in, opens `/logout`
- **THEN** the top bar's right holds her avatar or initials and display name, opening a menu with "My profile" and "Sign out"

#### Scenario: Session started by the page's response
- **WHEN** bob completes his first authenticator in a sign-in and is shown his recovery codes
- **THEN** that page carries the account menu

#### Scenario: Phone
- **WHEN** `/login` is shown 390 pixels wide
- **THEN** the card starts directly below the top bar, not centred in the window

### Requirement: Form errors
A page's error SHALL be shown below its heading and introduction, above its form. When the error is about
one input, that input SHALL be marked invalid to assistive technology, described by the error, and drawn
with the error colour.

#### Scenario: Wrong password
- **WHEN** alice posts a wrong password on `/login/password`
- **THEN** "Wrong username or password." stands below the heading, and the password field carries `aria-invalid="true"` and points to the error

#### Scenario: Passwords differ
- **WHEN** a new password and its repetition differ on `/login/password-new`
- **THEN** the error stands below the heading and the repetition field is marked invalid

#### Scenario: Error not about a field
- **WHEN** a passkey is refused on the second-factor page
- **THEN** the error stands below the heading and no field is marked invalid
