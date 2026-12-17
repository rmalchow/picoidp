## MODIFIED Requirements

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200, each with its time,
actor, action, target, related object and detail, and a cursor to the next page exactly when older events
of the same query follow. `since` and `until`, RFC 3339 times, SHALL limit the events to those that
occurred at or after `since` and before `until`; a malformed time SHALL be refused with 400 naming the
parameter. `actor`, a principal's id, SHALL limit the events to those whose actor it is, and `action`, one of
the actions the action list names, to those recorded with it; a malformed `actor` or an unknown `action` SHALL
be refused with 400 naming the parameter. The filters SHALL combine with each other and with the others. A target that exists SHALL be named as a related object is; one that no longer exists SHALL be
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

#### Scenario: Actor and action filters combined
- **WHEN** carol updated alice (`user.update`), an administrator recorded the `user.create` of alice, and `GET /api/audit?actor={carol}&action=user.update` is requested
- **THEN** only carol's `user.update` event is returned

#### Scenario: Unknown action refused
- **WHEN** `GET /api/audit?action=nope` is requested
- **THEN** the response is 400 naming `action`

## ADDED Requirements

### Requirement: Audit action list
`GET /api/audit/actions` SHALL return `actions`: every action an audit event is recorded with, which are the values
the audit listing's `action` parameter takes. Any caller holding the admin app's session may read it.

#### Scenario: Action list
- **WHEN** an administrator requests `GET /api/audit/actions`
- **THEN** the response is 200 and `actions` contains `signin.success` and `theme.update`
