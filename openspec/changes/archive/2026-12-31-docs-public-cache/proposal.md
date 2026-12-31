## Why

The documentation has so far lived in `docs/users/`, next to a second, admin-only folder that is now gone. The
admin pages are written for the people who self-host PicoIDP, so they are as public as the rest. Keeping them in
a folder called `users` misdescribes them, and the apps site (picoapps) asks for one folder per app with the
public docs in it: `docs/public/`. The site copies that folder out of the repository, so its name is part of an
agreement between two projects, not a detail of this one.

The apps site also asks for two cache rules. Today every documentation page is answered `no-cache`, which means a
browser asks the server again on every visit. A short cache (`max-age=900`, 15 minutes) lets a browser reuse a
page it has just read, and the server answers from memory less often. The files whose names carry a content hash
(Astro writes them under `_astro/`, for example `_astro/Page.D2kq9x1a.css`) already have the year-long cache;
they stay as they are.

## What changes

- The Markdown sources move from `docs/users/` to `docs/public/`. Nothing else in the folder changes. The web
  addresses do not change: a page `docs/public/passkeys.md` is still served at `/docs/passkeys/`, because the
  address comes from the file name, not from the folder.
- Pages of the documentation (the overview, every page, the not-found page) are answered with
  `Cache-Control: public, max-age=900`, instead of `no-cache`.
- Pages that the application itself serves (sign-in, the profile and admin apps) are not changed. Their content
  depends on the signed-in user, so a shared cache could show one person another's state.
- The binary keeps only the structure of the embedded folder in memory, and reads a file's content from the
  embedded filesystem when a request needs it. This is how it already works; the specification now says so.

## Worked example

A reader opens `/docs/passkeys/` at 10:00 and again at 10:10. Before: the browser asks the server both times, and
gets the page each time. After: the second visit is answered from the browser's own cache, with no request to the
binary, because the first answer said it stays fresh for 900 seconds. At 10:16 the browser asks again. The
stylesheet link inside the page, `/docs/_astro/Page.D2kq9x1a.css`, is never asked again for a year, because its
name changes whenever its content does.

## Rejected

- **Cache the application's own pages too.** The request from picoapps names "pages the app serves itself"
  and the owner narrowed it to the documentation. The sign-in and profile pages show per-user state, so a shared
  cache could show the wrong one. They keep `no-cache`.
- **Keep `docs/users/` and only rename the admin folder.** There is no admin folder left to rename, and the
  admin pages are public, so both groups go to `docs/public/`.
- **Put the cache time in the configuration.** One fixed value for the documentation is enough; a setting would
  be one more thing to get wrong for no gain.
