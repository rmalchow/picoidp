## Context

### What a theme is, in this repo

A **login theme** is six fields that change how the server-rendered sign-in pages (`/login`,
`/login/mfa`, `/signup`, …) look: `wordmark` (the name in the tab title and the logo's text
alternative), `heading`, `message`, `accent` (one `#rrggbb` colour), `logo` and `background` (images).
They live in the `settings` table, one row per **scope**: the row with the nil UUID is the **default**
(`directory.DefaultSettingsID`), any other row belongs to one OIDC client and is keyed by the client's
object id. A page for client `crm` is built by `web.merge(def, own)` in `backend/internal/web/theme.go`:
field by field, crm's value if it is non-empty, else the default's, else the built-in look. Example, as
the development data seeds it:

| Field | Default row | crm's row | crm's sign-in page shows |
|---|---|---|---|
| wordmark | `ACME` | `""` | `ACME` |
| heading | `Sign in to ACME` | `Sign in to Sales CRM` | `Sign in to Sales CRM` |
| message | `Use your company account.` | `""` | `Use your company account.` |
| accent | `#0b5cad` | `#c2410c` | `#c2410c` |
| logo | blue ACME logo | orange logo | crm's logo |

"Inherit" and "follow the default" in this document both mean: the client's column is empty.

The same row also holds the **sign-in policy** (`require_mfa`, `allow_signup`, the passkey uses, …) and,
on the default's row only, the column `overridable`: a space-separated list of the policy fields that
clients may override, e.g. `require_mfa allow_signup`. A policy field **not** in that list is **locked**:
`directory.EffectivePolicy` ignores a client's value for it, and `UpdatePolicy` refuses to set one (409
`locked`). An empty list means *no* policy field is overridable, which is also the built-in state of a
fresh installation.

### The panel today

`frontend/projects/admin/src/app/theme-editor.ts` draws both the default's Theming panel (Settings ›
Theming) and a client's (the client's Theming tab). The owner's screenshot of `dev-rp`, editing:

```
Theming                                                            [✓ Save] [Cancel]
How the sign-in pages look for dev-rp. A field not switched to Own follows the default theme.
TEXTS AND ACCENT
Wordmark   (○ ) Own   [ ACME                                  ]  (Default)
Heading    (○ ) Own   [ Sign in to ACME                       ]  (Default)
Message    (○ ) Own   [ Use your company account.             ]  (Default)
Accent     (○ ) Own   [ ■ #216963                             ]  (Default)
IMAGES
Uploading or removing an image saves it at once.
Logo                  [ (thumbnail)                           ]  (Default)  [Upload] [Remove]
```

Images are written by `PUT /api/clients/{id}/theme/logo` (the body is the image) and
`DELETE /api/clients/{id}/theme/logo` the moment a file is picked or Remove is confirmed; the texts and
accent by one `PATCH /api/clients/{id}/theme` on Save.

The Sign-in panel (`policy-editor.ts`) is the model the owner points at: one header row whose last cell
reads "Clients may override", a column of toggles under it, disabled outside editing and enabled
during it, and on a client a lock icon where the default does not let clients override the row.

## Goals / Non-Goals

**Goals:**

- One control per field on a client's panel: an input that is empty when following the default, plus a
  reset button when it is not.
- Per-field "Clients may override" for the six theming fields on the default, enforced by the server.
- Images changed only through Edit/Save; the image rows aligned with the text rows.
- No behaviour change for existing installations or settings files.

**Non-Goals:**

- No change to how the default itself falls back to the built-in look (it has no "reset" button, see
  Decision 8).
- No warning on the default listing clients that keep a value about to be locked (rejected in Decision
  3).
- No atomic multi-image save (Decision 5).

## Decisions

### Decision 1: A new column `theme_locked`, holding the fields clients may *not* override

The task suggested that the existing `overridable` list might simply admit the theming field names, so
that no migration would be needed. It cannot, because of what an **absent** name means in that list:

- In `overridable`, absence means **locked**. An empty list, which is what every installation without a
  policy override stores (or reads, when the default has no row at all), locks every policy field.
- For theming, today's behaviour, which must not change, is that **every** field is overridable. Under
  the shared list that would require every stored default row to *list* the six theming names.

Trying anyway, three things break:

1. Every existing database: a stored `overridable = 'require_mfa'` would suddenly lock all six theming
   fields. A data migration could append `wordmark heading message accent logo background` to every
   stored default row, but:
