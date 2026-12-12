## MODIFIED Requirements

### Requirement: Pending approvals
The app SHALL offer a page Pending approvals, and its sidebar entry Approvals with the number waiting when it
is not zero, exactly when the admin API reports the caller as an approver. The page SHALL list, each in pages with the range shown and the total, the
users awaiting approval the caller holds `write` on, offering Approve, as the user's Approve… does, and,
where the caller holds `delete` on the user, Reject, deleting the user after an inline confirmation; and the
membership requests the caller may decide, each with its user, kind, group, reason as text and time and, for
an extension, the membership's expiry, offering Approve… and Decline, Decline confirmed inline. Approve… SHALL
open the expiry, and for a `join` a note, in an edit row below the request as Renew does, the expiry empty
for a `join` and prefilled with the suggested expiry for an `extend`. Each decision SHALL be confirmed by a
notice and SHALL update the lists and the numbers waiting; a request decided meanwhile SHALL be reported as
already decided and the list reloaded.

#### Scenario: Entry for an approver
- **WHEN** bob, holding `members` on `oncall` and nothing on any user, opens the admin app while nothing waits
- **THEN** the sidebar lists Approvals directly below Overview, on one line, without a number

#### Scenario: No entry
- **WHEN** walter, holding only `read` on the root folder, opens the admin app
- **THEN** the sidebar does not list Approvals

#### Scenario: Extension prefilled
- **WHEN** bob chooses Approve… on carol's request to extend `oncall`, until 2027-01-31, whose suggested expiry is 2027-03-02
- **THEN** a row opens below the request with the expiry 2027-03-02 focused, and Approve sends that day

#### Scenario: Sign-up approved here
- **WHEN** uma approves nina on Pending approvals
- **THEN** nina is approved, the notice says she was sent an email, and the sign-up is no longer listed

#### Scenario: Reject offered with delete only
- **WHEN** uma holds `write` but not `delete` on nina, who awaits approval
- **THEN** nina's row offers Approve and no Reject

#### Scenario: Reason shown as text
- **WHEN** alice's request carries the reason `<b>urgent</b>`
- **THEN** the page shows `<b>urgent</b>` literally
