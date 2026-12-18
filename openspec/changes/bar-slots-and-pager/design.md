# Design: slots, markup and the pager texts

## Decision 1: the markup says which bar holds what

The card's template states the case. A card with a headline and a pager writes two elements: a title bar holding the
headline and a toolbar row holding the pager in its end slot. Nothing measures the children to decide. Example:

    <div class="kit-card-head"><div class="kit-bar-start"><h2>Members</h2></div></div>
    <div class="kit-toolbar">
      <div class="kit-bar-start"></div>
      <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
    </div>

An empty start slot is written as an empty element only where the layout needs it to hold the end slot's position; the
usage document says when to leave it out (when the end slot is the only child, the end slot takes the margin itself).

## Decision 2: the pager's texts come from the app, once

Two pager components exist today, and the change is about how they relate.

- **`kit-pager`** (shared UI, `shared-ui/angular/pager.ts`) draws the page controls. It takes its four labels as inputs:
  `label`, `sizeLabel`, `prevLabel`, `nextLabel`. It has no translations of its own.
- **`idp-pager`** (picoidp, `projects/idp-shared/src/pager.ts`) wraps it. It fills those four inputs from `kt()`, which
  looks the words up in the kit's `kit.json` translations. This wrapper is the only place that resolves the wording today.
  It is not a registration API: nothing registers anything, it just calls the translator.

The change removes `idp-pager`. Its job moves into a provider that each app sets up once, so `kit-pager` takes no labels
and its call sites carry no wording. Two options were on the table for the provider's shape:

- Inputs on every pager: four labels per use. Rejected, see the proposal.
- An injection token, `KIT_PAGER_TEXTS`, that the app provides once. Each entry is a function, so a language change applies
  on the next render without the app re-providing it. The pager calls the functions when it draws its controls.

The provider is set up in `projects/idp-shared` (the picoidp side), where `kt()` already translates the kit's keys, and the
admin, profile and reference app configs provide it from there. Angular resolves injection at run time, so a missing
provider cannot fail the build: the pager throws at its first render, with an error naming `KIT_PAGER_TEXTS`, rather than
show no labels.

## Decision 3: sizes and wrapping

- End slot: `flex: 0 0 auto`. It is as wide as its content.
- Start slot: `flex: 1 1 16rem; min-width: 0`. It grows to fill, and its basis of 16rem is the width at which a search
  field stays usable. Because the basis is not zero, a crowded line wraps: the end slot, which cannot shrink, goes to the
  next line, and `margin-inline-start: auto` on it aligns it to the end.
- The bar keeps `flex-wrap: wrap`, and its gap stays as it is now (`--space-2` between lines, `--space-4` between
  items), so the stacked slots keep the spacing the bars already have.

Worked numbers for the members panel: a panel body 300 px wide, a start slot needing 16rem (256 px), an end slot needing
about 190 px (select plus two buttons). They do not fit on one line, so the end slot wraps and sits right-aligned under the
filter. At 600 px they fit: the start slot takes the 600 − 190 − padding remainder.

## Decision 4: dividers

Each bar keeps its own bottom divider, as the title bar and toolbar row do now. The divider inside the toolbar row that
separated the toggle from the pager is removed: the slots are the separation. A toggle that is the last item of the start
slot needs no divider after it.

## Rejected

- Container queries for the wrap point. Not needed for the cases we have, and they would make the wrap depend on the
  panel's own width rather than the bar's content. Revisit if a card needs a different arrangement at a given width.
- Renaming `kit-toolbar` and `kit-card-head` to something generic. The names are used in 25 and 33 places, and the bar
  pattern is already documented by them. Only the slot names are new.

## Migration

1. Add `kit-bar-start` and `kit-bar-end` to the shared styles, next to the existing rules; keep the old class names
   working in the same change so each call site can move on its own.
2. Replace `idp-pager` with `kit-pager` at its 11 call sites, and provide the pager texts in the admin and profile
   configs.
3. Move `kit-card-actions` and `kit-pager-host` to `kit-bar-end`, then delete the old selectors.
4. Write `USAGE.md`, then re-record the reference page's screenshots if its bars moved.

## Open: the body padding of a card

The card's body inset is not part of the bar change, but the bars rely on it: the title bar and toolbar row use the same
side inset as the content (`--space-5`), so their edges line up. The code has four ways to set the inset today.

- **No class.** Edge to edge. Lists and their rows use this: the rows run to the card's border. No list card carries
  `kit-card-vpadded` or `kit-card-hpadded`; those classes are on forms, the theme editor, stats, empty states and the policy
  editor.
- **`kit-card-body`** (10 uses). A wrapper element with the section inset all round: `--section-padding` top and bottom,
  `--space-5` on the sides. Used for forms and detail content.
- **`kit-card-vpadded`** (13 uses). On the card: adds `--section-padding` above the first child after a bar, and below the
  last child. The bars themselves are not inset.
- **`kit-card-hpadded`** (13 uses). On the card: adds `--space-5` on the sides of every child except the bars and inline
  notices.
- **`kit-card-pad`** (9 uses). On an inline notice inside a card: keeps its own `--space-5` inset.

`kit-card-vpadded` and `kit-card-hpadded` are usually written together, which gives the same result as `kit-card-body`
applied to the children instead of to a wrapper. Options:

1. **Keep all four** and document them in `USAGE.md`. No renames. The cost is that a reader has to know the pairing.
2. **One class on the card, `kit-card-inset`,** that does what `vpadded` and `hpadded` do together. The 13 uses of each
   pair become one class. `kit-card-body` stays for wrapper-style forms, and `kit-card-pad` stays for notices.
3. **Drop `kit-card-body`** and use `kit-card-inset` for forms too. Fewer classes, but forms then lose the wrapper that some
   of them use for their own spacing (10 call sites to check).

Recommendation: option 2. It removes the most common pairing without touching the forms. Not decided yet; the bar change
can be implemented under any of the three, because the bars take the side inset `--space-5` in every option.

## Decision: every card body is wrapped

The body of a card is everything after its title bar and toolbar row. Every card body SHALL be wrapped in exactly one of
two wrappers. There is no third option and no inset on the card element itself.

- **`kit-card-body` (flush): no inset.** The wrapper adds no padding. The content must do its own inset. Lists use this:
  each `kit-row` carries `var(--space-2) var(--space-5)`, so rows keep the side inset and no card-level padding is added.
- **`kit-card-body-padded`: the section inset, top, bottom and sides** (`--section-padding` vertically, `--space-5` on the
  sides). Forms, detail content and the other content that has no inset of its own uses this.

Consequences:

- The current `kit-card-body` (10 uses, with the padded meaning) becomes `kit-card-body-padded`. This is a rename, done
  before the meaning of `kit-card-body` changes, so no call site is left with the wrong inset.
- `kit-card-vpadded` and `kit-card-hpadded` (13 uses each, on the card element) are removed. Their cards get one
  `kit-card-body-padded` wrapper around the content after the bars.
- `kit-card-pad` (9 uses) stays for an inline notice. A notice inside a body sits in the body's wrapper; a notice with no
  body is wrapped in `kit-card-body-padded`. Notices never add their own card-level padding.
- `kit-empty` (empty states) counts as body content and sits in the same wrapper as the rest of the body.
- A card with only a title bar or only a toolbar row has no body and needs no wrapper.

Migration order: rename `kit-card-body` to `kit-card-body-padded` at its 10 uses first; then change the flush meaning of
`kit-card-body`; then move the `vpadded`/`hpadded` cards to `kit-card-body-padded`; then delete the two classes and their
rules. Each step keeps the inset of every card the same.
