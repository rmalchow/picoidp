## MODIFIED Requirements

### Requirement: Users
A user SHALL have a username and an email address, each unique across the directory when compared
case-insensitively; a flag telling whether that email is verified; a display name; an optional given and
family name; an enabled flag; an optional expiry time; and the time it was approved, which a user awaiting
approval does not have. A username SHALL NOT contain `@` or white space. An email SHALL be a bare address,
without a display name. Invalid attributes SHALL be refused with the offending field named.

A user created by an administrator or by the bootstrap SHALL be approved at its creation, with its email
unverified. An email SHALL become unverified whenever its value changes, and verified only by the
verification rules of authentication and signup. A user SHALL be active only while enabled, approved and
not past its expiry time. A sign-in name containing `@` SHALL identify a user by email, any other by
username.

#### Scenario: Case-insensitive uniqueness
- **WHEN** a user `Alice` is created while a user `alice` exists
- **THEN** the creation is refused as a conflict on the username

#### Scenario: Username with an at sign
- **WHEN** a user is created with the username `bob@example.org`
- **THEN** the creation is refused naming the username

#### Scenario: Expired user
- **WHEN** a user is enabled and its expiry time has passed
- **THEN** the user is not active

#### Scenario: Lookup by email
- **WHEN** a user is looked up by `Alice@Example.org` and a user has the email `alice@example.org`
- **THEN** that user is returned

#### Scenario: Awaiting approval
- **WHEN** a user is enabled, not expired and awaiting approval
- **THEN** the user is not active

#### Scenario: Created by an administrator
- **WHEN** an administrator creates the user `dave`
- **THEN** `dave` is approved at his creation time and his email is not verified

#### Scenario: Email changed
- **WHEN** an administrator changes the email of alice, whose email is verified, from `alice@example.org` to `alice.smith@example.org`
- **THEN** her email is not verified, and the `user.update` event records the email and the verification state each with old and new value

#### Scenario: Email unchanged
- **WHEN** an administrator changes the display name of alice, whose email is verified
- **THEN** her email stays verified

#### Scenario: Existing users after the upgrade
- **WHEN** an installation whose users predate approval is upgraded
- **THEN** every existing user is approved at its creation time

#### Scenario: Existing emails after the upgrade
- **WHEN** an installation whose users predate email verification is upgraded
- **THEN** every existing user's email is not verified

### Requirement: Audit trail
Every write to the directory SHALL record an audit event with the time, the actor's id and name, the
action, the target object and a JSON detail, in the same transaction as the write: a write that rolls
back SHALL leave no event, and a write whose event cannot be recorded SHALL fail. A write without an actor
SHALL be refused. Writes made by the system itself SHALL name the system as actor. An event whose actor is
neither a user nor the system SHALL name an anonymous actor and MAY have no target object. The system and
the anonymous actor SHALL each be distinguishable from any user and from each other. An event recorded
while serving a request, or by work that request started, SHALL carry the request's client address in its
recorded form; any other event SHALL carry none. An event SHALL keep the actor's name after the actor is
deleted. An event about a membership SHALL be findable from both the group and the member. The detail
SHALL NOT contain secrets.

#### Scenario: Update recorded
- **WHEN** an administrator changes a user's display name from `Alice` to `Alice Smith`
- **THEN** a `user.update` event names the administrator, the user, and the old and new display name

#### Scenario: Refused write
- **WHEN** a user creation is refused as a username conflict
- **THEN** no audit event is recorded

#### Scenario: Address of a write
- **WHEN** an administrator working from `198.51.100.4` disables alice, and `IDP_AUDIT_CLIENT_ADDRESS` is unset
- **THEN** the `user.update` event carries `198.51.100.4`

#### Scenario: System write without address
- **WHEN** the membership purge deletes an expired membership
- **THEN** its `membership.expire` event names the system as actor and carries no client address

#### Scenario: Anonymous actor told apart
- **WHEN** a user named `anonymous` exists, and an event with an anonymous actor is recorded
- **THEN** the event's actor has no id and is distinguishable from that user and from the system

### Requirement: Bootstrap administrator
When the binary starts and the directory has no users, it SHALL, before serving and in one transaction,
create the user named by `IDP_BOOTSTRAP_ADMIN_USERNAME` and `IDP_BOOTSTRAP_ADMIN_EMAIL` in the root
folder, a group `admins` in the root folder unless the root folder already has one, the user's membership
in it, and an ACL entry granting that group `admin` recursively on the root folder unless one exists. A
group named `admins` outside the root folder SHALL make the bootstrap fail and the binary refuse to start.
Setting only one of the two variables, or a value the user rules refuse, SHALL be a configuration error.
When the directory has users the settings SHALL be ignored. When it has none and the settings are unset,
the binary SHALL log a warning and start. Concurrent starts SHALL create the user at most once.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with `IDP_BOOTSTRAP_ADMIN_USERNAME=admin` and `IDP_BOOTSTRAP_ADMIN_EMAIL=admin@example.org`
- **THEN** the user `admin` exists as a member of the group `admins`, `admins` holds `admin` recursively on the root folder, and a `directory.bootstrap` event names the system as actor

