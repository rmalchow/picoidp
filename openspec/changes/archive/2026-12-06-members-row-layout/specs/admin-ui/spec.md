## MODIFIED Requirements

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each in pages by the admin API's cursor, searchable, filterable to entries with an expiry, and
showing each entry's expiry with its note below it, apart from the member, and on a member itself its TOTP, number of passkeys and, when its email is not verified, an "Unverified" mark. The list SHALL end with a row adding entries. Adding a member SHALL
offer users only. Adding a user to groups SHALL be offered, with one optional expiry date and note for all
of them, when the caller holds `members` on a group, offering only such groups the user is not already a
member of. Several members or groups SHALL be addable at once, each refusal reported. Adding, renewing and
removing a member SHALL be confirmed by a notice. Renewing an entry SHALL open its expiry and note in an edit
row directly below the entry, at most one at a time, opening another closing the first; the edit row SHALL
take the focus, show the entry's errors, close when the entry leaves the shown page, and close on Cancel or
Escape, the focus returning to the entry's Renew button, or to the list's filter field when the entry is gone.


#### Scenario: Member and entry kept apart
- **WHEN** the member list of `sales-team` shows erin, who has a passkey, with an expiry and the note "Temporary"
- **THEN** "Passkey" is shown on erin, and "until" with the date is shown beside her with "Temporary" on the line below

#### Scenario: Add to group
- **WHEN** ivan, holding `read` on frank and `members` on the groups `engineering` and `eng-admins` and on no other group, adds frank to a group from frank's memberships list
- **THEN** only `engineering` and `eng-admins` are offered, and after choosing `eng-admins` frank is its member

#### Scenario: Several groups at once
- **WHEN** an administrator picks `oncall` and `engineering` in the row adding nina to groups, sets the expiry 2027-01-31 and adds
- **THEN** both are shown above the field while picked, two requests add nina to both groups until the end of 2027-01-31, and one notice names both

#### Scenario: Current groups not offered
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, opens the row adding bob to groups, bob being a member of both
- **THEN** no group is offered

#### Scenario: Expiring members
- **WHEN** an administrator filters the members of `wiki-editors`, whose members are alice, carol, uma and zoe, zoe until 2027-02-28, to entries with an expiry
- **THEN** only zoe is listed, with her expiry

#### Scenario: Members picker offers users only
- **WHEN** an administrator adds a member to `eng-admins` and types `eng`
- **THEN** the picker offers users matching `eng` and no group

#### Scenario: Cancel resets
- **WHEN** an administrator has picked users in the row adding members to `eng-admins` and cancels
- **THEN** the row is empty and nothing was added

#### Scenario: Factors of members
- **WHEN** an administrator opens the group `finance`, whose members are walter, with an authenticator app and two passkeys, and xena, with an authenticator app only
- **THEN** walter's row shows TOTP and Passkey ×2, and xena's row shows TOTP

#### Scenario: Unverified member
- **WHEN** an administrator opens the group `finance`, whose member xena's email is not verified
- **THEN** xena's row shows Unverified

#### Scenario: Renew in place
- **WHEN** an administrator renews zoe, until 2027-02-28, in the members of `wiki-editors`, then renews uma
- **THEN** zoe's expiry and note open in a row directly below zoe, the expiry field focused, and opening uma's closes zoe's

#### Scenario: Escape closes the renew row
- **WHEN** an administrator presses Escape in the row renewing zoe
- **THEN** the row closes, nothing is changed, and zoe's Renew button has the focus
