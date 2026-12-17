## Context

The proposal explains what moves. This file records the decisions a reviewer would ask about. Two terms: a **projection
slot** is an `<ng-content select="[name]">` (the caller puts an element with that attribute into it), and an **output**
is a notification from a component to its parent (see the proposal).

## Decisions

### 1. The mode switch is an output, the apps own the theme

The menu's mode item used to call `Theme.toggle()` itself. `Theme` is a kit service (`frontend/projects/kit/src/theme.ts`)
that reads and writes local storage under `idp.theme`, and the carried `?theme=` parameter. A component in
`shared-ui/angular/` cannot import the kit, and the key name is a picoidp name.

So the menu emits `themeSwitch` and receives `dark` (whether the mode shown now is dark, so it can offer the other one
with the right label and icon). The apps wire it:

```html
[dark]="theme.mode() === 'dark'" (themeSwitch)="theme.toggle()"
```

Worked example, the admin app: choosing "Dark mode" in the menu emits `themeSwitch`; the admin's `theme.toggle()` stores
`dark`, sets `data-theme="dark"` on `<html>`, and the menu receives `dark = true` on the next change detection and shows
"Light mode" with the sun.

Rejected: a `Theme`-shaped input (the menu takes an object with `mode` and `toggle`). It is the same dependency under
another name, and the shared folder would then describe the kit's service.

### 2. The links are inputs, and the apps resolve the theme's carried link

The menu does not add the `?theme=` parameter to the links it is given. Before this change it called `Theme.link()` for
the admin and profile links; that call now happens in the app, where `Theme` is:

```html
[profileHref]="theme.link(api.session()?.profile_url ?? '')"
```

`theme.link('')` returns `''` (the existing rule in `theme.ts`), so an app with no such link shows no item, as before.

Rejected: a shared function that carries the parameter (`carry(href, mode)`). It would be a second copy of `Theme.link`,
or an import of the kit. One call in each app is the smaller change.

### 3. Sign-out: a form post for the admin app, a link for the profile app

Two inputs, `signOutAction` and `signOutHref`. When `signOutAction` is set the item is a `<form method="post">` with a
submit button (the admin app's same-origin protected sign-out). Otherwise it is a link to `signOutHref`, the
confirmation page the profile app uses.

Rejected: one input whose value picks the mode by its shape (a URL starting with `/`, or the word `post`). The two
behaviours have different markup, so two inputs say which one is wanted.

Rejected: a default `signOutHref="/logout"` inside the component. That is an app route in `shared-ui/`, which the
boundary check fails.

### 4. Labels are required inputs, formatted by the apps

The six labels (`accountLabel`, `profileLabel`, `adminLabel`, `lightLabel`, `darkLabel`, `signOutLabel`) are
`input.required`. A missing label then fails at build time in the app that forgot it, rather than showing an empty item.

The apps read the kit's catalogue (`kitT('menu.sign_out')`, the same translator as the footer labels, S6 decision 3), so
the seven languages of the kit's `kit.json` are used and the shared folder holds no word. The account label needs the
display name, so the app formats it: `kitT('menu.account', { name: u.display_name })`.

Rejected: a `labels` object input. S6 decision 2 rejected the same shape for links; the reasoning carries over.

### 5. Icons are inline paths, not the kit's registry

The menu draws six Lucide icons (`cog`, `user`, `sun`, `moon`, `log-out`, `chevron-down`) as inline `<svg>` elements. The
paths are copied from the Lucide package the kit already depends on (ISC licence), the same way the sign-in template
already draws `chevron-down`, `user` and `log-out` verbatim. The kit's `Icon` component stays in the kit.

Rejected: a `<ng-content>` slot for the icons. Every app would then repeat the same six icons, and the reference page
would need them too.

Rejected: importing `lucide` from the shared folder. The import would resolve through `frontend/node_modules`, which the
S6 tsconfig paths cover only for `@angular/*` and `tslib` (S6 decision 10), so it would need a new path.

### 6. `menuKey` moves with the menu

`menu-keys.ts` is the keyboard helper of every popover menu (arrows, Home, End, Escape, Tab). The language menu uses it
too. It has no kit dependency, so it moves to `shared-ui/angular/menu-keys.ts`, and the language menu imports it from
`@shared-ui`. The alternative, a copy in each folder, would make two keyboard behaviours that must stay the same.

### 7. The selectors are `kit-avatar` and `kit-user-menu`

They follow S6 decision 8: the moved components take the `kit-` prefix. The user's `idp-user-menu` and `idp-avatar` tags
in the apps are renamed. `idp-avatar` is also used by kit-internal and admin-only markup, which is renamed too, including
the admin's `styles.css` rule that targets it. The count of `idp-` names in `shared-ui/styles/lists.css` falls by three,
and the baseline follows.

### 8. The reference page shows the menu open, as plain markup

`shared-ui/reference/index.html` has no script, so it cannot open the menu. It shows the menu open in place: the
`.kit-menu` is made static by the reference's own rule (the same rule the Menus section uses), and the trigger and the
avatar repeat the component's few styles in a reference-only `<style>` block. The emitted names are the component's
(`kit-user-menu`, `button.who`, `kit-avatar`, `.kit-menu`, `role="menuitem"`).

The screenshot baselines change (see "Open for the owner"); the reference page is accepted by the owner first.

### 9. The spec test of the menu moves to inputs and output

`frontend/projects/admin/src/app/user-menu.spec.ts` used to check the theme's storage and the `data-theme` attribute. Those
checks are about the apps now, so the spec checks the items, the output, the sign-out forms and Escape. It still imports
`UserMenu` from `@idp/kit`, so no other spec changes.

## Open for the owner

1. **The embedded stylesheet copy.** `backend/internal/web/static/shared/` is not changed by this change (`lists.css`
   differs from its source after the rename). `frontend/scripts/check.sh` fails at `sync-shared-css.mjs --check` until
   `node frontend/scripts/sync-shared-css.mjs` is run. That script writes into `backend/`, which this change did not touch.
2. **The screenshot baselines.** The reference page gained the account menu, so `development/dev ui-check` fails until
   the baselines are regenerated with `--update-baseline`.
3. **Suites.** The specs and the builds (`ng build profile`, `ng build admin`, the template type-check that `tsc` does not
   do) have not been run. Only one `tsc --noEmit -p projects/profile/tsconfig.app.json` was run and passed.
4. **The person chip** is not moved (see the proposal's "Not moved"). If the owner wants the admin's entity chip shared
   too, that is its own change with its inputs designed first.
