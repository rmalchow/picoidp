## MODIFIED Requirements

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users, groups or clients. Deleting a user
SHALL remove every membership it holds; deleting a group SHALL remove every membership in it. Deleting a user, group or
folder SHALL remove it from every client's principals, audited as a change of each such client's
principals. Deleting a user or a client SHALL revoke every sign-in of that user or to that client. Deleting
an object SHALL remove every ACL entry naming it as target or as principal, in the same transaction.
Deleted objects SHALL be removed, not marked.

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

## REMOVED Requirements

### Requirement: Transitive membership
**Reason**: Groups no longer nest: a group's members are users only, so there is nothing to expand. A
folder as principal (access-control, client admission) stands for "everyone below it", which groups of
groups were used for.
**Migration**: Upgrading flattens existing nesting once: every user reached through a nested group becomes
a direct member of the outer group, expiring at the earliest expiry along the path, with a note naming the
nested group; group-in-group memberships are then deleted (design.md Decisions 2 to 4).
