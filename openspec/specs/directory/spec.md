# directory Specification

## Purpose
The internal directory: a tree of folders holding users and groups, group memberships of users, optionally expiring, the audit trail of directory changes, and the bootstrap administrator.
## Requirements
### Requirement: Folder tree
The directory SHALL be a tree of folders with exactly one root folder, created by the schema migration
with a fixed, well-known id. Every user, group and client SHALL sit in exactly one folder. Sibling folders
SHALL have distinct names, compared case-insensitively. A folder name SHALL NOT contain `/`. The tree SHALL
be at most 16 folders deep, the root included. The root folder SHALL NOT be renamed, moved or deleted.

#### Scenario: Sibling name clash
- **WHEN** a folder `Staff` is created in the root while a folder `staff` already exists there
- **THEN** the creation is refused as a conflict on the name

#### Scenario: Same name in different folders
- **WHEN** a folder `archive` is created under `staff` while `apps` already has a folder `archive`
- **THEN** the folder is created

#### Scenario: Tree too deep
- **WHEN** a folder is created under a folder that is already 16 levels deep
- **THEN** the creation is refused

#### Scenario: Root protected
- **WHEN** the root folder is to be deleted, moved or renamed
- **THEN** the operation is refused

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

### Requirement: Groups
A group SHALL have a name, unique across the whole directory when compared case-insensitively, and a
description.

#### Scenario: Group name used in another folder
- **WHEN** a group `admins` is created under `staff` while a group `Admins` exists in the root
- **THEN** the creation is refused as a conflict on the name

### Requirement: Move
Moving a folder, user, group or client SHALL re-parent it to another folder. Moving a folder SHALL take its
whole subtree along, in one transaction. A folder move into the folder itself or into its own subtree,
beyond the maximum depth, or onto a sibling with the same name SHALL be refused. A move to the folder the
object is already in SHALL change nothing. Concurrent folder creations and moves SHALL NOT leave any folder
recorded under a former position of an ancestor. ACL entries targeting the moved object or anything below
it SHALL follow it, in the same transaction, and concurrent grants SHALL NOT leave an entry recorded under
a former position.

#### Scenario: Subtree follows its folder
- **WHEN** `engineering`, containing the folder `qa` and the user `alice`, is moved from `staff` to `apps`
- **THEN** `engineering`, `qa` and `alice` are all below `apps` and none of them is below `staff`

#### Scenario: Move into own subtree
- **WHEN** `staff` is moved into its descendant `engineering`
- **THEN** the move is refused and nothing changes

#### Scenario: Grants follow the moved folder
- **WHEN** `carol` holds a recursive `credentials` on `staff/engineering`, and `engineering` is moved to `apps`
- **THEN** `carol` still holds `credentials` on `alice` in `apps/engineering`

#### Scenario: Client moved
- **WHEN** `carol` holds a recursive `write` on `apps`, and the client `wiki` is moved from the root to `apps`
- **THEN** `carol` holds `write` on `wiki`

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users, groups or clients. Deleting a user
SHALL remove every membership it holds; deleting a group SHALL remove every membership in it. Deleting a user, group or
folder SHALL remove it from every client's principals, audited as a change of each such client's
principals. Deleting a user or a client SHALL revoke every sign-in of that user or to that client. Deleting
a client SHALL delete its theme. Deleting an object SHALL remove every ACL entry naming it as target or as
principal, in the same transaction. Deleted objects SHALL be removed, not marked.

#### Scenario: Non-empty folder
- **WHEN** a folder containing a user is to be deleted
- **THEN** the deletion is refused and the folder remains

#### Scenario: Folder holding a client
- **WHEN** a folder containing only the client `wiki` is to be deleted
- **THEN** the deletion is refused and the folder remains

#### Scenario: Deleted user leaves its groups
- **WHEN** a user who is a member of two groups is deleted
- **THEN** neither group lists the user any more

