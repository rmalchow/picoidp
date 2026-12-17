## Context

The proposal explains why the shell moves. This file records the decisions a reviewer would ask about, with the
alternatives that were turned down.

Two terms used below. A **projection slot** is an `<ng-content select="[name]">` in a component: the caller puts a
child element with the attribute `name` into the slot, and the component places it where it wants. An **alias
path** is the `@shared-ui` entry in `frontend/tsconfig.json`, which lets the kit and the apps import the shared folder
without a relative path (a relative path out of `shared-ui/` is what the boundary check forbids).

## Decisions

### 1. The top bar takes its menus through slots, it does not import them

The kit's top bar used to draw the language menu (`idp-lang-menu`) and the user menu (`idp-user-menu`) itself. Those
two components are kit code, and a component in `shared-ui/angular/` cannot import them: the import would be either a
relative path out of `shared-ui/` or the `@idp/kit` alias, which the boundary check and the "no picoidp name" rule
both refuse.

So the top bar has two slots: `[leading]` (the menu button, as before) and `[end]` (the right-hand group, new). The
middle slot (the default `<ng-content>`) stays for the admin search.

Worked example, the admin shell (`frontend/projects/admin/src/app/app.ts`). Before:

```html
<idp-top-bar href="/admin/" [user]="api.session()?.user ?? null" ...>
  <button leading ...>menu</button>
  <idp-live-search role="search" />
</idp-top-bar>
```

After:

```html
<kit-top-bar href="/admin/" name="PicoIDP" [brand]="api.session()?.brand ?? null" [sub]="'admin.shell.administration' | t">
  <button leading ...>menu</button>
  <idp-live-search role="search" />
  @if (languageCount > 1) { <idp-lang-menu end save="/api/session" /> }
  @if (api.session()?.user; as u) {
    <idp-user-menu end [user]="u" [profileHref]="api.session()?.profile_url ?? ''" signOutAction="/admin/logout" />
  }
</kit-top-bar>
```

`languageCount` is `LANGUAGES.length` from the kit, held by each app as a field. The `@if` that hides the language menu
when there is only one language moves into the apps: the top bar no longer knows the kit's language list.

Rejected: passing the menus as inputs of a `TemplateRef` type. It would hide the menus' tags in the apps, but the apps
would still name the menu components in a different way, and it adds a type the reader has to learn for no gain.

### 2. The footer's words and links are inputs, and the product constant stays in the kit

`footer.ts` shows four things that name the product or a route: the product name, the GitHub link (the repository
URL), `/attributions`, and the words "Documentation", "GitHub", "Attributions". All of them become inputs (`name`,
`githubHref`, `attributionsHref`, `docsHref` and the three labels). An input that is empty hides its link, so a caller
that has no attribution page shows none.

The apps need the same values, so the kit's `index.ts` declares one constant:

```ts
export const PRODUCT = { name: 'PicoIDP', repo: 'https://github.com/rmalchow/picoidp' };
```

Both apps read `PRODUCT.name` and `PRODUCT.repo`. The name is no longer written in the two apps' markup.

Rejected: a `links` object input (`[links]="{ docs: …, github: … }"`). A flat set of inputs is what the other moved
components use, and an object input would make the template's `@if` for each link harder to read.

### 3. The translated labels come from the kit's catalogue, read by the apps

`footer.docs`, `footer.attributions`, `apps.empty` and `apps.none_match` are keys of the kit's own catalogue
(`i18n/<language>/kit.json`), not of an app's. The apps' `t` pipe (`frontend/projects/profile/src/app/i18n.ts`,
`frontend/projects/admin/src/app/i18n.ts`) only knows the app's keys, so the kit's translator `kt` is exported from the
kit's index and each app keeps one field, `protected readonly kitT = kt;`, to call it from its template:

```html
<kit-footer ... [docsLabel]="kitT('footer.docs')" />
```

Rejected: giving the shared components their own catalogue. A third catalogue for three words is more to keep in step
across seven languages, and the words are the kit's already.

### 4. The list filter moves its pure helpers, not its field

`AppTiles` used to draw its own filter field (`idp-app-filter`) and to filter the list itself. The field is a
component of the kit's search code (`search-key.ts`, with the "/" shortcut), so `shared-ui/` cannot draw it. The
helpers that filter the list (`filterApps`, the threshold `APP_FILTER_ABOVE`) are plain functions and move with the
tiles.

After the change the caller draws the field and passes the text in:

```html
<kit-app-tiles [apps]="apps()" [(query)]="query" [filter]="(apps()?.length ?? 0) > filterAbove"
  [empty]="kitT('apps.empty')" [noMatch]="kitT('apps.none_match')">
  <idp-app-filter filter [(query)]="query" [shortcut]="true" />
</kit-app-tiles>
```

`filter` (the attribute and the input of the same name) tells the tiles whether the head is shown; the field itself goes
into the `[filter]` slot. The tiles filter the list by `query`. The kit's `search-key.ts` keeps `AppFilter` and
`SearchKey`; `APP_FILTER_ABOVE` and `filterApps` are re-exported from `@shared-ui` so `search-key.ts` no longer defines
them.

Rejected: keeping the whole filter in the tiles by importing `AppFilter` through the kit. That is the import the
boundary forbids. Rejected too: moving `AppFilter` and `SearchKey` into `shared-ui/` in this change. `SearchKey` is
also used by the admin's live search, so its move would touch more files than the shell.

### 5. The app logo draws its own fallback glyph

