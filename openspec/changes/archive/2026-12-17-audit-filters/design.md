# Design: audit filters

## Decision 1: the action enum is a list, kept whole by a test

The audit action is a free string written at each recording call (`s.record(tx, actor,
"membership.add", …)`). Nothing in the backend listed them, so a 400 for an unknown action could not
be written without first making the list. `directory.AuditActions` is that list. It is the single
source: the handler checks the parameter against it, `GET /api/audit/actions` returns it, and the
admin app's action select is filled from that endpoint.

The risk is drift: a new recording call with a name the list lacks would be unfilterable and
refused. `TestAuditActionsListed` parses the non-test Go sources and checks every string literal
passed as the action of a `record`, `Record` or `event` call against the list. Two kinds of action
are not literals and are listed by hand: `<kind>.move` and `<kind>.delete` (built from the object's
kind), and the three membership request decisions (passed in as a parameter).

Rejected: a frontend constant. It would be a second copy, and nothing would check it against the
backend.

## Decision 2: the action field is a combobox with minLength 0

The shared `kit-combobox` searches after a pause and only once the text reaches `minLength`. The
action field uses `minLength` 0, so a click on the empty field lists every action, and typing narrows
the list by the action's code or its words ("theme" matches `theme.update`, "Theme changed"). The
choice is a combobox and not a native `<select>`, because a native select cannot be typed into.

The combobox kept its last searched text as an empty string, so the first click on an empty field
(where the last search was also "") never searched. The fix is that the field starts with no search
done (`null`), in `shared-ui/angular/combobox.ts`. It changes nothing for the top bar search, whose
`minLength` of 2 already returns before the search.

## Decision 3: filters are the page's inputs, written to the URL by the list

The filters are `actor`, `action`, `period`, `from` and `to` query parameters of `/admin/audit`. The
page takes them as inputs (the app already binds query parameters to inputs), passes them to the
audit list, and the list writes a change with `router.navigate(..., { replaceUrl: true })`, as the
object list does. A reloaded or shared address therefore shows the filtered trail.

Rejected: keeping the filters as the list's own signals (the first version). The URL would not
match the view after a reload, and "back" would not undo a filter.

An object's section and the overview use the same list with `paged` off: they show no toolbar and
take none of the filters, so their behaviour is unchanged.

## Decision 4: an actor's name comes from the URL's id

A picked actor sets `actor` to the person's id. When the page is opened with an `actor` id, the field
shows the name read by the search API (`resolve`); if the caller cannot read that object, the field
shows the short id, as the event rows do. Only users act in this model, but the picker offers groups
and clients as the request asked, so a group or client picked shows its own name.
