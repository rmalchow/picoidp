## MODIFIED Requirements

### Requirement: Approval
When a user is created awaiting approval, every active user holding `write` on that user SHALL be emailed
the user's name, email address and folder and a link to the user in the admin app, each at most once an
hour together with the emails about membership requests, a later email to the same approver within the hour
not being sent; when no such user exists, a
warning SHALL be logged. When a user is approved and is then active, the user SHALL be emailed that they
may sign in. These emails SHALL NOT delay the response that caused them. Rejecting a sign-up SHALL be
deleting the user.

#### Scenario: Approvers mailed
- **WHEN** uma holds `write` recursively on `signups`, the group `admins` holds `admin` recursively on the root, and nina is created in `signups` awaiting approval
- **THEN** uma and every active member of `admins` receive an email naming nina with a link to her in the admin app, and nina receives none

#### Scenario: Non-recursive entry on the folder
- **WHEN** pat's only entry is a non-recursive `write` on the folder `signups`, and nina is created there awaiting approval
- **THEN** pat receives no email

#### Scenario: Approvers mailed once an hour
- **WHEN** uma was mailed about nina, and ten minutes later omar is created awaiting approval in `signups`
- **THEN** uma receives no email about omar

#### Scenario: Approved user mailed
- **WHEN** uma approves nina
- **THEN** nina receives an email saying that she may sign in

#### Scenario: Disabled user approved
- **WHEN** nina, awaiting approval, was disabled, and uma approves her
- **THEN** nina receives no email
