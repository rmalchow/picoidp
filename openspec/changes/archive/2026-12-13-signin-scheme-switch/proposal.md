# Proposal: a light and dark switch on the sign-in pages

## Why

My profile and the admin app let a person choose light or dark (the account menu's "Dark mode" /
"Light mode"); the server-rendered sign-in pages only follow the operating system's setting. Someone
who chose dark in My profile is signed out into a bright white sign-in page, and someone signing in
on a borrowed or shared machine cannot change it at all. With the new backgrounds (change
`theme-looks`), dark mode matters more: Aurora, Spectrum and Deep are designed for both.

## What changes

- **A scheme switch in the top bar of every server-rendered page**, left of the language menu: a
  round icon button showing a moon ("Dark mode") in the light scheme and a sun ("Light mode") in the
  dark one, the same icons and texts as the apps' account menu.
- **One stored choice for the apps and the pages**: the switch stores `idp.theme` in the browser's
  local storage, the very key the apps' theme switch uses (`frontend/projects/kit/src/theme.ts`), so
  choosing dark in My profile makes `/login` dark on the same host, and the other way round.
- **Every page may run the idp's own scripts**: the policy `script-src 'self'` (never inline) now
  applies to every page, not only to the nine that carried a page script. The switch needs a small
  script, `/static/scheme.js`, in every page's `<head>`.
- **`idp.css` honours a stored choice**: every dark block now also applies under
  `:root[data-theme="dark"]`, and the system's dark setting applies only while no light choice is
  stored.

- **A slight shadow under the top bar in the light scheme**, on the sign-in pages and in both apps
  (owner's request while trying the switch); none in the dark scheme, where the bar is already set
  apart by its darker surface.

Without scripts nothing changes from today: the pages follow the system, and the switch stays hidden.
