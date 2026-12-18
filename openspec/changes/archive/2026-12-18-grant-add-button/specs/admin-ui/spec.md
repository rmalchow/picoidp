## MODIFIED Requirements

### Requirement: Access section
The Access section SHALL offer an Incoming view, listing the entries that apply to the object, when the
caller holds `acl` on it, and, for a user, group or folder, an Outgoing view, listing the entries naming the
object as principal and those naming what the object stands for (for a user its principals under
access-control other than itself, for a group or folder the folders above it), each of the latter listed
with the group or folder it is held through, on targets the caller holds `acl` on. The Outgoing view SHALL
be offered when the caller holds `acl` on any object, and the Access section only when one of its views is.
The view SHALL be part of the URL. Each entry SHALL be shown in a row of principal, permissions and target,
in that order, the object itself marked as such where it is the principal or the target: the entries
of one principal on one target that agree in recursion and inheritance SHALL share a row, each permission
revocable on its own, the recursion stated once; an inherited entry SHALL name the folder it targets and
lead to that folder's Access section instead of offering revocation. In the Incoming view the entries inherited from folders above SHALL be listed first, under their own
heading, and the entries granted on the object itself after them, under the heading "Granted here". The
section head SHALL carry an Add control that opens a dialog holding the grant form, and the form SHALL NOT
be a row of the list. The form shows the object from the start as the target in the Incoming view and as the
principal in the Outgoing view, takes the other side, and grants one or more permissions at once, recursively
only on a folder, stating for each what it allows and implies and reporting each refusal. The form SHALL show its Add and Cancel
buttons once a principal or a permission is chosen, and Add SHALL be enabled only for a valid entry, a principal that is a user, group or folder and at least one permission the caller
holds on the target together with `acl`, and the form SHALL otherwise say what is missing. A full grant SHALL
close the dialog and reload the list; Cancel and Escape SHALL close it and clear the form, and the focus SHALL
return to the Add control. The Incoming view SHALL show, on request, the permissions a chosen user holds on the object
with the entries granting them, in the same row layout, and, when `read` is held without an entry giving it,
that it comes from being a member of the group or else from objects below. Showing an entry or its revocation SHALL not move the other rows. The
section SHALL fit a 390 px wide viewport without horizontal scrolling.

#### Scenario: Direct entry in the Outgoing view
- **WHEN** an administrator opens erin's Outgoing view, while erin holds `admin` recursively on `staff/sales` through an entry naming her and `read` through the group `sales`
- **THEN** the `admin` row shows erin's chip marked "this user" and the `read` row shows the group `sales`

#### Scenario: Grant form before the pick
- **WHEN** an administrator opens the Outgoing view of erin and presses Add
- **THEN** the dialog shows erin as the principal and a search for the target, and permissions can be chosen only once a target is picked

#### Scenario: Grant needs a permission
- **WHEN** an administrator in the Incoming view of `staff/sales` picks the group `sales` in the dialog and ticks nothing
- **THEN** Add is disabled and the dialog says a permission is missing

#### Scenario: Read from below explained
- **WHEN** an administrator checks bob on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** bob is shown holding `read`, through no entry, because he holds access to objects inside `staff`

#### Scenario: Read as a member explained
- **WHEN** an administrator checks alice on the group `eng-admins` while alice, holding no entry, is its member
- **THEN** alice is shown holding `read`, through no entry, because she is a member of `eng-admins`

#### Scenario: Inherited first
- **WHEN** the Incoming view of alice lists an inherited entry and an entry granted on alice
- **THEN** the inherited entry is listed under "Inherited from folders above" first, and the entry granted on alice under "Granted here" after it

#### Scenario: Inherited entry
- **WHEN** the Incoming view of alice lists the entry of `admins` targeting the root folder
- **THEN** the row names the root folder as target, leads to its Access section, and offers no revocation

#### Scenario: Outgoing within the delegation
- **WHEN** carol, holding `acl` on `staff` but not on the root folder, opens the Outgoing view of `eng-admins`, which holds `read` on `staff` and `admin` on the root folder
- **THEN** the view lists the entry on `staff` and not the one on the root folder

#### Scenario: Held through a group
- **WHEN** an administrator opens bob's Outgoing view, while bob is a member of `eng-admins`, which holds `write` and `credentials` recursively on `staff/engineering`
- **THEN** both entries are listed for bob in one row, with `eng-admins` as principal, without anything to ask for them

#### Scenario: One row per principal and target
- **WHEN** the Incoming view of `staff/engineering` lists the recursive entries `write` and `credentials` of `eng-admins` on it
- **THEN** one row shows `eng-admins` with both permissions, the recursion once, and a revocation for each permission

#### Scenario: Several permissions at once
- **WHEN** an administrator in the Outgoing view of `eng-admins` picks the folder `staff/engineering`, ticks `write` and `credentials` and "and below", and grants
- **THEN** two requests `POST /api/objects/{engineering}/acl` are sent, with `{"principal_id": "<eng-admins>", "permission": "write", "recursive": true}` and the same for `credentials`, and a notice names both

#### Scenario: Access without acl
- **WHEN** carol, holding `credentials` but not `acl` on alice and `acl` on `staff/sales`, opens `/admin/objects/{alice}/access`
- **THEN** only the Outgoing view is offered

#### Scenario: No acl anywhere
- **WHEN** bob, holding `write` and `credentials` on `staff/engineering` and `acl` on nothing, opens `/admin/objects/{alice}/access`
- **THEN** no Access section is offered and alice's Attributes section is shown

#### Scenario: Client without acl
- **WHEN** carol, holding `read` but not `acl` on the client `wiki`, opens `/admin/objects/{wiki}/access`
- **THEN** the Attributes section of `wiki` is shown and no Access section is offered

#### Scenario: Phone width
- **WHEN** the Incoming view of `staff/engineering` with four entries is shown 390 px wide
- **THEN** the page is not wider than the viewport and every revocation is reachable
