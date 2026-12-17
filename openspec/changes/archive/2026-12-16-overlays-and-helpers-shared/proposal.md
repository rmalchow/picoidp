## Why

Several small parts are used on almost every screen of both apps: a
popup menu, a confirm that asks inline before a delete, a notice in a tone, the icon set, six boxes for an authenticator
code, a switch, the light and dark theme, and a few helpers (debounce, dismiss, search key, http error text). They sit in
the kit (`frontend/projects/kit/src/`) or in the admin app (`frontend/projects/admin/src/app/`), and most of them carry words
of the product: a translation key such as `admin.confirm.confirm`, a `/login` route, or the `idp-` selector prefix. A part
that carries words cannot move to the shared folder, and a part in the shared folder cannot carry words.

Terms used below:

- **Overlay**: anything drawn over the page for a moment and then closed: a popup menu, a dialog (the native `<dialog>`
  element, opened with `showModal`, which makes the rest of the page inert), an inline confirm (the button turns into a
  question with Confirm and Cancel). A notice is not an overlay: it stays in the page.
- **Opener**: the control that opened an overlay. When the overlay closes, the focus (the element that receives the
  keyboard) belongs back on the opener, so that a keyboard user is where they were. This is rule UI-7 of
  `picorules/ui.md`, which says that focus returns to the opener after a dialog closes.
- **Helper**: a small function or directive that another part uses and that is not drawn itself: `debounced` waits
  250 ms after the last keystroke before it searches; `Dismiss` closes a popup on a click outside it, on Escape and when
  the focus leaves it; `isSearchKey` and `SearchKey` make a bare "/" focus the search field; `apiError` turns a failed
  request into the text to show.
- **Kit**: the Angular library folder `frontend/projects/kit/src/`, compiled into both apps through the `@idp/kit` import
  alias. It is the place for picoidp's own text.
- **Shared folder**: `shared-ui/`, the folder of generic parts with no picoidp word in it. An app imports it through the
  `@shared-ui` alias. The boundary check (`frontend/scripts/check-shared-ui.mjs`) fails on an `idp-` selector, a `picoidp`
  word, an `/api/` path or an import out of the folder.

Worked example of the problem. The admin's user page asks before it removes a password. Today
`frontend/projects/admin/src/app/user-attrs.ts` writes

    <idp-confirm [label]="'admin.user.remove_picture' | t" icon="delete" ... />

and the component itself, `frontend/projects/admin/src/app/confirm.ts`, shows the words `admin.confirm.confirm` and
`admin.common.cancel` from the admin's catalogue. Its selector is `idp-confirm`. A second app, or the shared folder, could
not use it without taking those keys and that prefix. The same holds for `notice.ts` (the dismiss button's name is
`admin.common.dismiss`) and `digits.ts` (the code boxes are named with the kit's `digits.label` and `digits.digit`).

## What Changes

- The parts that carry no words move to `shared-ui/angular/` as `kit-` parts, with plain `mv` of the files and their
  content: `icon.ts` (selector `kit-icon`), `icons.ts` (the icon set), `dismiss.ts` (`kitDismiss`), `debounce.ts`,
  `search-key.ts` (`isSearchKey`, and the `kitSearchKey` directive), `toggle.ts` (`kit-toggle`), and `menu-keys.ts`,
  which an earlier change had already moved.
- The parts that carried words take them as inputs, so they can move. `confirm.ts` becomes `kit-confirm` with required
  `confirmLabel` and `cancelLabel` inputs. `notice.ts` becomes `kit-notice` with a `dismissLabel` input. `digits.ts`
  becomes `kit-digits` with a required `label` and a `boxLabel` function input (for the name of each box). The eight
  admin confirms and the page head's notice, and the profile's two code groups, pass the words from their own catalogues.
- The theme service `theme.ts` moves. Its storage key is no longer the literal `idp.theme`: it is an injection token,
  `THEME_KEY`, that each app provides. Section 4 of design.md explains why.
- A new helper `showDialog` in `shared-ui/angular/dialog.ts` opens a dialog and returns the focus to the opener when it
  closes (UI-7). The profile's passkey hand-over panel (`frontend/projects/profile/src/app/mfa.ts`) uses it.
- Every template, spec and style that used `idp-icon`, `idp-toggle`, `idp-digits`, `idp-notice`, `idp-confirm`,
  `idpDismiss`, `idpSearchKey` or the class `idp-ask` now uses the `kit-` name. The class `kit-ask` is the inline
  question's panel, as it was.
- The kit re-exports all of them through `@shared-ui` (`frontend/projects/kit/src/index.ts`), so an app still imports
  `Icon`, `Toggle`, `Theme` and the rest from `@idp/kit`. Confirm and Notice are re-exported there too, so the admin
  imports them from `@idp/kit` instead of its own files.
- `frontend/tsconfig.json` maps the module `lucide` to `./node_modules/lucide`: the icon set now sits in the shared folder,
  which has no `node_modules` of its own, and the path lets it resolve like `@angular/*` already does.
- The reference page (`shared-ui/reference/index.html`) gets a section with a dismissible notice and a dialog, with fixed
  data. The menu is already on the page ("Menus and segmented controls").
- The `.kit-dialog` look (width token, surface, scrim) is added to `shared-ui/styles/menu.css`.

Not changed here, and why it is listed in design.md, section 2: the HTTP helpers (`http.ts`), the language menu
(`lang-menu.ts`), the notices service and the action helper (`notices.ts`), the search field that filters the apps
(`AppFilter`, which moves to `frontend/projects/kit/src/app-filter.ts`), and the pager wrapper. Each reads the kit's
translations or the product's routes.

## Impact

- Shared: `shared-ui/angular/{icon,icons,dismiss,debounce,search-key,toggle,digits,theme,confirm,notice,dialog}.ts`
  (new or moved), `shared-ui/angular/index.ts`, `shared-ui/styles/menu.css`, `shared-ui/styles/{base,forms,lists}.css`
  (selector renames), `shared-ui/reference/index.html`.
- Kit: `frontend/projects/kit/src/index.ts` (re-exports), `frontend/projects/kit/src/app-filter.ts` (new, the split-off
  filter field), `frontend/projects/kit/src/lang-menu.ts` (imports the icon from `@shared-ui`).
- Apps: the templates and specs of both apps that use the renamed parts, `admin/src/app/app.config.ts` and
  `profile/src/app/app.config.ts` (the theme key), `admin/src/app/page-head.ts`, the admin confirms, `profile/src/app/mfa.ts`.
- Build: `frontend/tsconfig.json` (one `paths` entry). `frontend/scripts/shared-ui-boundary.baseline.json`: the counts
  that changed (the `idp-icon` selectors in three stylesheets are gone; `lists.css` drops from 12 to 6).
- No Go code changes. The sign-in pages read the same storage key, `idp.theme`, which stays. `backend/internal/web/static/shared/`
  is the server's copy of `shared-ui/styles/`; the owner runs `node frontend/scripts/sync-shared-css.mjs` (openspec
  `shared-ui-go-sync`), as with the earlier changes.
- No new text: every label the apps show is an existing key, passed in from the app. No translation key is added or removed.