#### Scenario: Deleted group loses its grants
- **WHEN** the group `wiki-admins`, which holds `admin` on `apps`, is deleted
- **THEN** no ACL entry names `wiki-admins` any more

#### Scenario: Deleted group leaves the gate
- **WHEN** the group `wiki-editors`, a principal of the client `wiki`, is deleted
- **THEN** `wiki` lists no principal named `wiki-editors`, and a `client.principals` event for `wiki` records the removal

#### Scenario: Deleted user leaves the gate
- **WHEN** the user carol, a principal of the clients `wiki` and `crm`, is deleted
- **THEN** neither client lists carol, and one `client.principals` event for each records the removal

#### Scenario: Deleted folder leaves the gate
- **WHEN** the empty folder `staff/interns`, a principal of the client `wiki`, is deleted
- **THEN** `wiki` lists no principal `staff/interns`, and a `client.principals` event for `wiki` records the removal

#### Scenario: Deleted client
- **WHEN** the client `wiki` is deleted while alice holds a refresh token for it
- **THEN** that refresh token is refused

#### Scenario: Deleted client's theme
- **WHEN** the client `crm`, which has a theme with a logo, is deleted
- **THEN** no theme is stored for crm's id and its theme files answer 404

### Requirement: Memberships
A member of a group SHALL be a user, at most once per group. Adding any other object as a member SHALL be
refused naming the member. A membership SHALL carry an optional expiry time and a note. Adding a user that
is already in the group SHALL replace the existing membership's expiry time and note, and concurrent
additions of the same user SHALL result in one membership. The groups of a user SHALL be exactly the groups
in which it holds a membership that has not expired, and the members of a group exactly the users holding
one; membership SHALL NOT pass through any other group.

#### Scenario: Renewal
- **WHEN** `alice`, whose membership in `wiki-editors` expired yesterday, is added to `wiki-editors` again without an expiry
- **THEN** `alice` is a member of `wiki-editors` without an expiry, through one membership

#### Scenario: Group as member refused
- **WHEN** the group `eng-admins` is to be added to `wiki-editors`
- **THEN** the addition is refused naming the member, and `wiki-editors` is unchanged

#### Scenario: Folder as member refused
- **WHEN** the folder `staff/engineering` is to be added to `wiki-editors`
- **THEN** the addition is refused naming the member, and `wiki-editors` is unchanged

#### Scenario: Groups of a user
- **WHEN** `alice` is a member of `eng-admins` and `oncall`, and her membership in `wiki-editors` expired yesterday
- **THEN** the groups of `alice` are `eng-admins` and `oncall`

### Requirement: Membership expiry
A membership past its expiry time SHALL count as absent in every check and listing from that moment.
Expired memberships SHALL be deleted by a job that runs at start and daily; each deletion SHALL be
audited once, and a membership renewed before the job reaches it SHALL survive.

#### Scenario: Expired before purge
- **WHEN** a membership's expiry time has passed and the purge job has not run yet
- **THEN** the user is not in the group

#### Scenario: Purge
- **WHEN** the purge job runs while one membership has expired
- **THEN** that membership is deleted and one `membership.expire` audit event records it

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

### Requirement: Clients
A client SHALL have a client id of 1 to 64 characters from lowercase letters, digits, `.`, `_` and `-`,
starting with a letter or digit and unique across the directory, a name, and a list of principals, each a
user, a group or a folder, at most once per client. A new client SHALL have an empty list. A client SHALL be
confidential or public; its client id and whether it is confidential SHALL NOT change after creation. A
confidential client SHALL have a secret of 256 random bits that is returned only by the write that creates
or rotates it and is stored only as its SHA-256 hash; rotating SHALL replace the secret at once. A public
client SHALL have no secret. Creating and updating a client, rotating its secret and changing its
principals SHALL be directory writes, audited without the secret; adding or removing a principal SHALL be
recorded as one `client.principals` event naming that principal with its kind, and adding one already
listed SHALL change nothing and record nothing. Client settings
SHALL be validated by the directory itself on every write.