#### Scenario: Directory already populated
- **WHEN** the binary starts with both settings and the directory already has a user
- **THEN** no user, group, membership or ACL entry is created

#### Scenario: admins taken elsewhere
- **WHEN** the binary starts with both settings, the directory has no users, and a group `admins` exists under `apps`
- **THEN** it refuses to start and creates nothing

#### Scenario: Only one setting
- **WHEN** the binary starts with `IDP_BOOTSTRAP_ADMIN_USERNAME` set and `IDP_BOOTSTRAP_ADMIN_EMAIL` unset
- **THEN** it refuses to start and the message names `IDP_BOOTSTRAP_ADMIN_EMAIL`

### Requirement: Avatar
A user SHALL have at most one avatar: a PNG, JPEG or WebP image of at most 256 KiB and at most 512 pixels
in width and height, recognised by decoding the image, not by a declared content type. The image
dimensions SHALL be checked before the image is decoded in full. The stored image SHALL be re-encoded from
the decoded pixels, as JPEG for a JPEG and as PNG otherwise, and SHALL keep no metadata or other bytes of
the upload. Setting an avatar SHALL replace the previous one; concurrent settings for one user SHALL each
succeed, the last one winning. Setting or removing an avatar SHALL advance the user's last-update time.
Setting and removing an avatar SHALL be directory writes, audited without the image data. Deleting a user
SHALL delete the avatar.

#### Scenario: Format from the pixels
- **WHEN** a JPEG and, for another user, a WebP image are set as avatars
- **THEN** the first is stored as a JPEG and the second as a PNG

#### Scenario: Too large in pixels
- **WHEN** a PNG of 4000×3000 pixels and 200 KiB is set as an avatar
- **THEN** it is refused naming the avatar, and the previous avatar remains

#### Scenario: Metadata dropped
- **WHEN** a JPEG carrying EXIF location data is set as an avatar
- **THEN** the stored image carries no EXIF data

#### Scenario: Set recorded
- **WHEN** alice sets her avatar
- **THEN** a `user.avatar.set` event targets alice and its detail holds the format and size but no image data

### Requirement: Client sign-in requirement
A client SHALL carry its sign-in requirement: `require_second_factor`, `require_user_verification`,
`refuse_passkey_alone` and `refuse_mail_fallback`, each false unless set, and `second_factor_methods`, a
set of `totp` and `passkey`, empty for the server's methods. A write SHALL refuse a `second_factor_methods`
that names a method twice, names a method other than `totp` and `passkey`, or names a method not among the
server's effective `second_factor_methods` at the time of the write, naming `second_factor_methods`. A
stored method the server no longer allows SHALL be kept. Changes SHALL be recorded in the client's
`client.update` event like its other settings. The built-in admin client SHALL carry none of these: its
requirement is part of the sign-in setting.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming its requirement
- **THEN** it requires no second factor, has `second_factor_methods` empty, and refuses nothing

#### Scenario: Method the server does not allow
- **WHEN** `second_factor_methods` is `[totp]` and GitLab is updated with `second_factor_methods` `[passkey]`
- **THEN** the update is refused naming `second_factor_methods` and GitLab is unchanged

#### Scenario: Requirement audited
- **WHEN** Harbor's `require_second_factor` is switched on
- **THEN** a `client.update` event records `require_second_factor` from false to true

#### Scenario: Server narrows later
- **WHEN** Harbor's `second_factor_methods` is `[passkey]` and the server's is then set to `[totp]`
- **THEN** Harbor still stores `[passkey]`

### Requirement: Client consent setting
A client SHALL carry `implicit_consent`, whether its users are never asked for consent, false unless set.
The schema migration that adds it SHALL set it on every client existing at that time. It SHALL be recorded
in the client's `client.create` event and its changes in `client.update`, like the client's other
settings. The built-in admin client SHALL carry none: it never asks.

#### Scenario: New client
- **WHEN** the client `notes` is created without naming `implicit_consent`
- **THEN** its `implicit_consent` is off

#### Scenario: Existing clients on upgrade
- **WHEN** a database holding the clients `gitlab` and `harbor` is migrated to the schema that adds `implicit_consent`
- **THEN** both have `implicit_consent` on, and a client created afterwards without naming it has it off

#### Scenario: Recorded on creation
- **WHEN** the client `notes` is created with `implicit_consent` on
- **THEN** its `client.create` event records `implicit_consent` true

#### Scenario: Switch audited
- **WHEN** `gitlab`'s `implicit_consent` is switched off
- **THEN** a `client.update` event records `implicit_consent` from true to false

### Requirement: Stored consents
The directory SHALL store at most one consent per user and client: the consented scopes and when that set
last grew. Storing a consent SHALL keep every scope stored before. Stores and withdrawals for one user
SHALL take effect one after the other, and concurrent stores SHALL keep the union of all of them. A store
that adds a scope SHALL be recorded as a `consent.grant` event with the scopes after and the scopes added;
one that adds none SHALL change nothing and record nothing. Withdrawing a consent SHALL delete it and SHALL
be recorded as a `consent.revoke` event with the scopes withdrawn. Both events SHALL name the user as actor
and target and the client as related object. A consent SHALL end with its user and with its client,
recording no event of its own.

