# Card bars with two slots, and one generic pager

## What a "bar" is here

A **bar** is a horizontal band across the top of a card, in one of two places:

- the **title bar** (`kit-card-head`), the band with the card's headline, and
- the **toolbar row** (`kit-toolbar`), the band under it with the search field, the filters and the pager.

Each bar has two **slots**: a **start slot** on the left and an **end slot** on the right. A slot is a container, not a
rule about what goes in it. The start slot holds a headline or a set of filters; the end slot holds the pager or a set of
action buttons (Edit, Save, Add). The slots are the only layout a card needs to know about.

Worked example, the members panel of a group (no headline, a filter, a pager). Today the search field, the page size and
the pager are one flex row that wraps when the panel is narrow. In the screenshot the page size and the pager wrap to a
second line, and the divider after the "Expiring only" toggle is left dangling at the end of the first line with nothing
after it. After this change the same panel is one bar: start slot = the search field and the toggle, end slot = the
page size and the pager. When the panel is too narrow for both, the end slot moves to its own line, aligned to the end,
and the divider is not drawn between the slots any more.

## The cases

The card decides which bars it draws. The table is the rule; the usage document in `shared-ui/USAGE.md` repeats it.

| Card has | Title bar: start / end | Toolbar row: start / end |
|---|---|---|
| a headline only | headline / (nothing) | none |
| a headline and action buttons | headline / actions | filters / pager, when present |
| a headline and a pager | headline / (nothing) | (nothing) / pager |
| filters and a pager, no headline, no actions | filters / pager | none |
| action buttons only, no headline | (nothing) / actions | filters / pager, when present |

The rule in one sentence: when a card has a headline or action buttons, the filters and the pager go into the toolbar row;
otherwise they share the title bar.

**When a card has no headline.** A card may leave its headline out when the list is the content of the page and the headline
would only repeat the page's title. Example: the Users page is titled "Users"; its list card would be headed "Users" again,
so the card has no headline and its search, filters and pager go into the title bar, as in the "filters and a pager" row
of the table. Any other card keeps its headline. The headline decision comes first, because it chooses which row the filters
and the pager use; the table then follows from it, with no separate ordering of steps.

## Why the right slot takes only what it needs

The end slot holds short things: a page-size select and two arrow buttons, or two or three buttons. If it took half the
bar, the headline or the search field would be cut short for no reason. So the end slot is sized by its content, and
the start slot takes the rest of the line.

## What changes

- A new pair of slot classes, `kit-bar-start` and `kit-bar-end`, on the children of `kit-card-head` and `kit-toolbar`.
- The pager becomes the kit's own `kit-pager` everywhere. `idp-pager` is removed: it was a picoidp wrapper that only passed
  four translated labels (`pager.label`, `pager.size`, `pager.prev`, `pager.next`) into `kit-pager`. Its 11 call sites
  become `<kit-pager [paging]="…" />`.
- The pager's texts come from one provider per app, set once from the app's translations. The kit still names no
  product and carries no app text; the app supplies the words.
- The old class names for the same idea are retired: `kit-card-actions` (7 uses) and `kit-pager-host` (3 uses) become
  `kit-bar-end`.
- `shared-ui/USAGE.md` documents the classes, the pager, the cases and their arrangement, so a card author does not have
  to read the stylesheet.

## Rejected

- **Keep `idp-pager` and pass the labels as inputs.** Every call site repeats four translated strings. That is what
  made the toolbars drift apart in the first place.
- **Let the bar pick its layout from its children** (for example with `:has()` selectors that detect a headline).
  It would be correct for today's cases, but a card's layout would depend on what happens to be inside it, and nobody
  reading the markup could tell which row a pager lands in. Explicit slots keep the markup honest.
- **A CSS grid with named areas** for the two rows. It needs the same areas in every card and breaks as soon as a card
  has only one of the two rows. Flex slots with wrapping cover the same cases with less to keep in step.
- **Always showing the toolbar row,** even when empty. It leaves an empty band in cards that have nothing to put in it.

## Impact

- Shared UI: `angular/pager.ts` (labels from the provider), `styles/lists.css` and `styles/base.css` (slot rules),
  `USAGE.md` (new).
- Picoidp: `projects/idp-shared/src/pager.ts` removed; app configs of admin and profile provide the pager texts;
  call sites in admin (approvals, folder children, groups, audit, client editor, object list, members) and the reference
  page change.
- The reference page's screenshots may change where a bar's layout changes; they are re-recorded and compared.
- Specs: `shared-ui` (the page head and pager requirement, the new slot and usage requirements) and `admin-ui` (paged
  lists: the pager sits in the end slot of a bar).
