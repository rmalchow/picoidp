## Why

The account menu is the control in the top bar that shows the signed-in user's picture and name and opens a small menu:
"Administration", "My profile", the switch between light and dark mode, and "Sign out". The profile app and the admin app
each draw it, and the code lives in the picoidp kit (`frontend/projects/kit/src/`). Its markup carries picoidp's own
parts: the `idp-` selector prefix, the `/logout` route, and the theme switch, which reads and writes the kit's `Theme`
service (the `idp.theme` key in local storage). The folder `shared-ui/` must hold no picoidp name and no app route
(openspec `shared-ui` requirement "Shared UI boundary"), so the menu cannot move there as it is. S6
(`shell-shared`, archived in `openspec/changes/archive/2026-12-16-shell-shared/`) moved the top bar, the footer and the
app tiles, and left the account surface for this change, because the top bar takes the menu through its `[end]` slot
and the menu itself had to be made generic first.

Terms used below:

- **Account menu**: the `kit-user-menu` element. Its visible part is a button (`button.who`) with the avatar and the
  display name; pressing it opens a popover (`.kit-menu`, a list of `role="menuitem"` items).
- **Avatar**: the round picture of a user, or, when the user has none, the initials of the name ("Erika Admin" gives
  `EA`). It is the `Avatar` component, which the profile page, the admin's object chips and the account menu all use.
- **Input**: a value a parent passes to a component with `[name]="value"` (or `name="text"` for plain text); the
  component declares it with `input()`. "Takes its links as inputs" means the component never builds a URL itself.
- **Output**: a notification a component sends to its parent, declared with `output()` and listened to with
  `(name)="handler()"`. The mode switch is an output: the menu says "the user chose the other mode", and the app,
  which owns the `Theme` service, does the switch.
- **Chip** (the "person chip"): the `idp-chip` component of the admin app (`frontend/projects/admin/src/app/chip.ts`),
  which names any directory object (a user, a group, a folder, a client) with its icon, marks and folder path. It is
  not the account surface; see "Not moved" below.
- **Sign-in bar**: the top bar of the server-rendered sign-in pages. It is drawn by the Go template
  `backend/internal/web/templates/layout.html` (`details.account`), not by Angular, so no Angular component can be
  moved to be "the sign-in bar's account menu". That template stays as it is in this change.

## What Changes

### Worked example: the profile app's account menu

Today the profile app (`frontend/projects/profile/src/app/app.ts`) writes:

```html
<idp-user-menu end [user]="u" [adminHref]="u.admin_url ?? ''" />
```

The menu then decides for itself that the sign-out link goes to `/logout`, that the mode item reads `idp.theme`, and
that the words are the kit's. After this change the menu has no route and no word of its own, and the app passes each
of them:

```html
<kit-user-menu end [user]="u" [adminHref]="theme.link(u.admin_url ?? '')" [adminLabel]="kitT('menu.admin')"
  [profileLabel]="kitT('menu.profile')" [accountLabel]="kitT('menu.account', { name: u.display_name })"
  [dark]="theme.mode() === 'dark'" [lightLabel]="kitT('menu.light')" [darkLabel]="kitT('menu.dark')"
  signOutHref="/logout" [signOutLabel]="kitT('menu.sign_out')" (themeSwitch)="theme.toggle()" />
```

The admin app (`frontend/projects/admin/src/app/app.ts`) passes the same labels and `profileHref` (the profile's link,
carried through `theme.link` so the chosen mode follows the user to the other host), and `signOutAction="/admin/logout"`,
a form post, which is what the admin app already did. The profile app has no "My profile" item (it is already there),
so it passes no `profileHref`.

Rendered result, the same as before: a button with the avatar, the name and a chevron; when open, the items in this order:
"Administration" (only when `adminHref` is set), "My profile" (only when `profileHref` is set), the mode item, a
separator, "Sign out".

### The change, in one list

- `frontend/projects/kit/src/avatar.ts`, `user-menu.ts` and `menu-keys.ts` move to `shared-ui/angular/` (`avatar.ts`,
  `user-menu.ts`, `menu-keys.ts`), with the selector `kit-avatar` and `kit-user-menu`.
- The menu's inputs: `user`, `profileHref`, `adminHref`, `signOutAction`, `signOutHref`, `dark`, and the labels
  `accountLabel`, `profileLabel`, `adminLabel`, `lightLabel`, `darkLabel`, `signOutLabel` (the labels are required). Its
  output: `themeSwitch`.