When an application has no logo, `AppLogo` shows the application icon, a plug. The kit draws icons from its own registry
(`icons.ts`, through `idp-icon`), which `shared-ui/` cannot import. The plug is the lucide `plug` shape (ISC licence,
the same licence as the rest of the kit's icons). It is written into `app-logo.ts` as an inline `<svg>`, so the
component has no dependency on the kit.

Rejected: an input that takes a template for the fallback. It moves the icon to the caller, and the caller would then
draw the same plug in every place the logo is used.

### 6. The built-in lockup's artwork stays in `shared-ui/`

`BrandLockup` draws the built-in logo: the card and the word "PicoIDP" as outlined paths (the path data of the lockup
file, copied verbatim). The check reads text and selectors, not paths, so it passes. This is a deliberate exception to
"no product name in shared code": the text is artwork, and the component is only shown when the theme sets no
wordmark, which is the default look of the product.

Rejected: moving `BrandLockup` into the apps. Both apps would then draw the default brand, and the two copies would
drift. Also rejected: an input for the artwork. The default brand is the one thing the shared shell is for: a second
product calls `kit-brand` with its own `logo_url` or `wordmark` and never shows the lockup.

### 7. The reference page is plain markup, not a mounted component

`shared-ui/reference/index.html` has no script ("fixed data and no script", the reference requirement), so it cannot
mount an Angular component. It shows each moved component as the markup the component emits, using the same tag names
and class names (`kit-top-bar` with `.top`, `.start`, `.brand`, `.sub`, `.middle`, `.end`; `kit-app-logo` with `.none`;
`kit-app-tiles` with `.apps`, `.app`, `.name`, `.url`; `kit-footer`). The components' styles are component-scoped, so
the reference page repeats the few layout rules the screenshot needs in its own reference-only `<style>` block, and
says so in a comment. The rendering of the page changes, so its screenshot baselines change (see "Open for the owner").

Rejected: a second Angular bundle for the reference page. It would make the page depend on the build, and the
screenshot check is meant to show the plain styles, not the framework.

### 8. Selectors: `kit-` for the five moved components only

`kit-top-bar`, `kit-brand`, `kit-brand-mark`, `kit-brand-lockup`, `kit-app-logo`, `kit-footer`, `kit-app-tiles`. The
other kit components (`idp-user-menu`, `idp-lang-menu`, `idp-avatar`, `idp-icon`, `idp-app-filter`) keep their names
until their own changes move them. Renaming them now would make this diff about the whole kit.

### 9. The boundary baseline is set to the counts the check measures

`shared-ui/styles/base.css` names two of the moved selectors (`.top idp-brand-mark`, `.top idp-brand-lockup`), and
`shared-ui/styles/lists.css` names one (`idp-app-logo`). Those three are renamed to `kit-`. The check fails in both
directions when a count does not match its baseline, so the baseline
(`frontend/scripts/shared-ui-boundary.baseline.json`) is lowered in this change: `lists.css` `idp-prefix` from 22 to 21,
and `base.css` `idp-prefix` from 7 to 1. The `base.css` drop is larger than the two renames. The uncommitted edits
already in the working tree had removed six `idp-brand` selectors from that file (the `.bar-accent` brand mark and
lockup rules, and four `idp-brand img` rules), and the baseline had not been lowered to match. What is left is
`.kit-search > idp-icon`, a kit selector. The check passes after the change.

### 10. The apps' Angular paths map `@angular/*` and `tslib`

The shared folder is outside `frontend/`, so a file in `shared-ui/angular/` cannot find `@angular/core` or `tslib` by
walking up from its own location: the nearest `node_modules` is under `frontend/`. The kit and the apps are inside
`frontend/` and never hit this. `frontend/tsconfig.json` therefore maps the two packages explicitly, next to the
`@shared-ui` alias:

```json
"@angular/*": ["./node_modules/@angular/*"],
"tslib": ["./node_modules/tslib"]
```

The image build is unaffected: it copies `shared-ui/` next to `frontend/` (`/src/shared-ui`, `/src/frontend`), so the
mapping resolves the same way there.

Rejected: a `node_modules` symlink inside `shared-ui/`. It is a generated artefact the repository would have to ignore,
and it would hide the same problem from the next folder that moves. Rejected too: a `package.json` in `shared-ui/`
with its own dependencies, which is a second install of Angular.

This mapping is not verified by a build here (see "Open for the owner").

## Open for the owner

These need an owner decision or a step the agent was not allowed to take.

1. **The embedded stylesheet copy.** `backend/internal/web/static/shared/base.css` and `lists.css` are the copies the
   server embeds. After the renames above they differ from `shared-ui/styles/`, so `frontend/scripts/check.sh` fails
   at `sync-shared-css.mjs --check` until the copy is regenerated with `node frontend/scripts/sync-shared-css.mjs`.
   That script writes into `backend/`, which this change did not touch, so it was not run.
2. **The screenshot baselines.** The reference page gained sections, so `development/dev ui-check` fails until
   the baselines are regenerated with `--update-baseline`. Regenerate them once the page is accepted.
3. **The Angular build of the shared components.** `tsc` on the profile project was run once and reported that
   `@angular/core` and `tslib` cannot be found from `shared-ui/angular/`. The `paths` in decision 10 are the fix applied;
   `ng build profile` and `ng build admin` have not been run and must confirm it.
4. **Suites.** The component specs that query the old tags (`idp-top-bar`, `idp-footer`, `idp-app-tiles`,
   `idp-app-logo`, `idp-brand*`) are updated to the new tags, but they have not been run.
