## Why

The admin app's page head was moved into the shared `kit-page-head` (change `page-head-pager-shared`), but the admin
pages were not updated to put their parts into its rows. The owner's review of the live test site showed: the tabs
beside the title, the "New" button in the body, the pager under the "Children" heading, and a breadcrumb and headline
on the Users list that do not match the spec.

Two terms used below:

- **Row**: one horizontal band of the head, from the top the breadcrumb (`.kit-crumbs`), the headline (`.kit-page-heading`,
  the icon and the title, with the page's actions on its right in `.kit-ph-actions`), the subtitle (`.kit-page-sub`),
  and the tab bar (`.kit-tabs`). A row is kept, empty, when the page has nothing for it, so the content below keeps its
  place.
- **Minimum height**: the smallest height a row takes. A row grows only when its content needs the room. The head was
  first written with a fixed height; the owner corrected this, because a very long title must be able to push the
  content down without breaking the rows.

How the parts reach their rows: the shared head takes its parts by projection (the title row takes the headline and its
actions in its default slot, the crumbs, subtitle, tabs and notice by class). Each admin page now keeps its parts at
the top level of the head, with each condition inside its part, so every part keeps its row while the data loads.

## What changes

- The shared head has an actions slot in the headline row (`.kit-ph-actions`). The admin's "New" buttons and the
  object's actions menu go there.
- The four rows have a minimum height (`minmax(…, auto)` in `page.css`) instead of a fixed one.
- Users, Groups, Clients and Folders lists: the breadcrumb is the location ("Directory"), the headline the list's title
  with its icon, the count the subtitle.
- The Children list of a folder and the two approval lists: the heading and the pager share the list's toolbar, the
  pager last.

## Rejected

- Keeping the fixed height and shortening long titles: a title cannot always be shortened, and the owner asked for
  the rows not to break.
- Moving the folder's "New" menu into the headline: the spec's Directory browser requirement keeps it at the end of the
  Children list, so it stays there.
