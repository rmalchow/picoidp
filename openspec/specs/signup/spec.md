# signup Specification

## Purpose
TBD - created by archiving change self-signup. Update Purpose after archive.
## Requirements
### Requirement: Sign-up settings
The sign-in policy SHALL carry the sign-up fields `allow_signup` and `require_approval`, each true, false
or unset, and `signup_folder_id`, a folder or unset, under the sign-in policy's override rule; an unset
`signup_folder_id` on the default SHALL mean no folder. The sign-up scope of a page SHALL be the
directory client named by the page's accepted return target when that target is an authorization request,
and the default otherwise. Sign-up SHALL be open for a scope exactly when its effective `allow_signup` is
true and its effective sign-up folder exists. A deleted sign-up folder SHALL leave sign-up closed for every
scope whose effective folder it is, and SHALL NOT be replaced by another scope's folder.

#### Scenario: Client opens sign-up
- **WHEN** the default sets nothing and lets clients override `allow_signup` and `signup_folder_id`, and crm sets `allow_signup` on and the folder `crm-signups`
- **THEN** sign-up is open for `/login?return=/oauth2/authorize?client_id=crm…` into `crm-signups`, and closed for `/login?return=/profile/`

#### Scenario: No folder
- **WHEN** the default sets `allow_signup` on and no sign-up folder
- **THEN** sign-up is closed for the default

#### Scenario: Client's folder deleted
- **WHEN** the default sets `allow_signup` on and the folder `signups` and lets clients override the folder, crm sets the folder `crm-signups`, and `crm-signups` is deleted
- **THEN** sign-up is closed for crm and open for the default

#### Scenario: Locked folder
- **WHEN** the default sets the folder `signups` without letting clients override it, and crm keeps its own folder `crm-signups`
- **THEN** sign-up for crm creates users in `signups`

#### Scenario: Unknown client
- **WHEN** the return target is `/oauth2/authorize?client_id=nope` and no client `nope` exists
- **THEN** the sign-up scope is the default

### Requirement: Sign-up form
`/login` SHALL offer a link to `/signup` carrying its return target exactly when sign-up is open for its
scope. `GET /signup` SHALL show, while sign-up is open for its return target's scope, a form taking a
username, an email address, an optional display name defaulting to the username, and the password twice;
otherwise it SHALL redirect to `/login` with the same return target. `POST /signup` SHALL be refused with
403 and send nothing while sign-up is closed for the scope. It SHALL apply the directory's rules for users
and the rules for a new password, refuse two differing passwords and a username another user has, and
answer a refusal with the form, the values kept except the passwords and any value over its maximum
under the form request limits, and the refusal at its field.
Otherwise it SHALL email a sign-up link to the address and answer with a page saying so, identically
whether or not the address belongs to a user. It SHALL create no user.

#### Scenario: Link offered
- **WHEN** sign-up is open for crm and `/login?return=/oauth2/authorize?client_id=crm…` is served
- **THEN** the page links to `/signup?return=` followed by the same return target

#### Scenario: Link not offered
- **WHEN** sign-up is closed for the default and `/login` is served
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
- **WHEN** the form is posted after sign-up was closed for its scope
- **THEN** the response is 403 and no email is sent

#### Scenario: Over-long username not kept
- **WHEN** a username of 5000 characters is posted to `/signup` with a valid address and password
- **THEN** the form is shown again with the username field empty and refused as too long, the address kept, and no email is sent

### Requirement: Sign-up email
The sign-up email SHALL contain no value entered on the form. The idp
SHALL send at most 30 sign-up emails per minute in total; a request beyond that SHALL be answered as one
within it, SHALL send nothing and store nothing, and SHALL log a warning that names no address.

#### Scenario: Nothing echoed
- **WHEN** `nina` with the display name `Win a prize at evil.example` signs up with `nina@example.org`
- **THEN** the email's subject and body contain neither `nina`, `Win a prize at evil.example` nor `nina@example.org`

#### Scenario: Cap reached
- **WHEN** 30 sign-up emails were sent within the current minute and a 31st valid sign-up is posted from another client address
- **THEN** the answer is the same as for the others, no email is sent, no pending sign-up is stored, and the log names no address

### Requirement: Sign-up link
A pending sign-up SHALL hold the username, email address and display name entered, the password only in
its stored hashed form, the return target, the identifier the user will be created with, and the hash of
a random token of at least 256 bits; it SHALL expire 24 hours after it was stored and SHALL be deleted
after it expired. The sign-up link SHALL lead to `/signup/verify` carrying that token and nothing else.
Neither the token, the link nor the password SHALL be logged or stored.

#### Scenario: Short link
- **WHEN** nina signs up with a return target of 2 000 characters
- **THEN** her link is `/signup/verify?token=` followed by 43 characters, and after creation she is sent to that return target

#### Scenario: No password in the link
- **WHEN** nina signs up with the password `correct horse`
- **THEN** neither the link nor the stored pending sign-up contains `correct horse`

#### Scenario: Token not stored
- **WHEN** nina signs up
- **THEN** the token of her link appears in no table and no log

#### Scenario: Expired link
- **WHEN** nina opens her link 25 hours after signing up
- **THEN** the page says the link is invalid or has expired, and no user is created

#### Scenario: Expired sign-up deleted
- **WHEN** nina's pending sign-up expired and the periodic purge has run
- **THEN** it is no longer stored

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

### Requirement: Access after sign-up
Sign-up SHALL write no ACL entry and no group membership for the new user: the user SHALL hold exactly
what its principals hold, the sign-up folder and the folders above it included, as for any user.

#### Scenario: Admitted through a folder above
- **WHEN** the default's sign-up folder is `/people/signups` without approval, wiki's principals list the folder `/people`, and nina signs up from `/login?return=/profile/`
- **THEN** nina's authorization for wiki is admitted

#### Scenario: Not admitted
- **WHEN** the default's sign-up folder is `/signups` without approval, wiki's principals are the folder `/staff` and the group `wiki-editors`, and nina signs up
- **THEN** nina's authorization for wiki is refused as for any user wiki does not admit

### Requirement: Approval
When a user is created awaiting approval, every active user holding `write` on that user SHALL be emailed
the user's name, email address and folder and a link to the user in the admin app, each at most once an
hour, a later email to the same approver within the hour not being sent; when no such user exists, a
warning SHALL be logged. When a user is approved and is then active, the user SHALL be emailed that they
may sign in. These emails SHALL NOT delay the response that caused them. Rejecting a sign-up SHALL be
deleting the user.

#### Scenario: Approvers mailed
- **WHEN** uma holds `write` recursively on `signups`, the group `admins` holds `admin` recursively on the root, and nina is created in `signups` awaiting approval
- **THEN** uma and every active member of `admins` receive an email naming nina with a link to her in the admin app, and nina receives none

#### Scenario: Non-recursive entry on the folder
- **WHEN** pat's only entry is a non-recursive `write` on the folder `signups`, and nina is created there awaiting approval
- **THEN** pat receives no email

#### Scenario: Approvers mailed once an hour
- **WHEN** uma was mailed about nina, and ten minutes later omar is created awaiting approval in `signups`
- **THEN** uma receives no email about omar

#### Scenario: Approved user mailed
- **WHEN** uma approves nina
- **THEN** nina receives an email saying that she may sign in

#### Scenario: Disabled user approved
- **WHEN** nina, awaiting approval, was disabled, and uma approves her
- **THEN** nina receives no email

