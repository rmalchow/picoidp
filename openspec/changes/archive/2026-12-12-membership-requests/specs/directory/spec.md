## ADDED Requirements

### Requirement: Membership requests
A membership request SHALL be one user asking about one group, of the kind `join` or `extend`, with an
optional reason of at most 200 characters on one line and the time it was made; a user SHALL have at most
one open request per group, whatever its kind. A `join` request SHALL be refused while the user is a current
member of the group; an `extend` request SHALL be refused unless the user is a current member whose
membership has an expiry. Approving a `join` request SHALL add the membership, and approving an `extend`
request SHALL renew it, each with the expiry the approver gives and, for `extend`, the note kept unless the
approver gives one; a request SHALL be approved or declined at most once. A request SHALL end, deleted, when
it is approved, declined or withdrawn, when its user or group is deleted, and when its pair's membership is
added or renewed; an `extend` request SHALL also end when its membership is removed or deleted by the purge.
Making, withdrawing, approving and declining a request SHALL be directory writes, each audited as an event
about a membership, the requester the actor of making and withdrawing; the approval SHALL record the
membership's own event too, in the same transaction. Every other end SHALL record no event of its own. The
suggested expiry of an `extend` request SHALL be the later of the membership's expiry and the current time,
plus the time from when that expiry was set to the expiry, at least one day.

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
