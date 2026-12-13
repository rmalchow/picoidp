# Design: signin-scheme-switch

## Decision 1: A button of its own, not an item in the account menu

The apps keep their switch in the account menu ("Dark mode" between "My profile" and "Sign out"). On
the sign-in pages most visitors are not signed in, so there is no account menu to put it in: `/login`
for a new visitor has only the brand and the language menu. The switch is therefore its own control:
a 2.25 rem round icon button, drawn like the language menu's summary, between the brand and the
language menu. It shows the scheme it switches *to*: a moon on a light page, a sun on a dark one,
the same Lucide icons the apps use, with the apps' texts ("Dark mode" / "Light mode", from
`i18n/*/kit.json`, copied into `signin.json` as `layout.scheme_dark` / `layout.scheme_light`) as its
accessible name.

Both labels are in the markup; `idp.css` shows the one matching the scheme in force, from the same
rules that pick the colours. The script therefore never rewrites the button: it only flips the choice.

Rejected: a three-way control (light / dark / system), as some sites have. The apps have two states
plus "nothing stored yet"; a third state here would make the pages and the apps disagree about what
`idp.theme` holds. Prefer simple.

## Decision 2: The apps' key, so the choice is shared

The apps store `idp.theme` = `light` or `dark` in `localStorage` and set `data-theme` on `<html>`.
`/static/scheme.js` reads and writes the same key and sets the same attribute. Local storage is per
host: the sign-in pages and My profile share the base host
(`https://www.idp.acmealias.org/login` and `/profile/`), so a choice made in either shows in the
other. With a separate admin host (`IDP_ADMIN_URL`), the admin app's choice stays on that host, as
it already does for the apps among themselves; the apps carry it across with `?theme=` on their
links, which the pages do not need, since nothing links from the admin app to a sign-in page.

## Decision 3: No flash: a blocking script in `<head>`

A stored dark choice must apply before the first paint, or a dark-mode user sees a white flash on
every sign-in step. The script is therefore loaded in `<head>` without `defer`: it is tiny (≈1 KB),
served by the idp with revalidation like the other page scripts, and sets `data-theme` before the
body is parsed. The button itself is wired up on `DOMContentLoaded`, and only then un-hidden, so
that a browser that runs no scripts never shows a button that does nothing.

Rejected: a cookie the server reads to render `data-theme` itself. It would work without scripts,
but it is one more cookie on every request for a cosmetic choice, would not be shared with the apps
(which use local storage), and the pages without scripts already follow the system's setting.

## Decision 4: Every page allows the idp's own scripts

Until now only nine templates were rendered with `script-src 'self'` (the `scripted` list in
`web/web.go`); every other page had no `script-src` at all, which forbids scripts. The switch is on
every page, so the one policy `csp` now ends in `script-src 'self'` and the list is gone. Still no
`'unsafe-inline'`, no other origin, no `eval`: a page can run only files the binary serves from
`/static/`. The risk added is nil in practice: an injected `<script>` still cannot run, since inline
script stays forbidden.

## Decision 5: Every dark rule twice

`idp.css` had five `@media (prefers-color-scheme: dark)` blocks (the tokens, the accent's shades, the
backdrop's scrim, the backgrounds' strength, the strong shadow). A media query cannot be switched on
by an attribute, so each block now comes twice:

```css
@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) body.accent { … }   /* system dark, unless "light" is stored */
}
:root[data-theme="dark"] body.accent { … }            /* "dark" stored, whatever the system says */
```

`:root[data-theme]` also sets `color-scheme`, so form controls and scroll bars follow the choice.
`web/scheme_test.go` checks that every rule of the first kind has a twin of the second with the same
declarations, so the two cannot drift. Rejected: having the script always set `data-theme` (to the
system's scheme when nothing is stored) and dropping the media queries: pages in a browser without
scripts would lose dark mode, which they have today.
