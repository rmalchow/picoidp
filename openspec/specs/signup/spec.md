# signup Specification

## Purpose
TBD - created by archiving change self-signup. Update Purpose after archive.
## Requirements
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
username, an email address and an optional display name defaulting to the username, and no password;
otherwise it SHALL redirect to `/login` with the same return target. `POST /signup` SHALL be refused with
403 and send nothing while sign-up is closed. It SHALL apply the directory's rules for users
and refuse a username another user has, and
answer a refusal with the form, the values kept except any value over its maximum
under the form request limits, and the refusal at its field.
Otherwise it SHALL email a sign-up link to the address and answer with a page saying so, identically
whether or not the address belongs to a user. It SHALL create no user.

#### Scenario: Link offered
- **WHEN** sign-up is open and `/login?return=/oauth2/authorize?client_id=crm…` is served
- **THEN** the page links to `/signup?return=` followed by the same return target

#### Scenario: Link not offered
- **WHEN** sign-up is closed and `/login` is served
- **THEN** the page offers no sign-up

#### Scenario: No password asked
- **WHEN** `GET /signup` is served while sign-up is open
- **THEN** the form has no password field

#### Scenario: Taken username
- **WHEN** `alice` exists and `alice` is posted to `/signup` with a valid address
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
- **WHEN** a username of 5000 characters is posted to `/signup` with a valid address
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
A pending sign-up SHALL hold the username, email address and display name entered, the return target,
the identifier the user will be created with, and the hash of a random token of at least 256 bits, and
no password; it SHALL expire 24 hours after it was stored and SHALL be deleted
after it expired. The sign-up link SHALL lead to `/signup/verify` carrying that token and nothing else.
Neither the token nor the link SHALL be logged or stored.

#### Scenario: Short link
- **WHEN** nina signs up with a return target of 2 000 characters
- **THEN** her link is `/signup/verify?token=` followed by 43 characters, and after sign-in she is sent to that return target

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
`GET /signup/verify` SHALL show, for a usable link, a form confirming the account to be created, and
SHALL create nothing; `POST /signup/verify` SHALL create it. Both SHALL decide on the state at that time:
a token that names no unexpired pending sign-up SHALL be answered with a page saying that the link is
invalid or has expired; a pending sign-up whose user was
created before, even if since deleted, or one whose username and email address together belong to a user,
SHALL be answered with a page saying the account exists and offering to sign in; sign-up closed SHALL be answered with a page saying so; a username or email address another user
has SHALL lead to the sign-up form with the values kept and the refusal at its field.
Otherwise the user SHALL be created once, enabled, in the effective sign-up folder at that time,
without a password and with its email verified, in one transaction with its audit events, which SHALL name the user as actor
and record that it signed up and that its email was verified by the sign-up. Where the effective `require_approval` is false, the user SHALL be
approved at creation and the response SHALL continue in the sign-in flow for the user at the choice of a
new password, the email step counting as done and the pending sign-up's return target as the flow's,
so that the session is created only once the password is set and what the return target's effective
requirement asks is enrolled; the password set there SHALL be audited with the detail `{"via":"signup"}`. Where it is
true, the user SHALL await approval and the response SHALL be
a page saying so.

#### Scenario: Link opened by a mail scanner
- **WHEN** a mail gateway requests nina's link with `GET`
- **THEN** no user is created and no session is created

#### Scenario: Created without approval
- **WHEN** the effective `require_approval` is false and nina confirms her link
- **THEN** nina exists in the sign-up folder, approved, with her email verified and no password, no session is created yet, and the browser is sent to choose a new password in the sign-in flow without being asked for a mail code

#### Scenario: Sign-in after the password
- **WHEN** nina, sent on from her link with GitLab's authorization request as return target while GitLab requires a second factor, chooses a password
- **THEN** she is asked to enrol a second factor, and once enrolled the browser holds a session of nina and is sent to the return target

#### Scenario: Created awaiting approval
- **WHEN** the effective `require_approval` is true and nina confirms her link
- **THEN** nina exists awaiting approval with her email verified and no password, no session is created, and the page says that the account awaits approval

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
- **WHEN** nina's account is created from her link and she then chooses her password
- **THEN** a `user.create` event, a `user.email.verified` event with detail `{"via":"signup"}` and a `user.password.set` event with detail `{"via":"signup"}` name nina as actor, and none names a client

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
hour together with the emails about membership requests, a later email to the same approver within the hour
not being sent; when no such user exists, a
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

### Requirement: Sign-up language
The sign-up email SHALL be written in the language of the sign-up page that requested it. An account
created through sign-up SHALL take as its language the language of the page that created it.

#### Scenario: Sign-up email in German
- **WHEN** nina signs up on a sign-up page rendered in German
- **THEN** the sign-up email's subject and body are German

#### Scenario: Account takes the confirming page's language
- **WHEN** nina confirms her sign-up link on a page rendered in German, and later an approver approves her account
- **THEN** nina's language is `de`, and the mail telling her of the approval is German