- The menu's icons are drawn inline (six Lucide icons, ISC licence, as the sign-in template already does), so the menu
  needs no icon registry of the kit.
- `shared-ui/angular/index.ts` exports `Avatar`, `UserMenu`, `TopBarUser` and `menuKey`. The kit's `index.ts` re-exports
  `Avatar`, `UserMenu` and `TopBarUser` from `@shared-ui`, so the apps still import them from `@idp/kit`.
- `frontend/projects/kit/src/lang-menu.ts` imports `menuKey` from `@shared-ui`, because the keyboard helper now lives in
  the shared folder.
- The apps use `kit-user-menu` and `kit-avatar` (profile `app.ts`, `profile.ts`; admin `app.ts`, `chip.ts`,
  `user-attrs.ts`, `object-pane.ts`), and the admin app's `styles.css` names `kit-avatar`.
- `shared-ui/styles/lists.css` names `kit-avatar` instead of `idp-avatar` in three rules; the boundary baseline
  (`frontend/scripts/shared-ui-boundary.baseline.json`) is lowered from 21 to 18 for that file.
- `shared-ui/reference/index.html` shows the account menu, open, as plain markup with the emitted class names, fixed
  data and no script.
- `frontend/projects/admin/src/app/user-menu.spec.ts` tests the menu through its inputs and its output. The theme
  assertions moved with the theme switch to the apps.

### Not moved

- **The person chip.** The only Angular component named chip is the admin's `idp-chip` (`admin/src/app/chip.ts`). It
  imports the admin's API types (`Ref`, `Kind`), its rules (`can`, `displayName`, `KIND_ICON`), its i18n keys and its
  router links to `/objects/…`. It is the directory's entity chip, used by every list of the admin, not the account
  surface, and it would need a rewrite of its inputs (the route, the rules, the kinds) to be generic. That is a change of
  its own. Only its `idp-avatar` tag is renamed here, because the avatar moved.
- **The sign-in bar's account menu.** It is the Go template `layout.html`, server-rendered with `<details>`. It cannot
  import an Angular component. Its markup is the same shape, and the reference page shows the shape; the two copies are
  kept apart on purpose, as S6 kept the top bar's two copies.
- **The language menu.** It is S8 (`language-menu-shared`), so `idp-lang-menu` keeps its name in the kit.

### Rejected

- **Keeping the theme switch inside the menu** (the menu injects `Theme` from the kit). The menu would then depend on the
  kit, which `shared-ui/` cannot import, and the storage key `idp.theme` names the product. The switch is an output; the
  apps, which already own `Theme`, do the switch. The cost is one line per app.
- **Passing the labels as one object** (`[labels]="{ admin: …, profile: … }"`). S6 rejected an object input for links for
  the same reason: a flat input per value is what the other moved components use, and the template reads each value where
  it is used. The `accountLabel` needs the name, so the app formats it with `kitT('menu.account', { name })`, and the
  menu never formats a sentence of its own.
- **Icons from the kit's registry** (`idp-icon`). The registry lives in the kit; `shared-ui/` cannot import it. Inline
  paths cost six small SVG elements.
- **A default `signOutHref` of `/logout`.** The default would be a route inside `shared-ui/`, which the boundary forbids.
  Every app passes its sign-out address, so a missing one is a caller's mistake and shows an empty link.
- **Moving the admin's entity chip in this change.** See "Not moved".
- **Renaming every `idp-` selector of the kit.** Only the moved components and their users change, so the diff stays
  about the account surface.

## Impact

- Files: the three moved kit files (`frontend/projects/kit/src/avatar.ts`, `user-menu.ts`, `menu-keys.ts` to
  `shared-ui/angular/`), `shared-ui/angular/index.ts`, `frontend/projects/kit/src/index.ts`, `frontend/projects/kit/src/lang-menu.ts`,
  `frontend/projects/profile/src/app/app.ts`, `profile.ts`, `frontend/projects/admin/src/app/app.ts`, `chip.ts`,
  `user-attrs.ts`, `object-pane.ts`, `user-menu.spec.ts`, `frontend/projects/admin/src/styles.css`,
  `shared-ui/styles/lists.css`, `shared-ui/reference/index.html`, `frontend/scripts/shared-ui-boundary.baseline.json`.
- Not touched: `backend/` (the sign-in template and the embedded stylesheet copy), `frontend/tsconfig.json` (the `@shared-ui`
  and `@angular/*` paths of S6 already cover the new files).
- No new behaviour, no new data, no new endpoint, no new dependency. The rendered menu is meant to be the same.