2. A fresh installation, or one whose default row was deleted because it became empty (`saveSettings`
   deletes an all-empty row), has *no* row; the read gives `""`, which would lock all theming fields.
   Fixing that needs a special case "no row means theming overridable, policy not", i.e. two meanings
   for one list.
3. Settings files are outside our reach: `default.overridable: [require_mfa]` in an operator's file
   (`docs/admin/preconfigured-settings.md` shows exactly this) would start locking the whole theme.

So the theming list gets its own column, and it is stored **negatively**: `theme_locked` lists the
theming fields clients may **not** override, space-separated in the canonical order `wordmark heading
message accent logo background`. Its zero value `''` is today's behaviour; a missing row reads as `''`;
no data migration; `Settings.IsZero` keeps working unchanged once the field is part of `Theme`.

Worked example. The administrator switches off "Clients may override" for logo and background:

| | stored `theme_locked` | API `overridable` |
|---|---|---|
| before | `''` | `["wordmark","heading","message","accent","logo","background"]` |
| after | `'logo background'` | `["wordmark","heading","message","accent"]` |

Migration `00022_theme_locked.sql`, same shape as `00015_sign_in_policy.sql`:

```sql
-- sqlite, postgres
ALTER TABLE settings ADD COLUMN theme_locked TEXT NOT NULL DEFAULT '';
-- mysql (MariaDB commits DDL at once; IF NOT EXISTS makes a rerun after a failure pass)
ALTER TABLE settings ADD COLUMN IF NOT EXISTS theme_locked VARCHAR(80) NOT NULL DEFAULT '';
```

80 characters: the six names with their spaces are 44.

In Go the field is `Theme.Locked string \`gorm:"column:theme_locked"\`` with the comment "the default's
only", and `theme_locked` joins `settingsCols`. Putting it into `Theme` (rather than `Policy`, or beside
both on `Settings`) keeps "everything a theme write touches" in one struct; `Theme.IsZero()` then counts
a default that holds only locks as a stored theme, which is correct (its `updated_at` is shown). A
client's row never holds it, so the checks `own.Theme.IsZero()` (stylesheet 404, the stylesheet key in
`merge`) are unaffected.

**Rejected:**

- *Reuse `overridable` with theming names* — above.
- *Reuse `overridable` with negated theming tokens* (`!logo`) — one column, two grammars; every reader of
  the list (`OverridableList`, the audit list rendering, the settings-file parser) would need to learn
  them.
- *A positive column `theme_overridable` with an SQL default of all six names* — the Go zero value and a
  missing row would still mean "none", so the default row's absence would need a special case, and a
  row holding only the full list would have to count as empty for `IsZero`.
