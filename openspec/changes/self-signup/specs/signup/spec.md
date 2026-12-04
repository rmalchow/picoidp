## ADDED Requirements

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
answer a refusal with the form, the values kept except the passwords and the refusal at its field.
Otherwise it SHALL email a sign-up link to the address and answer with a page saying so, identically
whether or not the address belongs to a user. It SHALL create no user and store nothing.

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

#### Scenario: Nothing stored
- **WHEN** `nina` is posted to `/signup` and the link is never used
- **THEN** no user `nina` exists, and `nina` may still be chosen by anyone

#### Scenario: Closed meanwhile
- **WHEN** the form is posted after sign-up was closed for its scope
- **THEN** the response is 403 and no email is sent

### Requirement: Sign-up link
The sign-up link SHALL lead to `/signup/verify` carrying a token encrypted and authenticated under the key
encryption key, valid for 24 hours, holding the username, email address and display name entered, the
password only in its stored hashed form, the return target, and the identifier the user will be created
with. Neither the token, the link nor the password SHALL be logged or stored.

#### Scenario: No password in the link
- **WHEN** nina signs up with the password `correct horse`
- **THEN** neither the link nor the decrypted token contains `correct horse`

#### Scenario: Expired link
- **WHEN** nina opens her link 25 hours after signing up
- **THEN** the page says the link is invalid or has expired, and no user is created

### Requirement: Account creation
`GET /signup/verify` SHALL show, for a usable link, a form confirming the account to be created, and SHALL
create nothing; `POST /signup/verify` SHALL create it. Both SHALL decide on the state at that time: a token
that is invalid, altered or expired SHALL be answered with a page saying so; a token whose user was
created before, even if since deleted, or one whose username and email address together belong to a user,
SHALL be answered with a page saying the account exists and offering to sign in; sign-up closed for the
return target's scope SHALL be answered with a page saying so; a username or email address another user
has SHALL lead to the sign-up form with the values kept except the password and the refusal at its field.
Otherwise the user SHALL be created once, enabled, in the scope's effective sign-up folder at that time,
with the token's password, in one transaction with its audit events, which SHALL name the user as actor
and record that it signed up. Where the scope's effective `require_approval` is false, the user SHALL be
approved at creation, a session SHALL be created as by a password sign-in, and the response SHALL
redirect to the return target; where it is true, the user SHALL await approval and the response SHALL be
a page saying so.

#### Scenario: Link opened by a mail scanner
- **WHEN** a mail gateway requests nina's link with `GET`
- **THEN** no user is created and no session is created

#### Scenario: Created without approval
- **WHEN** crm's effective `require_approval` is false and nina confirms her link
- **THEN** nina exists in crm's sign-up folder, approved, the browser holds a session of nina with the methods `pwd`, and the response redirects to the return target

#### Scenario: Created awaiting approval
- **WHEN** crm's effective `require_approval` is true and nina confirms her link
- **THEN** nina exists awaiting approval, no session is created, and the page says that the account awaits approval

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
- **THEN** a `user.create` event and a `user.password.set` event with detail `{"via":"signup"}` name nina as actor

### Requirement: Approval
When a user is created awaiting approval, every active user holding `write` on that user SHALL be emailed
the user's name, email address and folder and a link to the user in the admin app. When a user is
approved, the user SHALL be emailed that they may sign in. These emails SHALL NOT delay the response that
caused them. Rejecting a sign-up SHALL be deleting the user.

#### Scenario: Approvers mailed
- **WHEN** uma holds `write` recursively on `signups`, the group `admins` holds `admin` recursively on the root, and nina is created in `signups` awaiting approval
- **THEN** uma and every active member of `admins` receive an email naming nina with a link to her in the admin app, and nina receives none

#### Scenario: Non-recursive entry on the folder
- **WHEN** pat's only entry is a non-recursive `write` on the folder `signups`, and nina is created there awaiting approval
- **THEN** pat receives no email

#### Scenario: Approved user mailed
- **WHEN** uma approves nina
- **THEN** nina receives an email saying that she may sign in
