## MODIFIED Requirements

### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the browser holds a valid session for My profile, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly four sections, each under its own path, in this order: My
apps (`/profile/apps`, the default, listing the user's applications), Groups (`/profile/groups`), Profile
(`/profile/profile`) and Security (`/profile/security`), each starting with one page headline naming it, in
the same style in every section, above the section's cards. It SHALL contain no administration functions. Its primary colour SHALL
follow the default theme's accent as the admin app's does. The top bar SHALL show the default theme's brand
as the sign-in pages' top bar shows a theme's: always a logo, the theme's, its text alternative the wordmark
or else `PicoIDP`, or else the built-in logo; beside it the wordmark as text only when the theme sets one,
hidden on a narrow window; in the dark colour scheme a theme's logo on a light plate. The top bar SHALL show the
user's avatar and display name as one button that opens a menu offering, in this order, "Administration"
linking to the profile's `admin_url` and carrying the picked theme, only when the profile carries one, a
switch to the other colour theme labelled by the theme it switches to, and, set apart and last, "Sign
out", which ends the session for My profile and lands on the sign-in page; the top bar SHALL hold no other link to the admin app. When the
self-service API answers 401, the app SHALL send the browser to `/login` with the current path as the
return target.
`GET /account` SHALL redirect to `/profile/`.

#### Scenario: Deep link while signed out
- **WHEN** `GET /profile/security` arrives without a session cookie
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Entry page by file name
- **WHEN** `GET /profile/index.html` arrives without a session cookie
- **THEN** the response redirects to `/login`

#### Scenario: Stale asset
- **WHEN** `GET /profile/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Deep link while signed in
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for My profile
- **THEN** the response is the app's entry page

#### Scenario: Signed in to another application only
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for wiki and none for My profile
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Old account bookmark
- **WHEN** `GET /account` arrives
- **THEN** the response redirects to `/profile/`

#### Scenario: No applications
- **WHEN** a signed-in user whom no client with a launch URL admits opens `/profile/apps`
- **THEN** the section shows that no applications are available

#### Scenario: Administration in the user menu
- **WHEN** carol, whose `GET /api/me` carries `admin_url` `https://admin.idp.acmealias.org/admin/`, opens the profile app and its user menu
- **THEN** the menu's first item "Administration" links to `https://admin.idp.acmealias.org/admin/`, and the top bar outside the menu links nowhere but to `/profile/`

#### Scenario: No administration item
- **WHEN** alice, whose `GET /api/me` carries no `admin_url`, opens the profile app's user menu
- **THEN** the menu offers the theme switch and "Sign out" and no link to the admin app

#### Scenario: Theme logo in the top bar
- **WHEN** the default theme has the wordmark `ACME` and a logo, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `ACME` and the text `ACME` beside it, and not the built-in logo

#### Scenario: Wordmark without a logo
- **WHEN** the default theme has the wordmark `ACME` and no logo, and alice opens the profile app
- **THEN** the top bar shows the built-in logo and the text `ACME` beside it

#### Scenario: Logo without a wordmark
- **WHEN** the default theme has a logo and no wordmark, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `PicoIDP` and no text beside it

#### Scenario: Nothing set
- **WHEN** the default theme sets neither a wordmark nor a logo, and alice opens the profile app
- **THEN** the top bar shows the built-in logo, named `PicoIDP`, and no text beside it

#### Scenario: Accent in the profile app
- **WHEN** the default theme's accent is `#c64600` and alice opens the profile app in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600`

#### Scenario: Four sections
- **WHEN** alice opens the profile app
- **THEN** its tabs are My apps, Groups, Profile and Security, in that order

#### Scenario: One headline per section
- **WHEN** alice opens each of the four sections in turn
- **THEN** each starts with its name as the page headline, in the same size, weight and position

### Requirement: Profile section
The profile app's Profile section SHALL be one card below the page headline "Profile" that shows the user's picture,
or their initials when there is none, beside the names and the read-only fields, and above them where
the section is too narrow for both. It SHALL have one edit mode, offered to every user, entered by an
Edit action in the card's header and left by Save or Cancel in its place. The picture SHALL be
changeable only in edit mode, through a drop zone that takes a dropped or chosen image and an action
that removes the picture shown. A chosen or removed picture SHALL be shown at once but sent only on
Save, after the changed names; Cancel SHALL send nothing and discard both. When a request of a Save is
refused, the requests after it SHALL NOT be sent, and the section SHALL stay in edit mode with what was
not applied still pending.

#### Scenario: Viewing
- **WHEN** `alice` opens the Profile section without editing
- **THEN** her picture is shown beside her names, with no drop zone and no remove action

#### Scenario: Picture sent on Save
- **WHEN** `alice` clicks Edit, drops a JPEG onto the drop zone and clicks Save
- **THEN** the dropped picture is shown before Save, and `PUT /api/me/avatar` is sent only on Save

#### Scenario: Cancel
- **WHEN** `alice` clicks Edit, removes her picture, changes her display name and clicks Cancel
- **THEN** no request is sent, and her picture and display name are shown unchanged

#### Scenario: Names refused
- **WHEN** `alice`, holding `write` on herself, changes her username to one `bob` holds and chooses a new picture, and clicks Save
- **THEN** the username is refused with 409, no avatar request is sent, and the section stays in edit mode with the new picture still shown

#### Scenario: Nothing to edit but the picture
- **WHEN** a user whose changeable fields are none opens the Profile section
- **THEN** the Edit action is offered, and in edit mode only the picture can be changed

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
be quiet row actions, not bordered buttons. Both SHALL take an optional reason in a row below the group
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
