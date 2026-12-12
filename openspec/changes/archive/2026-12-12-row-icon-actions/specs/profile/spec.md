## MODIFIED Requirements

### Requirement: Own groups
`GET /api/me/groups` SHALL list, by name and paged by the listing cursor, the groups the caller is a current
member of, each with its name, description, the folders above it from the root folder (id and name), the
membership's expiry and the caller's open request for it, if any, and `q` SHALL keep those it matches as the
admin search matches. Membership alone SHALL list a group with its folders.
`GET /api/me/groups/available` SHALL list, by name and paged by the listing cursor, the groups the caller
holds `read` on and is not a current member of, each with its name, description, the folders above it from
the root folder and the caller's open request for it, if any, and `q` SHALL keep those it matches as the
admin search matches. Neither SHALL carry anything else about a group. `POST
/api/me/groups/{id}/request` SHALL make the caller's `join` or `extend` request for the group under the
directory's rules, answering 404 for a group that does not exist or that the caller neither reads nor is a
current member of, 409 when the directory refuses it, and 422 naming `reason` for a refused reason. `DELETE
/api/me/groups/{id}/request` SHALL withdraw the caller's open request for the group, answering 404 when there
is none. The Groups section SHALL show the two lists as sub-tabs directly below its headline, "Your groups"
(the default) and "Available groups", each under its own path, each a list as the admin app's object lists:
a search field whose text is kept in the URL, numbered pages with a page size, 10 at first, the range shown
and the total, and an empty state that offers to clear a search. Each group SHALL be shown as the admin app's list
chip of a group: its icon, its name, the folders above it as plain text, and its description or a "no
description" placeholder. "Your groups" SHALL mark a membership's expiry and offer "Request extension" for a
membership with an expiry; "Available groups" SHALL offer "Apply" on each. These actions and "Withdraw" SHALL
be icons, named by their tooltip, faint until the row is hovered or focused. Both SHALL take an optional reason in a row below the group
before sending, and a group with an open request SHALL show that it was requested and offer to withdraw it
instead.

#### Scenario: Your groups
- **WHEN** alice is a member of `engineering`, and of `wiki-editors` until 2027-01-31, and her membership in `oncall` expired yesterday
- **THEN** "Your groups" lists `engineering` and `wiki-editors`, marks `wiki-editors` "Expires 2027-01-31", and offers "Request extension" on `wiki-editors` only

#### Scenario: Group shown as a chip
- **WHEN** alice is a member of `oncall` in the folder `teams` below the root folder, described "Pager rotation"
- **THEN** its row shows the group icon, `oncall`, "Directory › teams" and "Pager rotation"

#### Scenario: Folders of an unreadable group
- **WHEN** alice holds nothing on the group `board` in the root folder and is its member
- **THEN** `GET /api/me/groups` lists `board` with the root folder as its path

#### Scenario: Your groups paged and searched
- **WHEN** alice is a member of 30 groups and opens `/profile/groups/mine?q=eng`
- **THEN** `GET /api/me/groups?q=eng&limit=10` is sent, and the list shows the first 10 of the groups it answers and their total

#### Scenario: Sub-tabs
- **WHEN** alice opens `/profile/groups`
- **THEN** she lands on "Your groups" at `/profile/groups/mine`, and "Available groups" is the other sub-tab, at `/profile/groups/available`

#### Scenario: Nothing matches
- **WHEN** alice searches "Available groups" for `zz` and no group matches
- **THEN** the list says "No group matches “zz”." and offers "Clear search"

#### Scenario: Available through a folder
- **WHEN** the folder `staff` holds a recursive `read` on `teams`, which holds the groups `oncall` and `finance`, and alice in `staff/engineering` is a member of `oncall`
- **THEN** "Available groups" lists `finance` and not `oncall`

#### Scenario: Unreadable group not offered
- **WHEN** alice holds nothing on the group `board`
- **THEN** "Available groups" does not list `board`, and `POST /api/me/groups/{board}/request` is answered with 404

#### Scenario: Apply with a reason
- **WHEN** alice chooses "Apply" on `finance`, types "Quarter-end help" and sends
- **THEN** `finance` shows that it was requested and offers to withdraw it

#### Scenario: Withdrawn
- **WHEN** alice withdraws her request for `finance`
- **THEN** her request no longer exists, a `membership.request.withdraw` event names her, and `finance` offers "Apply" again

#### Scenario: Reason too long
- **WHEN** alice applies to `finance` with a reason of 201 characters
- **THEN** the response is 422 naming `reason` and nothing is stored

#### Scenario: Extension of a membership without expiry
- **WHEN** alice requests an extension of her membership in `engineering`, which has no expiry
- **THEN** the response is 409 and nothing is stored

#### Scenario: Extension without read on the group
- **WHEN** alice, holding nothing on `wiki-editors`, is its member until 2027-01-31 and requests an extension
- **THEN** her request is stored