#### Scenario: Client id taken
- **WHEN** a client `wiki` is created under `apps` while a client `wiki` exists in the root
- **THEN** the creation is refused as a conflict on the client id

#### Scenario: Secret shown once
- **WHEN** a confidential client is created
- **THEN** the creation returns its secret, the stored row holds only the secret's hash, and the `client.create` event does not contain the secret

#### Scenario: Rotation
- **WHEN** the secret of `wiki` is rotated
- **THEN** the previous secret no longer authenticates `wiki`

#### Scenario: Confidentiality fixed
- **WHEN** the public client `spa` is updated to be confidential
- **THEN** the update is refused naming `confidential`

#### Scenario: New client admits nobody
- **WHEN** the client `crm` is created
- **THEN** its list of principals is empty

#### Scenario: Principal added
- **WHEN** the folder `staff/engineering` is added to the principals of `wiki`, which lists `wiki-editors`
- **THEN** `wiki` lists `wiki-editors` and `staff/engineering`, and one `client.principals` event names `staff/engineering`, kind `folder`, as added

#### Scenario: Principal removed
- **WHEN** `wiki-editors` is removed from the principals of `wiki`
- **THEN** `wiki` no longer lists it, and one `client.principals` event names `wiki-editors`, kind `group`, as removed

#### Scenario: Client as principal
- **WHEN** the client `crm` is to be added to the principals of `wiki`
- **THEN** the change is refused naming `principal_id` and `wiki` is unchanged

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

### Requirement: Client account choice
A client SHALL carry `ask_every_time`, whether every authorization request for it asks for the
account, false unless set. Changes SHALL be recorded in the client's `client.update` event like its
other settings. The built-in admin client SHALL carry none: its requests ask only with
`prompt=select_account`.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming `ask_every_time`
- **THEN** it does not ask every time

#### Scenario: Switch audited
- **WHEN** Harbor's `ask_every_time` is switched on
- **THEN** a `client.update` event records `ask_every_time` from false to true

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

### Requirement: Client PKCE setting
A client SHALL carry `require_pkce`, whether its authorization requests must carry a PKCE code
challenge, true unless set false. Only a confidential client SHALL be set false; setting it false on a
public client SHALL be refused naming `require_pkce`. The schema migration that adds it SHALL set it on
every client existing at that time. It SHALL be recorded in the client's `client.create` event and its
changes in `client.update`, like the client's other settings. The built-in admin client SHALL always
require PKCE.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming `require_pkce`
- **THEN** it requires PKCE

#### Scenario: Existing clients on upgrade
- **WHEN** a database holding the clients `gitlab` and `spa` is migrated to the schema that adds `require_pkce`
- **THEN** both require PKCE

#### Scenario: Switched off for a confidential client
- **WHEN** the confidential client `legacy`'s `require_pkce` is switched off
- **THEN** it is saved, and a `client.update` event records `require_pkce` from true to false

#### Scenario: Public client
- **WHEN** the public client `spa` is created or updated with `require_pkce` off
- **THEN** it is refused naming `require_pkce`, and `spa` is unchanged

### Requirement: Folder description
A folder SHALL have an optional description, stored and validated as a group's description is: up to 1024
characters, and searchable by the same key. The root folder SHALL accept a description like any other
folder, its name and placement rules unchanged. Creating a folder with a description and changing a
folder's description SHALL each be audited, in the same transaction, like a group's description change.

#### Scenario: Folder created with a description
- **WHEN** an administrator creates the folder `signups` in `people` with the description "Self-service sign-ups"
- **THEN** the folder carries that description, and its `folder.create` event records it

#### Scenario: Description too long
- **WHEN** a folder's description is set to 1025 characters
- **THEN** the change is refused as a group's over-long description is, and the folder keeps its previous description

#### Scenario: Root folder described
- **WHEN** the description of the root folder is set
- **THEN** the change is accepted and the root folder keeps its name and place

