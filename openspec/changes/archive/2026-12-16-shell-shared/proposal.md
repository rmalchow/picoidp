## Why

Every screen of both apps is framed by the same shell: a top bar with the brand and the menus, a footer with the
product line and its links, and, in two places, the tiles that show a user's applications and their logos. The frame is
drawn the same way in the profile app and the admin app, but the code lives in the picoidp kit (`frontend/projects/kit/src/`),
under selectors that begin `idp-`, and it writes the product name, the `/attributions` route and the GitHub URL into the
markup. That is why it cannot move into `shared-ui/`, the folder that must stay free of picoidp names (openspec
`shared-ui` requirement "Shared UI boundary"), and why a second product could not reuse it.

Terms used below:

- **Shell**: the frame an app draws around its routed screens. Here it is the top bar and the footer, plus the tiles and
  logos the shell's pages show. The shell is what this change moves.
- **Selector**: the HTML tag an Angular component is written as in a template. `idp-top-bar` in
  `frontend/projects/profile/src/app/app.ts` is the selector of the top-bar component; the tag is the only thing a caller
  needs to know.
- **Selector prefix**: the part of a selector before the name, `idp-` in `idp-top-bar`. The prefix is picoidp's own
  name, so the moved components take `kit-` instead (`kit-top-bar`). The prefix does not change how a component
  behaves; it only changes what the markup says.
