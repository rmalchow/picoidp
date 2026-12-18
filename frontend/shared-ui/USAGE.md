# Shared UI: usage

How an app uses the shared kit for the pager, the bars of a card and the card body. The kit has no logic for
these; the card's template states the case, and the classes lay it out. Each rule below is the one the
`bar-slots-and-pager` change records; the spec is `openspec/specs/shared-ui/spec.md`.

## 1. The pager

1. The pager is `<kit-pager [paging]="paging" />`, the `Pager` component from the kit's Angular entry point. It draws
   the page-size select, the previous and next buttons and the total, and reads its words from a provider. It takes
   no other input.
2. **Provide the words once, in the app configuration.** The kit cannot translate: its words belong to the app.
   The app provides the `KIT_PAGER_TEXTS` token with a function that returns the four words. The function is called
   when the pager draws, so a language change applies on the next render without re-providing.

   ```ts
   import { KIT_PAGER_TEXTS } from '@shared-ui';
   import { kt } from './messages';

   providers: [
     { provide: KIT_PAGER_TEXTS, useValue: () => ({
       label: kt('pager.label'),   // the label of the page controls
       size: kt('pager.size'),     // the label of the page-size select
       prev: kt('pager.prev'),     // the previous-page button
       next: kt('pager.next'),     // the next-page button
     }) },
   ]
   ```

   The kit's own translations carry the four words under the keys `pager.label`, `pager.size`, `pager.prev` and
   `pager.next`. An app takes them from its own translation function, as the example does.
3. **A missing provider throws.** Injection resolves at run time, so the build cannot catch it. A pager rendered
   without the token throws at its first render, with an error that names `KIT_PAGER_TEXTS`. It never shows empty
   labels.
4. The pager has no margin of its own. Its place is the end slot of a bar (section 2).

## 2. The bars of a card

A **bar** is a horizontal band across the top of a card. There are two kinds:

- the **title bar**, `<div class="kit-card-head">`: the band with the card's headline;
- the **toolbar row**, `<div class="kit-toolbar">`: the band under it, with the search field, the filters and the pager.

Each bar has two **slots**, and the markup says which slot holds what:

- the **start slot**, `<div class="kit-bar-start">`, on the left. It takes the rest of the line and wraps its own
  items. It holds a headline or the filters.
- the **end slot**, `<div class="kit-bar-end">`, on the right. It takes only the width its content needs and sits
  at the end of the line. It holds the pager or action buttons.

Rules:

1. Write the slots in the template. Nothing measures the children to decide the layout.
2. Leave out an empty slot. Do not write `kit-bar-start` with nothing in it.
3. When both slots do not fit on one line, the end slot moves to a line of its own, aligned to the end.
4. A headline in the start slot is an `<h2>` directly inside `kit-bar-start`. The rest of the title bar is the
   end slot.
5. Controls in a bar share one height (set by the kit): inputs, selects and buttons need no sizing of their own.

## 3. The cases

The card decides which bars it draws. The table is the rule; the examples show the markup for each row.

| The card has | Title bar: start / end | Toolbar row: start / end |
|---|---|---|
| a headline only | headline / (nothing) | none |
| a headline and action buttons | headline / actions | filters / pager, when present |
| a headline and a pager | headline / (nothing) | (nothing) / pager |
| filters and a pager, no headline, no actions | filters / pager | none |
| action buttons only, no headline | (nothing) / actions | filters / pager, when present |

The rule in one sentence: when a card has a headline or action buttons, the filters and the pager go into the
toolbar row; otherwise they share the title bar.

### Case A: a headline only

```html
<section class="kit-card">
  <div class="kit-card-head"><div class="kit-bar-start"><h2>Settings</h2></div></div>
  <div class="kit-card-body-padded">…</div>
</section>
```

### Case B: a headline and action buttons

The buttons go in the title bar's end slot. The filters and the pager, when present, go in the toolbar row.

