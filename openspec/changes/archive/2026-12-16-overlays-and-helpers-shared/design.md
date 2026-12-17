## 1. The rule for what moves

A part moves when it can be used by a second app without taking a word of this one. Three things are checked for each file:

- Does it import from the kit (`@idp/kit`, or a relative `./messages` or `./i18n`)? Then it reads the kit's translations, and
  its words must become inputs first.
- Does it name a route or a key? `http.ts` redirects to `'/login?return='`; `confirm.ts` shows `admin.common.cancel`.
- Does it use the `idp-` selector prefix? Then it is renamed `kit-` (section 3).

A worked check, with the current files. `frontend/projects/kit/src/icon.ts` imports only `./icons` and Angular, so it moves
unchanged except for its selector. `frontend/projects/kit/src/digits.ts` imports `KitT` from `./messages`, so its two words
(the group's name `digits.label` and the box name `digits.digit`) become inputs before it moves (section 5).
`frontend/projects/kit/src/http.ts` imports `kt` and `apiText`, and names `/login`, so it stays (section 2).

## 2. What stays in the kit, and why

These parts are generic in purpose but are not moved in this change. Each has a reason that a reviewer would ask about.

| File | Why it stays | Where it goes |
| --- | --- | --- |
| `frontend/projects/kit/src/http.ts` (`apiError`, `unauthorized`, `GO_TO`) | `apiError` falls back to `kt('api.error')` and reads the server's messages through `apiText`, which are the kit's translations. `unauthorized` sends the person to `/login?return=`, a picoidp route. Moving it means the route and the message both become inputs. | Later, with the translation generator (S12) and an input for the sign-in route. |
| `frontend/projects/kit/src/lang-menu.ts` | It lists the languages of the kit's catalogue (`LANGUAGES`, `useLanguage`), which is the translation plumbing S12 owns. | S12. |
| `frontend/projects/admin/src/app/notices.ts` (the `Notices` service and the `Action` helper) | `Action` calls `apiError`, which is the kit's `http.ts`. Moving `Notices` alone would leave the admin's action helper behind, and both would need the router. The service is the admin's rule for the page-head notice (it survives one navigation, `carry`), so it stays with the app that wrote the rule. | With `http.ts`. |
| `frontend/projects/kit/src/app-filter.ts` (`AppFilter`) | It is the field that filters the app tiles; its label `apps.filter` is a kit key. The generic part of it, `SearchKey`, moves to the shared folder (section 3). | Stays; uses `kit-search` styles from the shared folder. |
| `frontend/projects/kit/src/pager.ts` (`idp-pager`) | The wrapper that gives the shared `kit-pager` its kit labels (the same pattern as before this change). | Stays. |

Rejected: moving all of `http.ts` and replacing its words with a `providers` token now. The token would need the kit's
message catalogue in the shared folder too, which is the plumbing S12 moves. Doing it here would move the words twice.

## 3. Names: `kit-` selectors, directives and the `idp-ask` class

The boundary check fails on any `idp-` selector in `shared-ui/`. So each moved part takes a `kit-` name, and every use in the
apps follows: `<idp-icon>` becomes `<kit-icon>` in 40 templates, `<idp-toggle>` in the attribute and policy pages, and so on.
The rename was done with one `sed` over `frontend/projects/` and `shared-ui/` (the names `idp-icon`, `idp-toggle`,
`idp-digits`, `idp-notice`, `idp-confirm`, `idpDismiss`, `idpSearchKey`, and the class `idp-ask`), so the pattern is the same
everywhere. Uses in specs and the reference page changed the same way.

Worked example, one template in `frontend/projects/admin/src/app/user-attrs.ts`:

    before:  <idp-confirm [label]="'admin.user.remove_picture' | t" icon="delete" ... />
    after:   <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [label]="'admin.user.remove_picture' | t"
               [confirmLabel]="'admin.confirm.confirm' | t" icon="delete" ... />

The `idp-ask` class is the panel that shows an inline question (`access.ts`, `groups.ts`, the admin's `styles.css`). It was
named for the product, but it is the question panel every app uses, so it becomes `kit-ask` in the same pass. Nothing else
in the apps changes its look.

Rejected: keeping the `idp-` names and wrapping each shared part in an app component of the same name (the pager's pattern).
A wrapper is right where words must be supplied (the pager has labels), but `Icon` has no words, and 40 wrappers that only
forward the name would add files and no meaning. A wrapper for `Confirm` was also considered; section 5 explains why its
inputs were preferred.

## 4. The theme storage key

`theme.ts` keeps the choice of light or dark in `localStorage`, under a key. Today the key is the literal `idp.theme`.
The sign-in pages read the same key: `backend/internal/web/static/scheme.js` says so in its first comment and reads
`var KEY = 'idp.theme'`. So the choice made in the admin carries over to the sign-in page, and the other way round.

The literal cannot stay in the shared folder (its name is the product's), and it cannot change (the Go side would have to
change, and a person's stored choice would be lost). The decision is an injection token, `THEME_KEY`, in
`shared-ui/angular/theme.ts`. Its default is `kit.theme`, for a build that provides none, and both apps provide
`'idp.theme'` in their `app.config.ts`:

    { provide: THEME_KEY, useValue: 'idp.theme' }, // the key scheme.js reads: the pick carries over from the sign-in pages

Worked example: the owner picks dark in the admin. The admin stores `idp.theme = dark`. The next sign-in page's `scheme.js`
reads the same key, so the page is dark as well. Nothing in `scheme.js` changes.

Rejected: a new key such as `kit.theme` in both apps. The person's stored choice would be dropped on the first visit after
the change, and the sign-in page would show the system's colour again until the person picked once more. Rejected: moving
the theme service unchanged with `idp.theme` in it, since the boundary rule is about selectors and the check would pass, but
the rule of the spec is that nothing in the shared folder names the product.

Specs that inject `Theme` without a provider still work: the default key is used, and no spec reads the key.

## 5. Words become inputs: confirm, notice, digits

These three parts carry words. Each takes them as inputs, and the apps pass the words from their own catalogues.

- **`kit-confirm`** (`shared-ui/angular/confirm.ts`): `confirmLabel` and `cancelLabel` are required inputs. Before, an
  unset `confirmLabel` fell back to `admin.confirm.confirm`, so the component knew a key. Now every caller passes both. The
  eight admin uses (the admin's `approvals.ts`, `client-editor.ts`, `relations.ts`, `user-attrs.ts`) add
  `[cancelLabel]="'admin.common.cancel' | t"`, and `user-attrs.ts` adds the confirm label it had left to the default.
- **`kit-notice`** (`shared-ui/angular/notice.ts`): a dismissible notice names its dismiss button with `dismissLabel`. Only
  `page-head.ts` uses `dismissible`, and it passes `'admin.common.dismiss' | t`. The component's doc comment no longer
  names another product's component.
- **`kit-digits`** (`shared-ui/angular/digits.ts`): `label` is required (the group's name), and `boxLabel` is a function
  from the box's number and the count to its name. In `frontend/projects/profile/src/app/mfa.ts` the class has
  `digitName = (i, total) => kt('digits.digit', { i, total })`, and both code groups pass `[boxLabel]="digitName"`.
  The apps' catalogue key is the kit's, as the digits were before.

Rejected: keeping the default texts inside the shared parts and only the keys' values being overridable. A default text is a
word in the shared folder, which is what the rule forbids. Rejected: the admin wrapper `idp-confirm` that supplies the
words and forwards the rest (the pager's pattern). It would work, but it would keep the admin's own selector and add a
component whose only job is to forward nine inputs, in a change whose aim is fewer copies, not more.

## 6. Focus returns to the opener (UI-7)

`picorules/ui.md`, rule UI-7, says that focus returns to the control that opened a dialog when the dialog closes. The rule
was true of the inline confirm (`kit-confirm` moves the focus back to its button on Cancel and on Escape) and of the popup
menus (`menuKey` closes on Escape and gives the focus back to the menu's button, earlier change). It was not implemented for
a native dialog: the only dialog in the code is the passkey hand-over panel in `frontend/projects/profile/src/app/mfa.ts`,
which called `showModal()` and `close()` and left the focus where the browser put it.

The change adds `showDialog(d)` in `shared-ui/angular/dialog.ts`. It records the element with the focus before the dialog
opens, calls `showModal()`, and on the dialog's `close` event focuses the recorded element if it is still on the page.
The `once` listener is removed after one close, so a dialog opened again records its own opener.

Worked example, the profile's "Add a passkey" button: the person presses the button (it has the focus), the hand-over panel
opens with `showDialog(d)`, the browser's passkey prompt answers, and `d.close()` runs in the `finally` of
`withHandover`. The `close` event gives the focus back to the button. If the button has been removed from the page in the
meantime, the focus goes nowhere, as before.

Rejected: a shared `<kit-dialog>` component with inputs for the title and body. The dialogs of the apps differ (the hand-over
panel has a progress state, the admin's confirms are inline), and a component would need text inputs and slots for each. The
helper is the part that the rule needs. Rejected: leaving the rule to the browser. Browsers restore the focus on close in
most cases, but not when the opener was removed and not in every engine, and the spec requires the behaviour.

## 7. The menu part

The menu keys (`menuKey`, `shared-ui/angular/menu-keys.ts`) and the menu's look (`.kit-menu` in `shared-ui/styles/menu.css`)
were moved by the account-menu change. The reference page already shows the menu under "Menus and segmented controls". So
the menu part needs no move here, and the reference page gets only the dialog and the notice sections it lacked.

## 8. Build and boundary

- **`frontend/tsconfig.json`** maps `"lucide": ["./node_modules/lucide"]`. `icons.ts` imports the icon set from `lucide`.
  The kit's files resolve it from `frontend/projects/kit/src/`, which sits under `frontend/`, so the lookup finds
  `frontend/node_modules`. A file in `shared-ui/` does not, because `shared-ui/` sits beside `frontend/`. The path entry is
  the same mechanism as `"tslib"` and `"@angular/*"`, which already reach `frontend/node_modules` from the shared folder.
- **The baseline** (`frontend/scripts/shared-ui-boundary.baseline.json`) lowers the counts that changed: `styles/lists.css`
  `idp-prefix` from 12 to 6 (the `idp-icon` selectors in it became `kit-icon`), and the entries for `styles/base.css`,
  `styles/forms.css` and `styles/menu.css` are removed, since their `idp-icon` selectors are now `kit-icon`. The entries
  that remain (`idp-chip`, the `idp-k-*` classes in `lists.css`, the product name in `tokens.css`) are not renamed here.
- **The check** runs once after the change, as the verification step in tasks.md.

## 9. Rejected, collected

- Moving `http.ts`, `lang-menu.ts` or `notices.ts` now (sections 2 and 4 give the reasons).
- A new CSS file for the dialog. It would need wiring in the kit's stylesheet entries and in the server's embedded list. The
  `.kit-dialog` rules go into `shared-ui/styles/menu.css`, beside the other overlay rules, and the reference page uses them.
- A `SHARED_UI_VERSION` bump. The selectors are renamed in the same change that the apps are updated, so no app is left
  behind. The combobox change (S10) added a component and renamed nothing, and it did not bump the version either. This is
  the first rename since then, so the owner may decide to bump it at the next release.
- A new translation key for "dismiss" or "cancel" in the shared folder. The words stay in the apps' catalogues, so no key is
  added or removed.

## 10. What the owner runs

- `node frontend/scripts/sync-shared-css.mjs`: the server's copy of `shared-ui/styles/` changed (renamed selectors and the
  dialog rules). Until it runs, the copy check fails.
- The reference page's golden screenshots: a new section is on the page, so the screenshot check reports a deliberate change
  and the owner updates it.
- The suites once: `development/dev test`, `development/dev ui-check`, and the specs of the admin and profile apps.
