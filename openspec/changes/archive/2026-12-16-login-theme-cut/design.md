# Design: login-theme-cut

This change follows the owner's decision in `docs/proposals/shared-ui/changes.html` (S3), which settled that the
theme keeps four fields. The proposal says what goes and why; this document says how each removal is made and
where a reviewer might ask a question.

## Decision 1: the kept fields and the rules they keep

A theme keeps `wordmark`, `accent`, `logo` and `background`. The background is still one unit: an image or a preset
(`background_preset`, one of `plain`, `aurora`, `gradient`, `dots`, `grid`, `spectrum`, `deep`), never both. Their
rules, locks and audit entries are unchanged, except that the lists of names drop the removed fields.

`ThemeFields` (`backend/internal/directory/theme.go`) becomes `wordmark, accent, logo, background`. That one list
drives the API's field names, the override lock, the configuration's `theme_overridable` names and the audit's
overridable list, so the four places stay in step without further edits.

## Decision 2: the top bar is the accent

Before this change the top bar had three styles (`follow`, `dark`, `accent`) and a logo plate. The owner's words:
"The top bar is always the normal look; its colour comes from the accent (the accent colour on the navbar applies to
all apps)." This design reads that as: one bar, filled with the accent, the built-in blue `#0b5cad` where no theme sets
one. Worked through in the page code:

- The sign-in bar (`layout.html`, `idp.css`) gets the rules the `bar-accent` class has today, without a class
  switch: `--color-topbar-bg` is the accent (`var(--accent, #0b5cad)`), its text is the accent's on-colour.
- The apps' bar (`frontend/projects/kit/src/top-bar.ts`) drops `barStyle` and its three classes and draws the same fill.
- The built-in mark stays near-black on that fill, as it is on the accent bar today.

Rejected: the bar takes the accent only when a theme sets an accent. The apps receive `brand.accent` already filled
with the built-in blue (the API contract says so), so they cannot tell "set" from "built-in"; telling them apart would
need a new field, which the cut is meant to avoid.

Flagged for the owner: a default installation's bar changes from white to blue. This is the visible decision of the
change and the one most worth a second look.

## Decision 3: what the database keeps, migration 00018

The migration is `00018_theme_cut` in each dialect. It does three things in this order, because each step reads the
one before:

1. **Rewrite `theme_locked`**: drop the removed names from the space-separated list. Each removed name is taken out
   with a padded `REPLACE` (the list is wrapped in single spaces first, so every name is matched with its separators),
   then `TRIM`. Example, the default's list before: `heading message font corners shadow topbar logo_plate`, after: `` (empty).
   A list that also held `wordmark` keeps `wordmark`.
2. **Drop the seven columns**: `heading`, `message`, `font`, `corners`, `shadow`, `topbar`, `logo_plate`. sqlite uses
   plain `DROP COLUMN` (as `00016_client_lifetimes`); PostgreSQL and MariaDB use `DROP COLUMN IF EXISTS`.
3. **Delete rows that are zero**: a row whose theme columns are all empty (`wordmark`, `accent`, `background_preset`,
   `logo_type`, `logo_digest`, `background_type`, `background_digest`, `theme_locked`) and whose policy columns are all
   NULL. This is the rule `saveSettings` applies on every write (`Settings.IsZero`): a zero row is not kept.

Why the delete is in the migration and not left to the next write: without it, a stored row with nothing in it would be
read as an existing scope with no fields, which the read path handles, but it would survive in the table and in every
backup and would contradict the write rule.

The dialect-specific lines are only: `||` concatenation (sqlite, PostgreSQL) against `CONCAT` (MariaDB), and the
`IF EXISTS` clauses. Everything else is the same text, so a reviewer can compare the three files line by line.

No `-- +goose Down` section: the existing migrations have none, and the removed data is not recoverable by a down step.

## Decision 4: the removed configuration keys are refused

`settingFields` (`backend/internal/config/settings.go`) loses the seven keys. A settings file or variable that still
names one is an unknown setting, and the binary refuses to start, as it does for any unknown key. A `theme_overridable`
list naming one is an unknown theme field. Rejected: accepting them and ignoring them (see the proposal).

The configuration's value kinds lose `kFont` (its only user was `font`). `kText` keeps `wordmark` alone and `kLook`
keeps `background_preset` alone.

## Decision 5: the sign-in pages draw no heading row

`login.html` and `resume.html` each had `<h1>{{text .Theme.Heading}}</h1>`; `login.html` also had the message under it.
Both go. The top bar already draws the wordmark, the logo or the built-in lockup, so the page's identity stays visible.
The `<h1>` of the enrolment and other pages, whose heading says what the page is for, stays.

Consequence for accessibility: the sign-in page has no `h1` now. The owner's instruction says the heading row goes; the
top bar's name is the page's only identity, and the page title still ends in the wordmark. A reviewer may ask whether an
`h1` with the built-in name should replace it. This change does not add one, to keep the cut as the owner asked.

The catalog key `login.heading` (`backend/internal/i18n/keys.go` and `i18n/*/server.json`) was the built-in heading.
Nothing uses it after this change, so it is removed in all languages and the generator is run once.

## Decision 6: corners, shadow and font are constants

`lookClasses` produced `corners-*` and `shadow-*` body classes. They go, and the matching `idp.css` rules go with them.
The built-in values were `corners-medium` (the tokens' own radii) and `shadow-soft` (the token's own shadow), so the
page's look does not change for an installation that set nothing. The rule `body.backdrop:not(.shadow-none)` loses its
`:not` part, because every backdrop page now has the soft shadow.

The theme's `--font` line (the Noto Sans head) and `fontPreload` for it go; the page preloads Roboto Condensed's latin
slice always. The Noto Sans files stay (see the proposal's "Not in this change").

## Decision 7: the edits to the shared CSS

None. The top bar and the corners rules live in `backend/internal/web/static/idp.css`, which the sign-in pages use
today. `shared-ui/styles/` is unchanged, so `frontend/scripts/sync-shared-css.mjs --check` stays green without a re-sync.
If a removed rule turns out to live in the shared styles, the sync script is re-run and the copy refreshed.

## Measured effect

- Queries: none added. The brand and the page's theme are read by the calls that already read them.
- Templates: fewer elements (no heading row, no message, no plate attribute).
- Stylesheet: a few rules fewer.
- Rows: the seed and any installation with a theme that set only removed fields lose those rows (and the migration
  deletes them).

## Rejected (summary)

- Keeping the removed fields as hidden values.
- Different migrations per dialect.
- Keeping an empty theme row.
- Top bar style as three choices, or a free bar colour.
- Keeping the logo plate as a choice.
- Accepting removed configuration keys and ignoring them.
- Moving the removed texts into the wordmark.