#### Scenario: Union kept
- **WHEN** alice's consent to `notes` is `email openid` and `openid profile` is stored for her and `notes`
- **THEN** her consent is `email openid profile`, and one `consent.grant` event records `profile` as added

#### Scenario: Nothing added
- **WHEN** alice's consent to `notes` is `email openid` and `openid email` is stored again
- **THEN** her consent and its time are unchanged and no event is recorded

#### Scenario: Concurrent stores
- **WHEN** `openid email` and `openid profile` are stored for alice and `notes` at the same time, with no consent stored before
- **THEN** her consent is `email openid profile`

#### Scenario: Revoke found from the client
- **WHEN** alice withdraws her consent to `notes`
- **THEN** one `consent.revoke` event targets alice, names `notes` as related object and records the scopes withdrawn

#### Scenario: Client deleted
- **WHEN** the client `notes` is deleted while alice holds a consent to it
- **THEN** that consent no longer exists and no `consent.revoke` event is recorded

### Requirement: Membership requests
A membership request SHALL be one user asking about one group, of the kind `join` or `extend`, with an
optional reason of at most 200 characters on one line and the time it was made. A user SHALL have at most
one open request per group, whatever its kind. A `join` request SHALL be refused while the user is a
current member of the group. An `extend` request SHALL be refused unless the user is a current member whose
membership has an expiry.

Approving a `join` request SHALL add the membership; approving an `extend` request SHALL renew it, keeping
its note unless the approver gives one. Either SHALL use the expiry the approver gives. A request SHALL be
approved or declined at most once. The suggested expiry of an `extend` request SHALL be the later of the
membership's expiry and the current time, plus the time from when that expiry was set to the expiry, that
time being at least one day.

A request SHALL end, deleted, when it is approved, declined or withdrawn, when its user or group is
deleted, and when its pair's membership is added or renewed. An `extend` request SHALL also end when its
membership is removed or deleted by the purge. Making, withdrawing, approving and declining a request SHALL
be directory writes, each audited as an event about a membership; the requester SHALL be the actor of
making and withdrawing. The approval SHALL also record the membership's own event, in the same
transaction. Every other end SHALL record no event of its own.

#### Scenario: Join requested
- **WHEN** alice, not a member of `oncall`, asks to join it with the reason "I cover nights now"
- **THEN** her request is stored, and a `membership.request` event names alice as actor, `oncall` as target and her as related, with the kind and the reason

#### Scenario: Second request for the group
- **WHEN** alice, holding an open `join` request for `oncall`, asks to join it again
- **THEN** the request is refused as a conflict and her first request is unchanged

#### Scenario: Join while a member
- **WHEN** alice, a current member of `wiki-editors`, asks to join it
- **THEN** the request is refused and nothing is stored

#### Scenario: Extension without an expiry
- **WHEN** alice, a member of `engineering` without an expiry, asks for an extension
- **THEN** the request is refused and nothing is stored

#### Scenario: Join approved
- **WHEN** bob approves alice's `join` request for `oncall` with the expiry 2027-06-30
- **THEN** alice is a member of `oncall` until 2027-06-30, her request no longer exists, and a `membership.request.approve` and a `membership.add` event name bob

#### Scenario: Extension approved keeps the note
- **WHEN** bob approves alice's `extend` request for `wiki-editors`, whose membership carries the note "Temporary", with the expiry 2027-03-31 and no note
- **THEN** her membership lasts until 2027-03-31 and still carries "Temporary"

#### Scenario: Approved twice
- **WHEN** two approvers approve alice's request at once
- **THEN** one approval succeeds, the other finds no request, and one `membership.request.approve` event is recorded

#### Scenario: Renewed by hand
- **WHEN** alice holds an open `extend` request for `wiki-editors`, and bob renews her membership from the group's members
- **THEN** her request no longer exists, and no `membership.request.approve` event is recorded

#### Scenario: Join request survives a purge
- **WHEN** alice's expired membership in `oncall` is purged while she holds an open `join` request for it
- **THEN** her `join` request still exists

#### Scenario: Extension request ends with the membership
- **WHEN** alice's membership in `wiki-editors` is removed while she holds an open `extend` request for it
- **THEN** her request no longer exists

#### Scenario: User deleted
- **WHEN** alice, holding open requests for `oncall` and `finance`, is deleted
- **THEN** neither request exists any more

#### Scenario: Suggested expiry
- **WHEN** alice was added to `wiki-editors` on 2026-12-01 until 2027-01-01, never renewed, and asks for an extension on 2026-12-20
- **THEN** the suggested expiry of her request is 2027-02-01

#### Scenario: Suggested from the last renewal
- **WHEN** zoe was added to `oncall` on 2027-01-01, renewed on 2027-01-25 until 2027-04-25, and asks for an extension
- **THEN** the suggested expiry of her request is 2027-07-24

