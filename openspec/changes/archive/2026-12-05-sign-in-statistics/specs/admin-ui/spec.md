## MODIFIED Requirements

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of users, groups,
clients and folders as their sections list them by default (active users only; no folder above the caller's
roots), each linking to its section, and, for a caller offered the whole directory's audit log, its latest
events and the sign-in statistics card. A caller who holds no more than `read` on any root SHALL be told
that they may look but not change anything.

#### Scenario: Delegated scope stated
- **WHEN** bob, holding `write` and `credentials` recursively on `staff/engineering`, opens the admin app
- **THEN** the Overview shows `engineering` with `read`, `write` and `credentials`, and says that he cannot create, delete or move objects or grant access there

#### Scenario: Counts as the lists
- **WHEN** bob, whose root `staff/engineering` holds 8 users of whom alice is disabled and no subfolder, opens the Overview
- **THEN** it shows 7 users, as the Users list shows them, and 1 folder, his root

#### Scenario: Read-only caller
- **WHEN** walter, holding only `read` on the root folder, opens the Overview
- **THEN** it says that he may look at the whole directory without changing anything, and shows no sign-in statistics

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section and the whole directory's under
`/admin/audit`, newest first, in pages by the admin API's cursor, each as one row of a detail control,
time, actor, action and target, in that order, the target omitted in an object's section. These views SHALL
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
Overview. An action SHALL be named in words and marked as adding, removing or changing.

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

### Requirement: Dates in the browser's time zone
The app SHALL show times and dates in the browser's time zone, times found in an audit event's detail
included, except days of daily statistics, which SHALL be UTC days and SHALL be shown as such. An expiry SHALL be picked as a day and sent as the instant that ends that day in the browser's
time zone (23:59:59 local), and SHALL be shown as the local day of its instant.

#### Scenario: Expiry picked
- **WHEN** an administrator in a browser set to Europe/Berlin picks 2027-01-31 as alice's expiry and saves
- **THEN** the request body is `{"expires_at": "2027-01-31T22:59:59.000Z"}`

#### Scenario: Expiry shown
- **WHEN** alice's expiry is `2027-01-31T22:59:59Z` and her page is opened in a browser set to Europe/Berlin
- **THEN** the expiry reads 2027-01-31

#### Scenario: Time in an audit detail
- **WHEN** the detail of a `user.update` event holding `{"changes": {"expires_at": [null, "2027-01-31T23:30:00Z"]}}` is opened in a browser set to Europe/Berlin
- **THEN** the new value reads 2027-02-01 00:30:00

#### Scenario: Daily statistics in UTC days
- **WHEN** an administrator in a browser set to Europe/Berlin opens `/admin/statistics` and chooses 30 days
- **THEN** each value is labelled with its UTC day and the view says that days are UTC days

## ADDED Requirements

### Requirement: Sign-in statistics
For a caller offered the whole directory's audit log, the Overview SHALL show a card with the numbers
of successful sign-ins, failed sign-ins, second-factor failures and throttle refusals of the last 24
hours and a chart of them per hour, and SHALL offer from it a view at `/admin/statistics` with a choice
of the last 24 hours, 7 days, 30 days or 13 months, showing a larger chart and the total of every
counted step and outcome for the period. When the statistics cannot be read, the card SHALL NOT be
shown. `/admin/statistics` SHALL lead any other caller to the Overview.

#### Scenario: Card for a root administrator
- **WHEN** an administrator holding `admin` recursively on the root folder opens the Overview after 31 sign-ins and 4 failed sign-ins in the last 24 hours
- **THEN** the card shows 31 successful and 4 failed sign-ins and a chart of the last 24 hours

#### Scenario: Longer period
- **WHEN** that administrator opens the card's view and chooses 13 months
- **THEN** the view shows daily values for the last 13 months and the totals of every counted step and outcome

#### Scenario: Delegate
- **WHEN** carol, whose roots lie below `staff`, opens the Overview or `/admin/statistics`
- **THEN** no statistics are shown, and `/admin/statistics` shows the Overview
