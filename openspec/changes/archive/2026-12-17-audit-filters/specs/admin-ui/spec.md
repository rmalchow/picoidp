## MODIFIED Requirements

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section, offered as the Directory browser
requirement says, and the whole directory's under
`/admin/audit`, newest first, in pages by the admin API's cursor, each as one row of a detail control,
time, actor, action and target, in that order, the target omitted in an object's section. The whole log's toolbar SHALL
hold, in this order, an actor field, an action field, the time range, a clear slot and the pager at its end. The actor
field SHALL be a combobox that searches people, groups and clients as its text is typed and sets the actor filter when
one is picked; an emptied field ends that filter. The action field SHALL be a combobox over the actions the admin API
lists, each shown in words, that filters the list as its text is typed and sets the action filter when one is picked.
The clear slot SHALL show only while a filter is set and SHALL reset every filter. The filters SHALL be the URL's
parameters `actor`, `action`, `period`, `from` and `to`, so that the page reached by such an address shows the
filtered trail, and any change of a filter SHALL return to the first page. These views SHALL
offer a time range as a From and a To day, always shown, and a choice of any time, the last 24 hours, week
or month, or a custom range: a preset SHALL fill the days and disable them, a custom range SHALL enable them,
and any time SHALL clear them; a preset SHALL reach back from the present moment, a custom range SHALL span
whole local days. A row SHALL open on request the event's detail below it, without moving the row's
columns, as one line per field, naming referenced objects as entity chips, a pair of old and new value as a
change from one to the other, omitting empty values and abbreviating ids; the client address, where the
API returns it, SHALL be one of these lines. A target that no longer exists SHALL be marked deleted under
the name the event recorded; an event without a target SHALL show none, and an anonymous actor SHALL be
named as such. The link to the whole directory's log SHALL be offered only when a root of the caller is
the root folder with `admin` among its permissions; `/admin/audit` SHALL lead any other caller to the
Overview. An action SHALL be named in words and marked as adding, removing or changing. A sign-in's
factor kinds and methods, and the kind of its passkey answer, SHALL be shown in words, older events'
methods included.

#### Scenario: Actor picked
- **WHEN** an administrator types "ali" into the whole log's actor field and picks alice
- **THEN** the URL carries `actor` with alice's id, the trail lists only her actor's events, and the clear slot is shown

#### Scenario: Action filtered by typing
- **WHEN** an administrator types "theme" into the action field
- **THEN** the field lists the actions whose words contain it, such as "Theme changed", and picking one sets `action`

#### Scenario: Clear slot resets the filters
- **WHEN** an administrator with an actor, an action and the period "Last week" set chooses the clear slot
- **THEN** the URL holds none of these parameters, the fields are empty and the trail is listed again from its first page

#### Scenario: Whole log refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/audit`
- **THEN** the Overview is shown

#### Scenario: Next page
- **WHEN** alice's Audit section shows a page and a next page exists, and the administrator moves to it
- **THEN** the next older events are shown

#### Scenario: Preset range
- **WHEN** an administrator chooses "Last week" on 2026-12-04
- **THEN** From shows 2026-11-27, both days are disabled, and only events of the last 7 × 24 hours are listed

#### Scenario: Custom range
- **WHEN** an administrator chooses a custom range from 2026-12-01 to 2026-12-03
- **THEN** the events from the start of 2026-12-01 up to the end of 2026-12-03, local time, are listed

#### Scenario: Change shown as a transition
- **WHEN** the detail of a `user.update` event of alice is opened, its detail holding `{"changes": {"enabled": [true, false]}}`
- **THEN** it reads `enabled` `true → false`

#### Scenario: Deleted target
- **WHEN** the whole log lists the `user.delete` event of `dave`, who no longer exists
- **THEN** the target reads `dave`, marked deleted, and is not a link

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no link to the whole directory's audit log is offered

#### Scenario: Failed sign-in shown
- **WHEN** the whole log lists a `signin.failure` event for a name that matched no user, recorded from `203.0.113.7`
- **THEN** its row names an anonymous actor, the action as a failed sign-in, and no target, and its detail shows `203.0.113.7`

#### Scenario: Sign-in in words
- **WHEN** the detail of a `signin.success` event with `{"amr": "pwd otp mfa", "factors": "password totp"}` is opened
- **THEN** both lines read "Password + Authenticator code"

#### Scenario: Older passkey sign-in
- **WHEN** the detail of an older `signin.success` event with `{"amr": "hwk mfa", "passkeys": "key-uv"}` is opened
- **THEN** its methods read "Passkey with PIN"