```html
<section class="kit-card">
  <div class="kit-card-head">
    <div class="kit-bar-start"><h2>Members</h2></div>
    <div class="kit-bar-end"><button class="kit-btn primary">Add</button></div>
  </div>
  <div class="kit-toolbar">
    <div class="kit-bar-start"><div class="kit-search kit-search-field"><input type="search" /></div></div>
  </div>
  <div class="kit-card-body">…rows…</div>
</section>
```

### Case C: a headline and a pager

The headline stands alone in the title bar. The pager is the end slot of the toolbar row, with no start slot.

```html
<section class="kit-card">
  <div class="kit-card-head"><div class="kit-bar-start"><h2>Requests</h2></div></div>
  <div class="kit-toolbar">
    <div class="kit-bar-end"><kit-pager [paging]="requests" /></div>
  </div>
  <div class="kit-card-body">…rows…</div>
</section>
```

### Case D: filters and a pager, no headline, no actions

This is the case for a list that is the content of its page (see section 4). The search, the filters and the pager
share the title bar; there is no toolbar row.

```html
<section class="kit-card">
  <div class="kit-card-head">
    <div class="kit-bar-start"><div class="kit-search kit-search-field"><input type="search" /></div></div>
    <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
  </div>
  <div class="kit-card-body">…rows…</div>
</section>
```

### Case E: action buttons only, no headline

```html
<section class="kit-card">
  <div class="kit-card-head">
    <div class="kit-bar-end"><button class="kit-btn primary">Save</button></div>
  </div>
  <div class="kit-card-body-padded">…form…</div>
</section>
```

### Case F: a toolbar row with filters and a pager, under a headline

The toolbar row takes the filters in its start slot and the pager in its end slot. The page size and the pager stay
together at the end, and wrap to their own line when the card is narrow.

```html
<section class="kit-card">
  <div class="kit-card-head"><div class="kit-bar-start"><h2>Members</h2></div></div>
  <div class="kit-toolbar">
    <div class="kit-bar-start">
      <div class="kit-search kit-search-field"><input type="search" /></div>
      <kit-toggle [checked]="expiring()" (changed)="expiring.set($event)">Expiring only</kit-toggle>
    </div>
    <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
  </div>
  <div class="kit-card-body">…rows…</div>
</section>
```

## 4. The headline

1. A card has a headline unless the list is the content of the page and the headline would only repeat the page's
   title. Example: the Users page is titled "Users"; its list card would be headed "Users" again, so the card has
   no headline. Its search, filters and pager go into the title bar (Case D).
2. Any other card keeps its headline.
3. The headline decision comes first, because it chooses which row the filters and the pager use. The table in
   section 3 then follows from it.

## 5. The card body

Every card has one body wrapper after its bars. Notices (`kit-card-pad`) and empty states (`kit-empty`) sit inside
it, after the bars.

1. **`kit-card-body`: flush.** It has no inset of its own. A list card uses it, because each row carries its own
   side inset.
2. **`kit-card-body-padded`: the section inset.** It takes the section padding above and below and the side inset
   of the head. A card of forms, detail content, statistics or an empty state uses it.
3. A card does not carry padding classes of its own. The padding is always the wrapper's.
4. The card element has no inset. The `kit-card-vpadded` and `kit-card-hpadded` classes are gone.

```html
<!-- a list card: flush -->
<section class="kit-card">
  <div class="kit-card-head">…</div>
  <div class="kit-card-body"><ul class="kit-rows">…</ul></div>
</section>

<!-- a form card: padded -->
<section class="kit-card">
  <div class="kit-card-head">…</div>
  <div class="kit-card-body-padded"><form>…</form></div>
</section>

<!-- an empty card: padded, the empty state inside -->
<div class="kit-card kit-empty"><div class="kit-card-body-padded"><p>Nothing here yet.</p></div></div>
```

## 6. Checklist for a new card

1. Pick the case in section 3 from what the card has: a headline, action buttons, filters, a pager.
2. Write the bars with their slots (section 2). Leave out an empty slot.
3. Pick the body wrapper (section 5): flush for a list, padded for a form, statistics or an empty state.
4. Put the notices and the empty state inside the body wrapper, after the bars.