- **Input**: a value a parent passes to a component with `[name]="value"` (or `name="text"` for plain text). The component
  declares it with `input()`. "Takes its text as an input" means the word the component shows (the product name, a
  link's label, a subtitle) comes from the caller, not from a constant in the component.
- **Content projection**: a slot a component leaves open with `<ng-content>`, into which the caller puts its own markup.
  The top bar's middle, where the admin app puts its search field, is a projection.
- **The `@shared-ui` alias**: a TypeScript path that `frontend/tsconfig.json` maps to `../shared-ui/angular/index.ts`.
  The apps and the kit import the shared parts through it.

## What Changes

### Worked example: the profile app's top bar

Today, `frontend/projects/profile/src/app/app.ts` (line 15) writes the bar as one tag whose options are the
picoidp-specific parts of the bar:

```html
<idp-top-bar href="/profile/" [brand]="me.profile()?.brand ?? null" [user]="me.profile()"
  [adminHref]="me.profile()?.admin_url ?? ''" languageSave="/api/me" />
```

The kit component behind it, `frontend/projects/kit/src/top-bar.ts`, knows about the user menu (`/profile/`, `/admin/`,
the sign-out route), the language menu (`/api/me`) and the product name `PicoIDP` used when the theme sets no
wordmark. After this change the component sits in `shared-ui/angular/top-bar.ts`, knows none of that, and the app
supplies the menus and the product name:

```html
<kit-top-bar href="/profile/" name="PicoIDP" [brand]="me.profile()?.brand ?? null">
  @if (languageCount > 1) { <idp-lang-menu end save="/api/me" /> }
  @if (me.profile(); as u) {
    <idp-user-menu end [user]="u" profileHref="/profile/" [adminHref]="me.profile()?.admin_url ?? ''" signOutAction="/logout" />
  }
</kit-top-bar>
```

The menus keep their `idp-` tags because they stay in the kit (see "Rejected" below). The `end` attribute is what the
top bar's `<ng-content select="[end]">` picks up, so the menus land in the bar's right-hand group.

The footer changes the same way. Today `frontend/projects/kit/src/footer.ts` hard-codes `PicoIDP`,
`https://github.com/rmalchow/picoidp` and `/attributions`. After this change `shared-ui/angular/footer.ts` takes them:

```html
<kit-footer name="PicoIDP" [version]="me.profile()?.version ?? ''" docsHref="/docs/" docsLabel="Documentation"
  githubHref="https://github.com/rmalchow/picoidp" githubLabel="GitHub"
  attributionsHref="/attributions" attributionsLabel="Attributions" />
```

The strings are shown here in English. The apps pass the translated labels (`kitT('footer.docs')`, see the design), so
the shared component never holds a word of its own.

### The change, in one list

- `top-bar.ts`, `brand-mark.ts` (which holds `BrandMark`, `BrandLockup`, `Brand` and `ThemeBrand`), `app-logo.ts`,
  `footer.ts` and `app-tiles.ts` move from `frontend/projects/kit/src/` to `shared-ui/angular/`, with `kit-` selectors:
  `kit-top-bar`, `kit-brand`, `kit-brand-mark`, `kit-brand-lockup`, `kit-app-logo`, `kit-footer`, `kit-app-tiles`.
- Every name, link and label a moved component shows is an input. Nothing in them names a route, the product, or a
  `idp-` selector. The check `frontend/scripts/check-shared-ui.mjs` passes on `shared-ui/` with no baseline left
  for these files.
- The kit's `index.ts` re-exports the moved names from `@shared-ui`, so the apps keep importing `Brand`, `TopBar`,
  `Footer`, `AppTiles` and the rest from `@idp/kit`. Only the tags in the apps' templates change.
- Both apps use the moved components. The admin app's sidebar, object pane, chips, client logo and theme preview use
  `kit-brand` and `kit-app-logo`; the profile and admin shells use `kit-top-bar` and `kit-footer`; the Overview and My
  applications use `kit-app-tiles`.
- `shared-ui/reference/index.html` shows each moved component with fixed data, as plain markup (see the design).
- `shared-ui/styles/base.css` and `shared-ui/styles/lists.css` name two of the moved selectors (`idp-brand-mark`,
  `idp-brand-lockup`, `idp-app-logo`). They are renamed to `kit-`, and the boundary baseline
  (`frontend/scripts/shared-ui-boundary.baseline.json`) is lowered by the renamed count.

### Rejected

- **Keep the `idp-` selectors and re-export them from `shared-ui/`.** The re-export would hide the names from the
  kit's index, but the file that holds the selector would still say `idp-top-bar` inside `shared-ui/`, which the boundary
  check fails. The baseline would have to grow, which is the wrong direction: the baseline is meant to shrink.
- **A copy of the shell in each app.** Two copies of the top bar would drift (the sign-in pages already draw their own
  copy in `backend/internal/web/templates/layout.html`, and that copy is held equal by a token check). One copy in
  `shared-ui/` is what the proposal asked for.
- **Moving the user menu, the language menu and the avatar in this change.** They are the account surface, and that is
  S7 (`account-menu-shared`) in `docs/proposals/shared-ui/changes.html`, which depends on this change. Moving them here
  would make S6 carry S7's inputs too.
- **Renaming every `idp-` selector in the kit now.** Only the five files that move are renamed. The rest of the kit
  keeps `idp-` until its own change moves it, so the diff stays about the shell.
- **Keeping the footer's product line and GitHub link as constants.** They would name the product inside
  `shared-ui/`. They live in the kit (`PRODUCT` in `frontend/projects/kit/src/index.ts`) and reach the footer through
  its inputs.

## Impact

- Files: the five moved files (`frontend/projects/kit/src/` to `shared-ui/angular/`), `shared-ui/angular/index.ts`,
  `frontend/projects/kit/src/index.ts`, `frontend/projects/kit/src/search-key.ts` (the list filter's helpers move to
  `shared-ui/angular/app-tiles.ts`), `frontend/projects/profile/src/app/app.ts`, `apps.ts`, `security.ts`,
  `frontend/projects/admin/src/app/app.ts`, `sidebar.ts`, `overview.ts`, `object-pane.ts`, `chip.ts`, `client-logo.ts`,
  `theme-preview.ts`, `shared-ui/reference/index.html`, `shared-ui/styles/base.css`, `shared-ui/styles/lists.css`,
  `frontend/scripts/shared-ui-boundary.baseline.json`, `frontend/tsconfig.json` (the `@angular/*` and `tslib` paths that
  let files outside `frontend/` compile; see the design, decision 10), and the component specs that query the old tags.
- Not touched: `backend/`. The embedded copy of the stylesheets, `backend/internal/web/static/shared/`, is not yet
  equal to `shared-ui/styles/` after the two renamed rules; see the design's "Open for the owner".
- No new behaviour, no new data, no new endpoint, no new dependency. The rendered shell is meant to be the same.
