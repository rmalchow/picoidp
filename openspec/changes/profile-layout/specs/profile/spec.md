## ADDED Requirements

### Requirement: Profile section
The profile app's Profile section SHALL be one section headed "Profile" that shows the user's picture,
or their initials when there is none, beside the names and the read-only fields, and above them where
the section is too narrow for both. It SHALL have one edit mode, offered to every user, entered by an
Edit action in the section header and left by Save or Cancel in its place. The picture SHALL be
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
