## MODIFIED Requirements

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a folder's children, a group's members, a user's memberships, an object's audit events | `read` on the object |
| List a principal's ACL entries | `read` on the principal; only entries on targets the caller holds `acl` on are listed |
| Change an object's attributes | `write` on it; for a user, the self-service rule of access-control |
| Add a principal to a client | `write` on the client and `read` on the principal |
| Remove a principal from a client | `write` on the client |
| Create an object | `create` on the folder |
| Delete an object | `delete` on it |
| Move an object | `admin` on it, held recursively when it is a folder, and `create` on the destination folder |
| Add a member | `members` on the group and `read` on the member |
| Remove a member | `members` on the group |
| List an object's ACL entries, or a user's permissions on it with the entries granting them | `acl` on the object, and `read` on that user unless it is the caller |
| Grant or revoke an ACL entry | the granting rule of access-control |
| Send a password reset, remove a user's second factors | `credentials` on the user |
| Approve a user | `write` on the user |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
| Read the sign-in statistics | `admin` held recursively on the root folder |
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |
| Read the default sign-in policy | `read` on the root folder |
| Change the default sign-in policy | `write` on the root folder |
| Read a client's sign-in policy | `read` on the client |
| Change a client's sign-in policy | `write` on the client |
| Set a sign-up folder, on the default or a client | in addition, `create` on that folder (else 422 naming `signup_folder_id`) |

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

#### Scenario: Default sign-in policy by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the default sign-in policy and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Statistics by a delegate
- **WHEN** walter, holding only `read` recursively on the root folder, requests `GET /api/statistics`
- **THEN** the response is 403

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
return the events targeting or related to that object, each only when the caller holds on the event's
target `acl` for an ACL event and `read` for any other, so that a page MAY hold fewer events than its size;
without one, the events of the whole directory.

#### Scenario: Membership found from both sides
- **WHEN** `alice` was added to `wiki-editors`, and the events of `alice` are requested
- **THEN** the `membership.add` event is among them, as it is among the events of `wiki-editors`

#### Scenario: Grant on an unreadable object
- **WHEN** alice was granted `read` on the folder `finance`, and carol, who holds `read` on alice but nothing on `finance`, requests the events of `alice`
- **THEN** the `acl.grant` event is not among them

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
- **WHEN** a wrong password for alice was posted from `203.0.113.7`, and carol, holding `read` on alice but no `admin` on the root folder, requests the events of alice
- **THEN** the `signin.failure` event is returned without its client address

## ADDED Requirements

### Requirement: Sign-in statistics over the API
`GET /api/statistics` SHALL return, for a period and a bucket size, one series per counted step and
outcome, each holding the sum of its counts in every bucket of the period, zero where nothing was
counted. `bucket` SHALL be `hour` (the default) or `day`, a day being a UTC day; `from` and `to`, RFC 3339
times, SHALL default to the last 24 hours up to now, and the period SHALL run from the start of the
bucket holding `from` to the end of the bucket holding `to`. A period of more than 8 days in hourly
buckets or more than 400 days in daily buckets, or one whose `from` is after its `to`, SHALL be refused
with 400 naming `from`; a malformed value SHALL be refused with 400 naming the parameter.

#### Scenario: Last 24 hours
- **WHEN** an administrator holding `admin` recursively on the root folder requests `GET /api/statistics` at 2026-12-05T16:20:00Z
- **THEN** the response has 25 hourly buckets from 2026-12-04T16:00:00Z to 2026-12-05T17:00:00Z, with a series for completed sign-ins among them

#### Scenario: Daily buckets
- **WHEN** `GET /api/statistics?bucket=day&from=2026-11-05T00:00:00Z&to=2026-12-04T23:59:59Z` is requested
- **THEN** every series holds 30 values, one per UTC day

#### Scenario: Too long for hourly
- **WHEN** `GET /api/statistics?bucket=hour&from=2026-11-05T00:00:00Z&to=2026-12-05T00:00:00Z` is requested
- **THEN** the response is 400 naming `from`
