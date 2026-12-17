## Context

The page head and the pager are the two parts every list page shares, and both are the last generic pieces still
inside an app. S6 (`shell-shared`) and S7 (`account-menu-shared`) set the pattern: a shared component takes every name,
label and link as an input, the app keeps the wiring, and a boundary baseline counts what has not been renamed yet.
This change follows it. The decisions below are the ones a reviewer would ask about.

## Decision 1: the notice row stays with the admin app

The head has five rows. Four are generic. The fifth, the notice row, shows the one success notice of the last action
(`frontend/projects/admin/src/app/notices.ts`, the `Notices` service, and `notice.ts`, the `idp-notice` component). The
service listens to the router to clear the notice on navigation, which is an admin concern, and the component is one that
S11 (overlays and helpers) moves later.

Worked example. The admin's `page-head.ts` becomes a wrapper:

```ts
@Component({
  selector: 'idp-page-head',
  imports: [KitPageHead, Notice],
  template: `
    <kit-page-head>
      <ng-content select=".kit-crumbs" />
      <ng-content />
      <ng-content select=".kit-page-sub" />
      <ng-content select=".kit-tabs" />
      <div class="kit-ph-notice">
        @if (notices.message(); as n) { <idp-notice tone="ok" [dismissible]="true" (dismiss)="notices.clear()"><p>{{ n }}</p></idp-notice> }
      </div>
    </kit-page-head>
  `,
})
export class PageHead { protected readonly notices = inject(Notices); }
```

The shared `kit-page-head` template has four `div` rows and then `<ng-content select=".kit-ph-notice" />`, so the wrapper's
`div.kit-ph-notice` takes the fifth row. The rules `.kit-ph-notice:not(:has(*))` hide the row when it is empty, as before.

Rejected: moving `Notices` and `idp-notice` in this change. It makes S9 depend on S11 and drags the router into the shared
folder. Rejected: each page writes its own notice markup, about twelve templates. The wrapper keeps every page's template
as it is.

## Decision 2: the pager is one shared component, the kit keeps a labelled wrapper

`kit-pager` in `shared-ui/angular/pager.ts` takes `paging` and four labels as inputs: `label` (the navigation's name),
`sizeLabel`, `prevLabel`, `nextLabel`. Each is required. The chevrons are drawn inline, as the account menu draws its
icons, so the shared folder needs no icon registry.

The lists keep writing `<idp-pager [paging]="paging" />`. `frontend/projects/kit/src/pager.ts` becomes a wrapper with
selector `idp-pager` that passes the kit's translations (`'pager.label' | t` and the two others). Worked example, the
the labels are the kit's translations in every language, so the pager reads the same as before:

| Language (kit key) | `label` (`pager.label`) | `sizeLabel` (`pager.size`) | `prevLabel` (`pager.prev`) | `nextLabel` (`pager.next`) |
| --- | --- | --- | --- | --- |
| English | Pages | Page size | Previous page | Next page |
| German | Seiten | Einträge pro Seite | Vorherige Seite | Nächste Seite |

Rejected: four label inputs at each of the eight call sites (a list would name four keys and the same four in every
template). Rejected: English defaults in the shared component, because that is app text in the shared folder.

## Decision 3: "the two D16 modes are one component with an input" does not describe this code

The proposal's wording (S9 in `docs/proposals/shared-ui/changes.html`) says the two modes of D16 are two things that
become one component with an input. In the code there is one pager. The modes are carried by the paging state:
`Paging.total` is `null` when the API gives no total and a number when it does. The pager never reads `total`. The
range line ("1–25 of 130", `kit-list-foot`) is written by each list, from `paging.total() ?? ''`, and the object list
shows its count in its own `countText`.

So the honest result is: one component, no mode input, because an input the pager does not use would be a knob with no
reason (AGENTS: compactness). The D16 behaviour itself is unchanged: `Paging` keeps the total when given, and each list
decides what to show. This is a deviation from the S9 text, recorded here and in the proposal, for the owner to confirm.

## Decision 4: `Paging.error` holds the raw error

`Paging` catches the failed request and stores the error. Its old form stored `apiError(err).message`, a translated
string, and `apiError` lives in `frontend/projects/kit/src/http.ts`, outside the shared folder. A shared file may not
import from outside it, so the message cannot be made there. The shared `Paging.error` is now `signal<unknown>`, the raw
error, and the 400-on-cursor check reads `HttpErrorResponse` from `@angular/common/http` (a package, not a relative path).

The five lists that show the error call `apiError(e).message` in their template. Worked example, `object-list.ts`:

```html
@if (paging.error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ apiError(e).message }}</p> }
```

with `protected readonly apiError = apiError;` in the component. Rejected: a global hook that the kit sets to map errors
into text (hidden state, set at import time). Rejected: a constructor argument on every `new Paging(...)` (about fifteen
call sites for one function).

## Decision 5: the page head's classes are shared names, and the rules move with them

The rules of `.page-head`, `.ph-*`, `.page-title`, `.page-sub`, `.adm-crumbs` and `.page-notice` move from
`frontend/projects/admin/src/styles.css` to `shared-ui/styles/page.css`, under these names:

| Was | Becomes |
| --- | --- |
| `.page-head` | `.kit-page-head` |
| `.ph-crumbs`, `.ph-title`, `.ph-sub`, `.ph-tabs` | `.kit-ph-crumbs`, `.kit-ph-title`, `.kit-ph-sub`, `.kit-ph-tabs` |
| `.page-notice` | `.kit-ph-notice` |
| `.adm-crumbs` | `.kit-crumbs` |
| `.page-title` | `.kit-page-heading` (not `kit-page-title`: that class is already the profile's `h1`, in `base.css`) |
| `.page-sub` | `.kit-page-sub` |
| `.idp-big-ico` (in `lists.css` and the admin templates) | `.kit-big-ico` |

The rename is a find-and-replace in the admin app's templates and specs. `kit-page-title` is not touched.

Rejected: keeping the admin names and copying them into the shared file. The shared file must not carry the admin's
vocabulary, and a copy drifts.

## Decision 6: what the boundary baseline records

The baseline `frontend/scripts/shared-ui-boundary.baseline.json` counts `idp-` names per file. Renaming
`idp-big-ico` to `kit-big-ico` in `lists.css` lowers its count from 18 to 12 (six occurrences: lines 307, 311, 371, 382,
386 and 393, where the class names appear in the selectors). The count of the other shared files does not change. The
`idp-icon`, `idp-chip` and `idp-k-*` names in `lists.css` stay: the icon and the chip are other changes, and each of
them touches every template that uses the element.

## Decision 7: the stylesheet is loaded by both apps; the server copy is the owner's step

`shared-ui/styles/page.css` is added to the `styles` list of both apps in `frontend/angular.json`, after `lists.css`, the
same as every other shared stylesheet. The server embeds a copy of `shared-ui/styles/` at
`backend/internal/web/static/shared/` (openspec `shared-ui-go-sync`). This change does not touch `backend/`, so the copy is
out of date until the owner runs `node frontend/scripts/sync-shared-css.mjs`. The same holds for the reference page's
baselines, which the owner regenerates (as S7 did).
