## MODIFIED Requirements

### Requirement: Sign-up settings
The sign-in setting SHALL carry the sign-up fields `allow_signup` and `require_approval`, each true, false
or unset, and `signup_folder_id`, a folder or unset, server-wide and with no per-client values; an unset
`allow_signup` or `require_approval` SHALL mean false, and an unset `signup_folder_id` no folder. Sign-up
SHALL be open exactly when the effective `allow_signup` is true and the effective sign-up folder exists,
whatever the page's return target. A deleted sign-up folder SHALL leave sign-up closed.

#### Scenario: Open for every return target
- **WHEN** `allow_signup` is on and the folder `signups` exists
- **THEN** sign-up is open for `/login?return=/oauth2/authorize?client_id=crm…` and for `/login?return=/profile/`, both into `signups`

#### Scenario: No folder
- **WHEN** `allow_signup` is on and no sign-up folder is set
- **THEN** sign-up is closed

#### Scenario: Folder deleted
- **WHEN** `allow_signup` is on with the folder `signups`, and `signups` is deleted
- **THEN** sign-up is closed

### Requirement: Sign-up form
`/login` SHALL offer a link to `/signup` carrying its return target exactly when sign-up is open. `GET /signup` SHALL show, while sign-up is open, a form taking a
username, an email address, an optional display name defaulting to the username, and the password twice;
otherwise it SHALL redirect to `/login` with the same return target. `POST /signup` SHALL be refused with
403 and send nothing while sign-up is closed. It SHALL apply the directory's rules for users
and the rules for a new password, refuse two differing passwords and a username another user has, and
answer a refusal with the form, the values kept except the passwords and any value over its maximum
under the form request limits, and the refusal at its field.
Otherwise it SHALL email a sign-up link to the address and answer with a page saying so, identically
whether or not the address belongs to a user. It SHALL create no user.

#### Scenario: Link offered
- **WHEN** sign-up is open and `/login?return=/oauth2/authorize?client_id=crm…` is served
- **THEN** the page links to `/signup?return=` followed by the same return target

#### Scenario: Link not offered
- **WHEN** sign-up is closed and `/login` is served
- **THEN** the page offers no sign-up

#### Scenario: Taken username
- **WHEN** `alice` exists and `alice` is posted to `/signup` with a valid address and password
- **THEN** the form is shown again with the address kept and the username refused as taken, and no email is sent

#### Scenario: Known address not revealed
- **WHEN** `alice@example.org` belongs to alice and `nina` with `alice@example.org` is posted to `/signup`
- **THEN** the answer is the same as for an unknown address, and the link is emailed to `alice@example.org`

#### Scenario: Nothing reserved
- **WHEN** `nina` is posted to `/signup` and the link is never used
- **THEN** no user `nina` exists, and `nina` may still be chosen by anyone

#### Scenario: Closed meanwhile
- **WHEN** the form is posted after sign-up was closed
- **THEN** the response is 403 and no email is sent

#### Scenario: Over-long username not kept
- **WHEN** a username of 5000 characters is posted to `/signup` with a valid address and password
- **THEN** the form is shown again with the username field empty and refused as too long, the address kept, and no email is sent


### Requirement: Account creation
`GET /signup/verify` SHALL show, for a usable link, a form confirming the account to be created and asking
for its password, and SHALL create nothing; `POST /signup/verify` SHALL create it only when the password
given matches the pending sign-up's, and SHALL otherwise show the form again and create nothing; these password
checks SHALL be throttled per pending sign-up. Both SHALL decide on the state at that time: a token
that names no unexpired pending sign-up, or one whose pending sign-up holds a password hash under an
unknown pepper, SHALL be answered with a page saying that the link is invalid or
has expired; a pending sign-up whose user was
created before, even if since deleted, or one whose username and email address together belong to a user,
SHALL be answered with a page saying the account exists and offering to sign in; sign-up closed SHALL be answered with a page saying so; a username or email address another user
has SHALL lead to the sign-up form with the values kept except the password and the refusal at its field.
Otherwise the user SHALL be created once, enabled, in the effective sign-up folder at that time,
with the pending sign-up's password and its email verified, in one transaction with its audit events, which SHALL name the user as actor
and record that it signed up and that its email was verified by the sign-up. Where the effective `require_approval` is false, the user SHALL be
approved at creation, a session SHALL be created as by a password sign-in, at the level `password`, and the response SHALL
redirect to the pending sign-up's return target, accepted under the return-target rules at that time; where it is
true, the user SHALL await approval and the response SHALL be
a page saying so.

#### Scenario: Link opened by a mail scanner
- **WHEN** a mail gateway requests nina's link with `GET`
- **THEN** no user is created and no session is created

#### Scenario: Created without approval
- **WHEN** the effective `require_approval` is false and nina confirms her link
- **THEN** nina exists in the sign-up folder, approved, with her email verified, the browser holds a session of nina with the methods `pwd` and the level `password`, and the response redirects to the return target

#### Scenario: Created awaiting approval
- **WHEN** the effective `require_approval` is true and nina confirms her link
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
- **WHEN** `allow_signup` was switched off, or its sign-up folder deleted, after nina signed up
- **THEN** her confirmation creates nothing and the page says that sign-up is not offered

#### Scenario: Audited
- **WHEN** nina's account is created from her link
- **THEN** a `user.create` event, a `user.password.set` event with detail `{"via":"signup"}` and a `user.email.verified` event with detail `{"via":"signup"}` name nina as actor, and none names a client

