## Why

Every list page of both apps starts with the same head: a breadcrumb row, a title with its icon and actions, a line
under the title, a tab row, and the notice of the last action. Every list page of both apps ends with the same pager:
a page-size choice and Previous and Next buttons. Today the head lives in the admin app
(`frontend/projects/admin/src/app/page-head.ts`, with its rules in `frontend/projects/admin/src/styles.css`), and the
pager and the paging state live in the picoidp kit (`frontend/projects/kit/src/pager.ts` and `paging.ts`). Neither can
be used by a third app without taking picoidp's kit along, and neither can live in `shared-ui/` as it is, because
`shared-ui/` must hold no picoidp name and must not reach outside its folder (openspec `shared-ui` requirement "Shared UI
boundary").

Terms used below:

- **Page head**: the block at the top of a page. Its rows, from the top: the breadcrumb (`.adm-crumbs`, for example
  "Directory / Users"), the title row (the heading `h1`, the icon, and the actions on the right), the subtitle line
  (`.page-sub`), the tab row (`.kit-tabs`), and the notice row (the one success notice of the last action). The rows
  are fixed in height so that the content below starts at the same height on every page, loading or not, with tabs or
  without.
- **Pager**: the control under a list that moves between pages. It has a page-size choice (10, 25, 50, 100), and a
  Previous and a Next button. It shows no page numbers: the API pages by cursor (an opaque position the server hands
  back, "next", not a page number), so a jump to page 7 is not possible.
- **Paging state**: the object (`Paging` in `paging.ts`) that holds the current page's items, the cursor of the next page,
  the page number, and the total when the API gives one. A list owns one `Paging`, passes it to the pager, and shows the
  range ("1–25 of 130") from it.
- **Paging modes (ui.md D16)**: the decision, recorded in the shared-UI proposal, on what a list may show about the
  total. When the API returns a total (for example `GET /api/search` with `{items, next, total}`), the list shows it.
  When the API returns no total, the list fetches one row more than the page size and shows Next only when that extra
  row exists. Both modes give the same pager; only the total differs.

Worked example, the admin object list (`frontend/projects/admin/src/app/object-list.ts`). Its endpoint is
`backend/internal/web/admin_objects.go`, which asks the directory for one row more than the page size (`q.Limit = limit + 1`),
so the extra row tells the list whether Next exists; the list shows no total of its own. The search endpoint
(`backend/internal/directory/search.go`, `GET /api/search`) answers `{items, next, total}` and shows the total. Before this
change, the head and the pager of the object list are written as:

```html
<idp-page-head>
  <nav class="adm-crumbs">...</nav>
  <div class="page-title"><span class="idp-big-ico plain">...</span><h1>Users</h1></div>
  <p class="page-sub">...</p>
</idp-page-head>
...
<idp-pager [paging]="paging" />
```

After this change the head is the shared `kit-page-head` inside the admin's `idp-page-head` (which adds the notice row),
the classes are the shared ones (`kit-crumbs`, `kit-page-heading`, `kit-page-sub`, `kit-big-ico`), and the pager is the
kit's `idp-pager`, which hands its translated labels to the shared `kit-pager`. The lists' markup changes in its classes
only; behaviour and look do not change.

### What is rejected, and why

- **Moving the notice row with the head.** The notice reads the admin app's `Notices` service and draws its
  `idp-notice` component, and both are scheduled for S11 (overlays and helpers). Moving them now would pull the router
  and the notice component into this change. Instead the shared head has no notice logic: it has an empty notice row
  slot, and the admin's `idp-page-head` fills it.
- **Every page writes its own notice markup.** That would put the notice markup into about twelve admin templates.
  Rejected: one wrapper in the admin app is one place.
- **Labels with English defaults in the shared pager.** The labels are text, and text is the caller's (openspec `shared-ui`
  requirement "The shell components take their text as inputs"). A default would be picoidp's wording in the shared
  folder. The shared pager takes four labels as inputs; the kit's `idp-pager` passes the translated ones.
- **One pager input for the two modes.** Read carefully: the code has one pager, not two. The difference of the two D16
  modes is whether `Paging.total` holds a number, and the pager never reads it (the range line is each list's own,
  `kit-list-foot`). A `mode` input on the pager would change nothing, so none is added. Recorded as a deviation in
  `design.md`.

## What Changes

- The page head moves to `shared-ui/angular/page-head.ts` as `kit-page-head`, with its rows and its rules moved to
  `shared-ui/styles/page.css`. Its class names become the shared ones: `kit-page-head`, `kit-ph-crumbs`, `kit-ph-title`,
  `kit-ph-sub`, `kit-ph-tabs`, `kit-ph-notice`, `kit-crumbs`, `kit-page-heading`, `kit-page-sub`.
- `frontend/projects/admin/src/app/page-head.ts` stays as `idp-page-head`, a thin wrapper: it renders `kit-page-head` and
  fills the notice row from the `Notices` service. Its template in the admin's pages does not change.
- `pager.ts` and `paging.ts` move to `shared-ui/angular/`. `pager.ts` becomes `kit-pager` with four labels as inputs and
  inline chevron icons. `Paging.error` holds the raw error (see design.md), so the shared file imports nothing outside
  its folder.
- `frontend/projects/kit/src/pager.ts` stays as the kit's `idp-pager`: a wrapper that passes the translated labels. The
  call sites of the lists do not change.
- `frontend/projects/kit/src/index.ts` re-exports `Paging`, `PAGE_SIZE`, `PAGE_SIZES`, `Fetch`, `Page` from `@shared-ui`.
- The class `idp-big-ico` (the round icon of a title) becomes `kit-big-ico` in `shared-ui/styles/lists.css` and in the
  admin templates. The boundary baseline for `lists.css` drops from 18 to 12 (`frontend/scripts/shared-ui-boundary.baseline.json`).
- The page head and pager are added to `shared-ui/reference/index.html` as plain markup with fixed data.
- `frontend/angular.json` loads `shared-ui/styles/page.css` in both apps, after `lists.css`.
- The admin app's `styles.css` loses its page-head rules, which are now in `page.css`.

Not changed here: the icon (`idp-icon`), the chip (`idp-chip`) and the kind colours (`idp-k-*`) in `lists.css`. They belong to
the icon and chip work (S11 and the Input group), and renaming them here would touch every template in both apps.
