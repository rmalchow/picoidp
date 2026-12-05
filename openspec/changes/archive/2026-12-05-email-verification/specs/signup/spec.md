## MODIFIED Requirements

### Requirement: Account creation
`GET /signup/verify` SHALL show, for a usable link, a form confirming the account to be created and asking
for its password, and SHALL create nothing; `POST /signup/verify` SHALL create it only when the password
given matches the pending sign-up's, and SHALL otherwise show the form again and create nothing; these password
checks SHALL be throttled per pending sign-up. Both SHALL decide on the state at that time: a token
that names no unexpired pending sign-up, or one whose pending sign-up holds a password hash under an
unknown pepper, SHALL be answered with a page saying that the link is invalid or
has expired; a pending sign-up whose user was
created before, even if since deleted, or one whose username and email address together belong to a user,
SHALL be answered with a page saying the account exists and offering to sign in; sign-up closed for the
return target's scope SHALL be answered with a page saying so; a username or email address another user
has SHALL lead to the sign-up form with the values kept except the password and the refusal at its field.
Otherwise the user SHALL be created once, enabled, in the scope's effective sign-up folder at that time,
with the pending sign-up's password and its email verified, in one transaction with its audit events, which SHALL name the user as actor
and record that it signed up and that its email was verified by the sign-up. Where the scope's effective `require_approval` is false, the user SHALL be
approved at creation, a session SHALL be created as by a password sign-in, and the response SHALL
redirect to the pending sign-up's return target, accepted under the return-target rules at that time; where it is
true, the user SHALL await approval and the response SHALL be
a page saying so.

#### Scenario: Link opened by a mail scanner
- **WHEN** a mail gateway requests nina's link with `GET`
- **THEN** no user is created and no session is created

#### Scenario: Created without approval
- **WHEN** crm's effective `require_approval` is false and nina confirms her link
- **THEN** nina exists in crm's sign-up folder, approved, with her email verified, the browser holds a session of nina with the methods `pwd`, and the response redirects to the return target

#### Scenario: Created awaiting approval
- **WHEN** crm's effective `require_approval` is true and nina confirms her link
- **THEN** nina exists awaiting approval with her email verified, no session is created, and the page says that the account awaits approval

#### Scenario: Link without the password
- **WHEN** someone holding nina's link but not her password confirms it with a wrong password
- **THEN** no user and no session are created, and the confirmation form is shown again

#### Scenario: Unknown token
- **WHEN** `/signup/verify` is opened with a token that names no pending sign-up, or with nina's token altered by one character
- **THEN** the page says the link is invalid or has expired, and the response is not a server error

#### Scenario: Link used twice
- **WHEN** nina confirms her link a second time
- **THEN** nothing is created and the page says the account exists, offering to sign in

#### Scenario: Rejected user replays the link
- **WHEN** nina's account was deleted after she confirmed her link, and she confirms it again within 24 hours
- **THEN** no user is created

#### Scenario: Username taken meanwhile
- **WHEN** another user took `nina` between nina's sign-up and her confirmation
- **THEN** the sign-up form is shown with her address and display name kept and the username refused as taken, and no user is created

#### Scenario: Sign-up closed meanwhile
- **WHEN** crm's `allow_signup` was switched off, or its sign-up folder deleted, after nina signed up
- **THEN** her confirmation creates nothing and the page says that sign-up is not offered

#### Scenario: Audited
- **WHEN** nina's account is created from her link
- **THEN** a `user.create` event, a `user.password.set` event with detail `{"via":"signup"}` and a `user.email.verified` event with detail `{"via":"signup"}` name nina as actor
