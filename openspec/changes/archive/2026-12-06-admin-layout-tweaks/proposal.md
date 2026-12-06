## Why

Owner hand-check of the admin app: the user page's Sign-in card mixed the picture in with the
credentials, and the Sign-in settings section did not line up.

## What Changes

- User page: the fields take two thirds and the picture (or the initials) the right third; "Remove
  picture" shows under it only in edit mode. The Sign-in card holds only credentials, as an evenly
  ruled list with each row's action at the right. `attr-form` gains an optional lead column for this.
- Settings, Sign-in: labels take the first third; the toggles sit in three equal columns from there;
  the table's first column is a third too, so its results start on the toggles' line. The "Gets in"
  header is hidden (kept for screen readers). The two notes under Second factor are dropped: the
  table already shows what the switches do, and the docs explain the mail weakness.

Layout only, no behaviour; the one spec delta removes the notes from the Sign-in policy requirement.
