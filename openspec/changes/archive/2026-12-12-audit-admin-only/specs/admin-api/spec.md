## MODIFIED Requirements

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a group's members, a user's memberships, a client's principals | `read` on the object |
| List an object's audit events | `admin` on the object |
| Search narrowed to a folder, a folder's children, a group's members, a user's groups or a client's principals | `read` on that folder, group, user or client |
| List a principal's ACL entries | `read` on the principal; only entries on targets the caller holds `acl` on are listed |
| Change an object's attributes | `write` on it; for a user, the self-service rule of access-control |
| Change another user's email | in addition, `credentials` on the user |
| Add a principal to a client | `write` on the client and `read` on the principal |
| Remove a principal from a client | `write` on the client |
| Create an object | `create` on the folder |
| Delete an object | `delete` on it |
| Move an object | `admin` on it, held recursively when it is a folder, and `create` on the destination folder |
| Add a member | `members` on the group and `read` on the member |
| Remove a member | `members` on the group |
| List an object's ACL entries, or a user's permissions on it with the entries granting them | `acl` on the object, and `read` on that user unless it is the caller |
| Grant or revoke an ACL entry | the granting rule of access-control |
| Send a sign-in, remove a user's second factors, delete another user's password | `credentials` on the user |
| Approve a user | `write` on the user |
| Decide a membership request (approve, decline) | `members` on the group and `read` on the user |
| List membership requests, count pending approvals | nothing; only requests the caller may decide are listed or counted |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
| Read the sign-in statistics | `admin` held recursively on the root folder |
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |
| Read the sign-in setting | `read` on the root folder |
| Change the sign-in setting | `write` on the root folder |
| Set a sign-up folder | in addition, `create` on that folder (else 422 naming `signup_folder_id`) |

#### Scenario: Move without recursive admin
- **WHEN** frank holds a non-recursive `admin` on the folder `tools` in the root folder and a recursive `admin` on `apps`, and moves `tools` into `apps`
- **THEN** the move is refused with 403 and `tools` stays where it was

#### Scenario: Move with both
- **WHEN** frank holds a recursive `admin` on `staff/engineering` and `create` on `apps`, and moves the user `alice` from `staff/engineering` to `apps`
- **THEN** `alice` is in `apps`

#### Scenario: Member not readable
- **WHEN** bob holds `members` on `wiki-editors` but not `read` on `alice`, and adds `alice` to it
- **THEN** the request is refused with 403, as for an id that names nothing

#### Scenario: Principal not readable
- **WHEN** bob holds `write` on `wiki` but not `read` on the folder `staff/engineering`, and adds it to the principals of `wiki`
- **THEN** the request is refused with 403 and `wiki` is unchanged

#### Scenario: Root folder admitted by a write-only owner
- **WHEN** bob holds only `write` on the client `wiki` in the root folder, and adds the root folder to the principals of `wiki`
- **THEN** `wiki` lists the root folder as its principal

#### Scenario: Default theme by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the default theme and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Client theme by its owner
- **WHEN** bob holds only `write` on the client `wiki` and sets wiki's accent to `#0b5cad`
- **THEN** wiki's theme has that accent

#### Scenario: Unreadable client's theme
- **WHEN** carol, who cannot read crm, requests `PATCH /api/clients/{crm}/theme`
- **THEN** the response is 404, as for an id that names nothing

#### Scenario: Sign-in setting by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the sign-in setting and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Audit events without admin
- **WHEN** carol, holding `write` on the group `wiki-editors` but not `admin`, requests `GET /api/audit?object={wiki-editors}`
- **THEN** the response is 403

#### Scenario: Statistics by a delegate
- **WHEN** walter, holding only `read` recursively on the root folder, requests `GET /api/statistics`
- **THEN** the response is 403

#### Scenario: Email change by a delegate with write
- **WHEN** dora, holding `write` but not `credentials` on dave, sends `PATCH /api/objects/{dave}` with a new email
- **THEN** the response is 403 and dave's email is unchanged; the same request changing only his display name succeeds

