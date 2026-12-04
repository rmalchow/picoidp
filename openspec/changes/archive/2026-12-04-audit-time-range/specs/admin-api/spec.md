## MODIFIED Requirements

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200, each with its time,
actor, action, target, related object and detail, and a cursor to the next page exactly when older events
of the same query follow. `since` and `until`, RFC 3339 times, SHALL limit the events to those that
occurred at or after `since` and before `until`; a malformed time SHALL be refused with 400 naming the
parameter. A target that exists SHALL be named as a related object is; one that no longer exists SHALL be
marked deleted, with the name the event's detail records for it when it records one. An actor that is an
existing user the caller can read SHALL be named as a related object is. With an object named, it SHALL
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