- *A positive, nullable column `theme_overridable`, `NULL` meaning "all six"* (the review's
  alternative, since the policy's own fields already use `NULL` for "not set"). It stores what the API
  and the switches say, so the two complements in `admin_theme.go` and the settings parser would go.
  But it has three states where two suffice: `NULL` (all), `''` (none) and a list. Switching every
  toggle back on sends the full list, which would have to be canonicalised back to `NULL`, or the default
  row would hold `'wordmark heading message accent logo background'` forever and `Settings.IsZero` would
  never let it go: the same special case as the SQL-default variant above, only moved into Go. And the
  Go field becomes a `*string` beside seven plain strings in `Theme`. The negative list has one zero
  value that means "today's behaviour" in the database, in Go and in a missing row; the price is one set
  difference in two places, both pure functions with tests.
- *Six boolean columns* — six columns, six migration lines per dialect, six struct fields, for what is a
  set of names everywhere else.

Like every migration of this repository, `00022` has only a `-- +goose Up` part: the migrations are
forward-only (none of `00001`–`00021` has a `Down`), and a rollback is a restore from backup
(`docs/admin/operations.md`).

### Decision 2: The API speaks positively: `overridable` on the default, `locked` and `default` on a client

The storage is negative for the reason above; the API and the UI are positive, because the switches read
"Clients may override" and the policy API already says `overridable`. The translation is one set
difference in `admin_theme.go`.

`GET /api/theme` (the default) gains:

```json
{ "wordmark": "ACME", "heading": "Sign in to ACME", "message": "Use your company account.",
  "accent": "#0b5cad", "logo": {"url": "/theme/default/logo?v=…", "content_type": "image/png"},
  "background": null, "updated_at": "…",
  "overridable": ["wordmark", "heading", "message", "accent"],
  "configured": {} }
```

`PATCH /api/theme` accepts `"overridable": [...]`, replacing the list; a name that is not a theming field
is 422 naming `overridable`; `null` is 400 (`[]` is the one spelling of "none", as for the policy);
`overridable` on a client's `PATCH` is 400. Order and duplicates are normalised, as for the policy.

`GET /api/clients/{id}/theme` gains `locked` (the theming fields this client may not override, the
complement of the default's `overridable`, as the policy answer has `locked`) and `default` (the default
theme's six values as `GET /api/theme` gives them, configured values laid over):

```json
{ "wordmark": "", "heading": "Sign in to Sales CRM", "message": "", "accent": "#c2410c",
  "logo": {"url": "/theme/0193…/logo?v=…", "content_type": "image/png"}, "background": null,
  "updated_at": "…", "configured": {},
  "locked": ["logo", "background"],
  "default": { "wordmark": "ACME", "heading": "Sign in to ACME", "message": "Use your company account.",
               "accent": "#0b5cad", "logo": {"url": "/theme/default/logo?v=…", "content_type": "image/png"},
               "background": null } }
```

Why `default` in the client's answer: the placeholders *are* the default's values, so the client panel
cannot draw a single row without them. Today the editor fetches `GET /api/theme` beside the client's
answer, and that route requires `read` on the root folder (`settingsTarget` → `targetOf(RootID)` answers
404 otherwise). A delegated administrator, say carol with `write` on `crm` but nothing on the root
folder, therefore gets a load error on crm's Theming tab today. Carrying the default's values in the
client's answer fixes that with no new route and leaks nothing: the default theme is public on every
sign-in page and at `/theme/default.css`. It mirrors the policy, whose client answer carries `default`
for the same reason. The editor then loads one answer for a client instead of two.

### Decision 3: A locked client value is refused on write, kept if it was there before, and ignored when rendering

This mirrors the sign-in policy exactly (admin-api "Sign-in policy administration"; sign-in-policy
design Decisions 10 and 13), so an administrator learns one rule for both panels.

**Write.** With `logo` locked:

| Request on crm | Answer | Why |
|---|---|---|
| `PATCH {"heading": "CRM"}` | 200 | heading is overridable |
| `PATCH {"accent": "#c2410c"}` with `accent` locked and crm's current accent `""` | 409 `locked`, field `accent`, nothing stored | setting a locked field |
| `PATCH {"accent": "#c2410c"}` with `accent` locked and crm's current accent `#c2410c` | 200, no event | same value: nothing changes |
| `PATCH {"accent": ""}` with `accent` locked | 200 | emptying is always allowed: it is the "clear" |
| `PUT /api/clients/{crm}/theme/logo` | 409 `locked`, field `logo`, body not read | setting a locked image |
| `DELETE /api/clients/{crm}/theme/logo` | 200 | removing is the "clear" |

The `PUT` order becomes: permission, configured, **locked**, declared type, size, decoding, store. The
lock check reads the default's row without a row lock, inside the write's transaction, as `UpdatePolicy`
does: a default that locks the field a millisecond later is not a race worth a tree lock, because
rendering (below) is the enforcement and the write check is a courtesy that gives a clear error.
`directory.LockedError` and its 409 `locked` mapping in `web/admin.go` are reused as they are.

The handler's check before reading the body and the store's check inside `UpdateTheme` /
`SetThemeImage` read the same thing: the default's row **with the configuration laid over** (a
`theme_overridable` from the settings file locks as a stored one does), which is what `merge` sees
through `PageSettings`. The handler's check exists only so that a locked upload is refused without
reading 2 MiB; `SetThemeImage` checks again in its transaction, so a store call from anywhere else
cannot bypass the lock.

**Existing values when the default locks later.** The default's write never touches client rows:
locking `logo` while crm has its orange logo leaves crm's logo stored. It is **kept but not applied**:
`merge` takes crm's logo only where `logo` is overridable, so crm's sign-in page shows the default's blue
logo. Unlocking again brings crm's orange logo back without anyone re-uploading it. This is what the
policy does and what `docs/admin/preconfigured-settings.md` already promises for policy fields ("A
client's own value of a locked field is kept but ignored").

`/theme/{crm}/logo` still serves crm's stored logo (the Theme files requirement serves "the images stored
for that theme"); no page links it while it is locked, and the image is no secret. `/theme/{crm}.css` is
still served while crm has any stored theme field; its content is the merge, so a locked accent yields
the default's accent in it.

The client panel shows a kept value under its row, like the Sign-in panel's kept line:
*"crm's own logo has no effect"* (for a text: *"crm's own heading “Sign in to Sales CRM” has no effect"*),
with **Clear** to a caller with `write`, unless the value is configured (then the configuration lock pill
instead). Unlike the policy, whose Clear writes at once, theming's Clear is part of the edit: it is
offered while editing and sends `""` (or the image's `DELETE`) on Save. Reason: after this change
*every* theming write goes through Save (Decision 5); one exception would be the odd one out.

**Configured values under a lock.** A client value from the settings file (`clients.crm.heading`) under a
lock *stored* by an administrator is ignored when rendering, like a stored one, and shown as kept with
the configuration pill. Under a lock that the settings file itself sets (`default.theme_overridable`),
the file contradicts itself and the start is refused (Decision 4), as for the policy.

**Rejected:**

- *Accept and ignore* a locked write (200, stored, not applied). Silent: the administrator sees "Saved"
  and the page does not change. The policy chose 409; theming follows.
- *Clear client values when the default locks a field.* Destroys data the administrator may want back,
  turns one default write into a write over many client rows (and many audit events), and diverges from
  the policy.
- *Warn on the default which clients keep a value of a field being locked.* Needs a query over all
  client rows and a list UI for one switch; the client's own panel already says so where it matters.

### Decision 4: Settings file `theme_overridable`, variable `IDP_SETTING_THEME_OVERRIDABLE`

The settings file (`IDP_SETTINGS_FILE`) is one flat namespace of keys per scope, shared by theme and
policy, so the theming list cannot also be called `overridable`. It is `theme_overridable`, a list of
theming field names, default scope only:

```yaml
default:
  wordmark: ACME
  logo: /config/acme-logo.png
  overridable: [require_passkey]                       # policy fields, as today
  theme_overridable: [wordmark, heading, message]      # accent, logo and background are fixed
clients:
  crm:
    heading: Sign in to Sales CRM                      # allowed: heading is in theme_overridable
```

- Positive, as `overridable` is and as the switches are; `[]` locks every theming field. The parser
  turns the list into the stored, negative form (`theme_locked = 'accent logo background'`) at start, so
  the overlay (`ConfiguredScope.apply`) lays it over the stored value like any other field.
- `IDP_SETTING_THEME_OVERRIDABLE=wordmark, heading, message` sets it, comma-separated like
  `IDP_SETTING_OVERRIDABLE`, an empty item refused. As with that variable, an empty value configures
  nothing, so the variable cannot express "none"; the file can (`theme_overridable: []`). This limitation
  is already documented for `IDP_SETTING_OVERRIDABLE`, and the docs get the same sentence.
- Refused at start, naming the key: `theme_overridable` under a client ("only the default has overridable
  fields"); a name that is not a theming field (a policy name gets "require_mfa is a policy field; list it
  in overridable"); a client theming field the configured `theme_overridable` does not list
  (`clients.crm.logo` with `theme_overridable: [heading]`: "the default does not let clients override
  logo"), extending `checkClientLocks`.
- `overridable` naming a theming field stays refused; the message changes from "theming fields are
  always overridable" to "wordmark is a theming field; list it in theme_overridable".
- A configured `theme_overridable` fixes the whole "Clients may override" column of the default's Theming
  panel (lock pill in its header), and a `PATCH` giving another list is 409 naming `overridable`, exactly
  as a configured policy `overridable`.

The configured map of the theme answer is keyed by the answer's field names, so `theme_overridable`'s
source is reported under `overridable` (`"configured": {"overridable": "IDP_SETTINGS_FILE"}`). There is
precedent for a configuration key differing from its API name: `signup_folder` is `signup_folder_id` in
the API.

Inside the binary the two lists must not share a key. `ConfiguredScope.Source` is one map per scope,
keyed by API field name, and `Source["overridable"]` already belongs to the policy: `h.configured(id,
policyFields)` reports it in the policy answer and `policyConfigured` checks it. So the theming list's
key in `Source` (and in `ConfiguredFields`, and in the start's log line) is `theme_overridable`, and only
`themeOf` renames it to `overridable` for the theme answer. Example with the YAML above:

| Where | Key | Value |
|---|---|---|
| `Default.Source` | `overridable` | `IDP_SETTINGS_FILE` (the policy list) |
| `Default.Source` | `theme_overridable` | `IDP_SETTINGS_FILE` (the theming list) |
| `GET /api/policy` → `configured` | `overridable` | `IDP_SETTINGS_FILE` |
| `GET /api/theme` → `configured` | `overridable` | `IDP_SETTINGS_FILE` |

The variable's refusal of an empty item says "must be theme field names separated by commas, without an
empty item", the policy variable's wording with the other kind of name.

**Rejected:** extending `overridable` to theming names with "theming fields not named stay overridable
unless at least one theming field is named" — a list whose meaning depends on which names it contains.

### Decision 5: Images are staged in the browser and sent on Save, through the existing endpoints

"Apply on Save" needs a decision about the API shape. Three candidates:

| | Requests per Save | Atomic | Backend change | Audit events per Save |
|---|---|---|---|---|
| **A. Stage in the browser, call `PUT`/`DELETE` then `PATCH` on Save** (chosen) | up to 3 | no | none | up to 3 |
| B. One multipart `PATCH` carrying texts and images | 1 | yes | new body format, larger body limit, second decoder path | 1 |
| C. Upload to a server-side staging area, commit on Save | 2–4 | yes | new table or blob store, expiry, cleanup | 1 |

**A** is the compact one: the endpoints, their permission-before-reading order, the 2 MiB limit and the
one-image-at-a-time normaliser stay exactly as specified; only the admin app changes when it calls them.

The editor, during an edit:

1. Picking a file checks what the browser can know (type PNG/JPEG/WebP, size ≤ 2 MiB) and shows a
   refusal at the image at once, the draft unchanged (today a 3 MiB file is only refused by the
   server's 413; with uploads deferred to Save, finding out at Save would be later than today); the
   pixel limits and decoding stay the server's. Otherwise it keeps the `File` in the draft and shows it through
   `URL.createObjectURL` in the thumbnail and the preview (the app's CSP already allows `blob:` images).
   Removing (default) or reset (client) marks the image as to be removed.
2. **Save** sends, in this order, stopping at the first refusal:
   1. each staged image: `PUT …/logo`, then `PUT …/background` (or `DELETE` for a removal);
   2. the `PATCH` with the texts, the accent and, on the default, `overridable`, if any of them differ.

   Images first because they are what the server is most likely to refuse (decoding, the pixel limit),
   and a refused first request then leaves *nothing* half saved for the common case of one image plus
   text changes.
3. The whole plan (which images to put or delete, and the `PATCH` body) is computed from the draft
   against `loaded` **once, before the first request**. After a successful image request, `loaded` takes
   only the images, `updated_at` and `configured` from the answer, exactly as `writeImage` does today;
   after the `PATCH`, the whole answer. Reason, with two administrators: ana edits crm's logo and leaves
   the heading alone; meanwhile ben saves crm's heading `CRM`. Ana's `PUT …/logo` answers with ben's
   heading. If `loaded` took the whole answer and the `PATCH` body were computed only now, ana's
   untouched draft heading (the old value) would differ from `loaded` and be sent, silently undoing
   ben's change. With the plan fixed up front, ana's `PATCH` (if any) carries only what ana changed.
4. If a request is refused, or fails (network, 5xx), the editor stops there, stays in editing with the
   rest of the draft, shows the refusal at its field (a failure as the section's error), and the parts
   already saved are shown as saved and leave the draft (the notice says which: "Saved crm's logo; the
   background was refused."). If all succeed: leave editing, one notice "Saved the theme of crm."
5. **Cancel** drops the draft, staged files included (their object URLs revoked). After a save that
   stopped halfway, Cancel discards only what is still in the draft: what was stored stays stored, as
   the panel already shows it. Leaving for another client (or another tab) does the same; a save
   sequence in flight sends no further request, and answers arriving for the theme left behind are
   dropped (the editor's existing `id !== this.id()` guard).

The removal no longer asks "Remove the logo?": nothing happens before Save, and Cancel undoes it.

**Rejected:** B — one more body format on a route that has JSON today, the request limit for `PATCH`
raised from JSON size to two images, a second code path running the `PUT` rules (configured, locked,
type, size, decode) per part, all for an atomicity the owner did not ask for. C — a new table or blob
store with expiry for a two-image form. Both remain possible later if partial saves turn out to matter.

### Decision 6: Audit entries

No new event. The existing `theme.update` (one per write, targeting the root folder for the default and
the client for a client's) records:

- the `overridable` list's change on the default as old and new **positive** lists, like
  `policy.update` records `overridable`:
  `{"theme": "default", "changes": {"overridable": [["wordmark","heading","message","accent","logo","background"], ["wordmark","heading","message","accent"]]}}`;
- texts, accent and images as today.

A Save with a new logo and a new heading records two `theme.update` events (one per request, Decision 5);
the audit list shows them as two rows a moment apart. A refused locked write records nothing (nothing
changed). The audit list's existing rendering of list values ("one side of a change: a list of plain
values") renders the new list without changes.

### Decision 7: The client panel: one input per field, a reset/lock column

Edit mode, crm with the default above and `logo` locked:

```
Theming                                                            [✓ Save] [Cancel]
How the sign-in pages look for crm. Empty fields follow the default theme.
Wordmark    [ ACME                                         ]             ← placeholder, muted
Heading     [ Sign in to Sales CRM                         ]  (↺)        ← own value, reset offered
Message     [ Use your company account.                    ]
            [                                              ]
Accent      [▣] [ #c2410c                                  ]  (↺)
Logo        [ (blue ACME logo, muted)                      ]  🔒          ← locked: default's, disabled
            crm's own logo has no effect   [Clear]
Background  [ None                               [Upload]  ]
```

- **Empty = follows.** The input's value is the client's own value (`""` when following); its
  `placeholder` is what applies instead: the default's value, else the built-in one (`PicoIDP`,
  `Sign in`, `#0b5cad`; the built-in message is empty, so the message's placeholder is then "No message").
  The textarea's placeholder keeps the default message's line breaks.
- **Accent.** Following: the swatch button shows the default's colour at reduced opacity inside a dashed
  outline, the hex input is empty with the default's hex as placeholder. Picking a preset or typing a hex
  makes it own; the swatch is then solid.
- **Reset column.** A fixed, icon-wide column right of every field, so nothing shifts: the reset button
  (↺ icon, `aria-label` "Use the default heading", `title` "Use the default") on a field with an own value
  while editing; the lock icon on a locked field (`title` "The default theme does not let clients change
  the logo"); otherwise empty. Reset sets the draft field to `""` (an image: marks the own image for
  removal; the box then shows the default's image muted).
- **An own value equal to the default's stays own.** If an administrator types `ACME` into crm's
  wordmark while the default's is `ACME`, crm stores `ACME` and no longer follows a later change of the
  default. That is what typing means; the placeholder makes visible that the field was empty before.
- **Locked field:** the input disabled and empty (the placeholder shows the default's value), the lock in
  the reset column; a kept own value as the kept line below (Decision 3). The input is *not* bound to
  the draft: the draft keeps the kept value as loaded, so a save of another field does not send `""` for
  the locked one and quietly delete the kept value. Only the kept line's Clear changes it. (Bound
  naïvely, the empty-looking input would be read as "follow the default" and the save would send
  `{"heading": ""}`; the server would accept it, since emptying a locked field is allowed.)
- **Locked and configured** (a `clients.crm.heading` in the settings file under a lock an administrator
  stored on the default): the lock wins, as in rendering. The row looks like any locked row; the kept
  line names the configured value and carries the configuration pill instead of Clear.
- **Client images.** The box holds Upload (while editing) and no Remove: removing a client's own image
  *is* following the default's, which is the reset button's job. On the default, where there is nothing
  to follow, the box holds Upload and Remove.
- **Configured field:** the lock pill "Set by the settings file" / "Set by configuration
  (IDP_SETTING_…)" under the label, as the Sign-in panel shows it; the input disabled showing the
  configured value; no reset.
- **Read mode** (not editing, or a caller without `write`): the same inputs with `readonly`, same
  placeholders, the lock icons; the reset buttons and Upload are not shown, their column stays reserved.
  `readonly` rather than `disabled` keeps own text in full contrast and placeholders muted, so the two
  stay distinguishable, and the values stay selectable. This departs from the owner's word ("Read mode
  shows the same layout disabled") on purpose, keeping its point (nothing shifts): a `disabled` input
  greys its value to roughly the placeholder's colour, so in read mode an own heading and a followed one
  would look the same, which is the very distinction this change is about. The swatch button, the
  toggles and the locked rows are `disabled` as on the Sign-in panel.
- The configured-source and "Default" / "Built-in" chips of today's right column go away; the
  placeholder carries "where from".

**Rejected:** the reset button *inside* the input (like a search field's ×) — it overlaps long values, and
the textarea and the accent's swatch+hex pair would each need their own placement; one column right of
the field holds reset and lock in one place for all six rows.

### Decision 8: The default panel: the Sign-in panel's override column, images inside the value column

```
Theming                                                                    [Edit]
How the sign-in pages look for everyone. Empty fields use the built-in look.
                                                                  Clients may override
Wordmark    [ ACME                                         ]      (●)
Heading     [ Sign in to ACME                              ]      (●)
Message     [ Use your company account.                    ]      (●)
Accent      [▣] [ #0b5cad                                  ]      (●)
Logo        [ (blue ACME logo)            [Upload] [Remove] ]      ( )
Background  [ None                                [Upload] ]      ( )
```

- One header row, the last cell "Clients may override" (with the configuration lock pill when
  `theme_overridable` is configured), the same `idp-toggle` per row, `readonly` outside editing, as
  `policy-editor.ts`'s `#ovrCell`. A row grid with the columns *label | value | override*, the value
  column shared by texts and images.
- Image rows: the thumbnail box spans exactly the value column; Upload and Remove sit inside the box at
  its right end, only while editing. The old fourth column (`.act`) and the hint "Uploading or removing an
  image saves it at once." go away.
- Empty default fields show the built-in value as placeholder, the logo box "Built-in logo", the
  background box "None".
- **No reset button on the default.** To return a text to the built-in value, empty it; an image has
  Remove. The right column is taken by the override toggle; a second icon column for a rarely used
  action would widen every row. (Rejected: a reset to built-in, for symmetry with the client.)
- The section offers no Edit only when every text, every image and `overridable` are configured.

### Decision 9: The preview and `applied()` honour the locks and the staged images

`login-theme.ts`'s `applied(def, own)` gains the locked list: a locked field takes the default's value
even where `own` sets one, so the preview shows what crm's sign-in page will show (blue ACME logo in the
example above, not the kept orange one). On the default panel, switching a field's override off changes
nothing in the default's own preview. A staged image (Decision 5) is drawn from its object URL in the
preview as in the thumbnail.

## Risks / Trade-offs

- **Partial save** (Decision 5): a Save of a logo, a background and a heading may store the logo and then
  stop at a refused background. Mitigated by images going first, the browser's type and size checks, the
  editor staying in editing with what is left and saying what was saved. If this proves annoying, B is a
  self-contained follow-up.
- **Up to three audit rows per Save** instead of one. They are adjacent and each names what changed.
- **Placeholder contrast.** Muted placeholder text is lighter than body text; that is the point, but it
  must still reach 4.5:1 (the kit's `--color-text-muted` is used, not the browser default placeholder
  grey).
- **An empty-looking input means "inherit", not "empty".** For the message, where both default and
  built-in are empty, the placeholder "No message" says so.
- **Locks without client cleanup** (Decision 3): a kept value reappears when a field is unlocked. This is
  intended and documented, but may surprise; the client panel's kept line makes it visible beforehand.

## Implementation notes

- **Group headings.** The panels no longer carry the "Texts and accent" and "Images" headings: the
  sketches of Decisions 7 and 8 show one run of six rows under one header row, and a heading with its
  rule between the accent and the logo would break the "Clients may override" column the owner asked
  to see aligned over all six rows. The "Preview" heading stays.
- **`theme-preview.ts` unchanged.** The preview already draws an `AppliedTheme`; the editor hands it
  the locked merge from `applied(def, own, locked)` and a staged image as a `ThemeImage` whose `url` is
  the object URL, so Decision 9 needed no change in that file.
- **A locked image `PUT` is refused even when it repeats the stored image.** `SetThemeImage` checks the
  lock before its "same digest, nothing to do" shortcut, so that it answers as the handler's check
  before the body does (409 whatever the body), which is what the spec's "a `PUT` of such an image
  SHALL be refused" says.