#### Scenario: Members of an unreadable group
- **WHEN** carol, who cannot read the group `finance-team`, requests `GET /api/search?member_of={finance-team}`
- **THEN** the response is 403, as for an id that names nothing

#### Scenario: Request from an unreadable user
- **WHEN** dora holds `members` on `eng-admins` and nothing on uma, who asks to join `eng-admins`
- **THEN** uma's request is not in dora's `GET /api/requests`, and dora's `POST /api/requests/{id}/approve` for it is answered with 404

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200, each with its time,
actor, action, target, related object and detail, and a cursor to the next page exactly when older events
of the same query follow. `since` and `until`, RFC 3339 times, SHALL limit the events to those that
occurred at or after `since` and before `until`; a malformed time SHALL be refused with 400 naming the
parameter. A target that exists SHALL be named as a related object is; one that no longer exists SHALL be
marked deleted, with the name the event's detail records for it when it records one; an event without a
target SHALL have none. An actor that is an existing user the caller can read SHALL be named as a related
object is; an anonymous actor SHALL be told apart from the system. An event's client address SHALL be
returned only to a caller holding `admin` recursively on the root folder. With an object named, it SHALL
return the events targeting or related to that object, each only when the caller holds `admin` on the
event's target, so that a page MAY hold fewer events than its size; without one, the events of the whole
directory, those without a target included.

#### Scenario: Membership found from both sides
- **WHEN** `alice` was added to `wiki-editors`, and the events of `alice` are requested
- **THEN** the `membership.add` event is among them, as it is among the events of `wiki-editors`

#### Scenario: Grant on an unreadable object
- **WHEN** alice was granted `read` on the folder `finance`, and carol, who holds `admin` on alice but nothing on `finance`, requests the events of `alice`
- **THEN** the `acl.grant` event is not among them

#### Scenario: Membership event on a group the caller does not administer
- **WHEN** alice was added to `wiki-editors`, and bob, holding `admin` recursively on `staff` but nothing on `wiki-editors`, requests the events of `alice` in `staff/engineering`
- **THEN** her `user.create` event is among them and the `membership.add` event is not

#### Scenario: Member without the group's history
- **WHEN** alice, a member of `wiki-editors` holding no entry, requests the events of `wiki-editors`
- **THEN** the response is 403

#### Scenario: Whole trail needs a root administrator
- **WHEN** carol, holding entries only below `staff`, requests `GET /api/audit` without an object
- **THEN** the response is 403

#### Scenario: Deleted target named
- **WHEN** the user `dave` was deleted and the whole trail is requested
- **THEN** the `user.delete` event's target is marked deleted and named `dave`

#### Scenario: Time range
- **WHEN** events occurred at 2026-12-01T10:00:00Z, 2026-12-02T10:00:00Z and 2026-12-03T10:00:00Z, and `GET /api/audit?since=2026-12-02T10:00:00Z&until=2026-12-03T10:00:00Z` is requested
- **THEN** only the event of 2026-12-02T10:00:00Z is returned

#### Scenario: Malformed time
- **WHEN** `GET /api/audit?until=yesterday` is requested
- **THEN** the response is 400 naming `until`

#### Scenario: Exactly full last page
- **WHEN** the trail holds 12 events and `GET /api/audit?limit=12` is requested
- **THEN** all 12 events are returned and the cursor is `null`

#### Scenario: Failure without target
- **WHEN** a sign-in for a name that matches no user failed, and the whole trail is requested
- **THEN** its `signin.failure` event has no target and an anonymous actor

#### Scenario: Address for root administrators only
- **WHEN** a wrong password for alice was posted from `203.0.113.7`, and carol, holding `admin` on alice but no `admin` on the root folder, requests the events of alice
- **THEN** the `signin.failure` event is returned without its client address
