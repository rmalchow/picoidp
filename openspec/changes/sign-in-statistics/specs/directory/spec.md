## MODIFIED Requirements

### Requirement: Audit trail
Every write to the directory SHALL record an audit event with the time, the actor's id and name, the
action, the target object and a JSON detail, in the same transaction as the write: a write that rolls
back SHALL leave no event, and a write whose event cannot be recorded SHALL fail. Writes made by the
system itself SHALL name the system as actor, distinguishable from any user; a write without an actor
SHALL be refused. An event whose actor is neither a user nor the system SHALL name an anonymous actor,
distinguishable from both, and MAY have no target object. Every event recorded
while serving a request, or by work that request started, SHALL carry the request's client address in
its recorded form; any other event SHALL carry none. An event SHALL keep the actor's name after the
actor is deleted. An event about a membership SHALL be findable from both the group and the member.
The detail SHALL NOT contain secrets.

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
