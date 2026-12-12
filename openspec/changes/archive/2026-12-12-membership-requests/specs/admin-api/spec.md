## MODIFIED Requirements

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a group's members, a user's memberships, a client's principals, an object's audit events | `read` on the object |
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

## ADDED Requirements

### Requirement: Membership requests over the API
`GET /api/requests` SHALL list, newest first and paged by the listing cursor, the membership requests the
caller may decide, each with its id, kind, reason and time, its group and its user rendered as objects, and,
for `extend`, the membership's expiry and the request's suggested expiry. `POST /api/requests/{id}/approve`
SHALL approve a request under the directory's rules, with the body's `expires_at` as the expiry, absent or
null for none, and its `note`, absent for the directory's default; `POST /api/requests/{id}/decline` SHALL
decline it. A request that does not exist, or whose group or user the caller cannot read, SHALL be answered
with 404. The requester SHALL be emailed after the decision commits when active, naming the group and the
outcome. `GET /api/approvals` SHALL report whether the caller holds `write` on some user or `members` on some
group, the number of users awaiting approval the caller holds `write` on, and the number of requests the
caller may decide. When a request is made, every active user who may decide it, other than the requester,
SHALL be emailed, as approvers of a sign-up are; when there is none, a warning SHALL be logged. No email
SHALL contain the reason, and these emails SHALL NOT delay the response that caused them.

#### Scenario: Requests listed
- **WHEN** bob holds `members` on `oncall` and `read` on alice and carol, alice asked to join `oncall` and then carol to extend her membership in it until 2027-01-31
- **THEN** `GET /api/requests` lists carol's request first, with her membership's expiry and a suggested expiry, then alice's

#### Scenario: Approved with an expiry
- **WHEN** bob approves alice's `join` request for `oncall` with `{"expires_at": "2027-06-30T21:59:59Z"}`
- **THEN** the response is 204, alice is a member of `oncall` until then, and alice receives an email that her request was approved

#### Scenario: Declined
- **WHEN** bob declines alice's request for `oncall`
- **THEN** the response is 204, alice is not a member, a `membership.request.decline` event names bob, and alice receives an email that her request was declined

#### Scenario: Decided meanwhile
- **WHEN** bob approves alice's request after carol declined it
- **THEN** the response is 404 and nothing changes

#### Scenario: Without members
- **WHEN** walter, holding `read` on `oncall` and on alice but not `members` on `oncall`, approves alice's request for it
- **THEN** the response is 403 and the request remains

#### Scenario: Approvers mailed
- **WHEN** alice asks to join `oncall`, bob and the active members of `admins` may decide it, and alice herself holds `members` on `oncall`
- **THEN** bob and every active member of `admins` but alice receive an email naming alice and `oncall`, whose subject and body do not contain her reason

#### Scenario: Shared hourly limit
- **WHEN** uma was emailed about nina's sign-up, and ten minutes later alice asks to join a group uma may decide
- **THEN** uma receives no email about alice's request

#### Scenario: Summary
- **WHEN** uma holds `write` recursively on `signups`, where nina awaits approval, and `members` on `oncall`, for which alice and carol hold requests
- **THEN** `GET /api/approvals` reports uma as an approver with 1 sign-up and 2 requests

#### Scenario: Nothing to approve
- **WHEN** walter holds only `read` on the root folder
- **THEN** `GET /api/approvals` reports him as no approver with 0 sign-ups and 0 requests
