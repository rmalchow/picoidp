## Why

PicoIDP's documentation lives in two folders, `docs/users/` (the user guide) and `docs/admin/` (the administrator guide). Each page carries a block of settings at its top, the front matter, and the menu order comes from numbers in those blocks. The layout works, but it differs from how picogit, the owner's git server, does its documentation, and the two projects are maintained by the same person. The owner asked for the same arrangement in both:

1. The Markdown files sit in one folder, `docs/users/`, and read well as they are in any git server. A git server shows the file `README.md` when a folder is opened, so the menu has to be written in that file.
2. The files are built into a website, which the binary serves under `/docs/`.
3. The website has a top bar with the name and a way back to the application, and a menu beside the text. On a narrow screen the menu folds into one control.
4. Pictures are shown where they help: a sign-in page, an admin form, a picture of a permission table. Each picture is listed in one file, so that the list shows what each picture is for.

Concretely, a reader who opens `docs/users/signing-in.md` in a git server today sees a block of `title:`, `description:` and `order:` lines before the text. In picogit the same file begins with `# First steps`, and nothing else. The reader sees the same text in the git server and on the website.

## What it looks like

After this change the folder holds one flat list of pages, no sub-folders except `images/`:

```
docs/users/
  README.md              the menu: two groups, one line per page
  overview.md            what PicoIDP is                    (was users/overview.md)
  signing-in.md          Signing in and My profile          (was users/signing-in.md)
  run-overview.md        Running PicoIDP                    (was admin/overview.md)
  installation.md        Installation                       (was admin/installation.md)
  ...
  images/
    signin.webp          a screenshot, shown by signing-in.md
    overview-idp.webp    a drawing, shown by overview.md
```

A link that today reads `[Permissions](/docs/users/permissions/#principals)` reads `[Permissions](permissions.md#principals)`. In a git server that link opens the file beside the page and jumps to the heading `## Principals`. On the website the build rewrites it to `/docs/permissions/#principals`, and fails if that heading does not exist.

The menu is the list in `README.md`:

```markdown
## Using PicoIDP

- [Signing in and My profile](signing-in.md): passwords, two-step sign-in, passkeys and sessions
```

The website takes the group names, the order and the titles from this list. The text after the colon is the description shown beside the title on the website's start page, and in the git server it is the one line that tells a reader what the page is for. Nothing is stored twice, so the menu cannot differ from the pages.

Before and after, a reader of the website sees this (abridged):

```
Before                                   After
/docs/                                   /docs/
  Overview                                 PicoIDP  Documentation        Open PicoIDP
  User guide  (expands to 12 pages)        ----------------------------------------------
  Admin guide (expands to 10 pages)        Overview            Signing in and My profile
                                           Using PicoIDP       ...text of the page...
                                             Overview
                                             Concepts
                                             ...
                                           Running PicoIDP
                                             Overview
                                             Installation
```

The two guides become two groups of one list. The text of the pages changes in three ways only: the first lines, the links, and the pictures that are placed where they help.

## What Changes

- **The files.** `docs/users/` gets the ten pages of `docs/admin/` as well, so that it holds all 22 (one of them, the administrator overview, is renamed to `run-overview.md` because `overview.md` is taken). The front matter is removed from every page; the first line of each becomes `# <title>`. `docs/admin/` is removed.
- **The links.** Every link between pages becomes a relative link to a file, with the heading after `#` where there was one. Links to the outside stay as they are.
- **The menu.** `docs/users/README.md` gets the list of pages in two groups, "Using PicoIDP" and "Running PicoIDP". It also gets a short introduction. The website's start page is this file.
- **The drawings.** The thirteen SVG diagrams become WebP pictures in `docs/users/images/`. The SVG sources move to `docs/site/drawings/`, outside the website, so that they can still be edited.
- **The screenshots.** Four of the six screenshots in `docs/screenshots/` are copied to `docs/users/images/`, resized, and placed in the pages where they show what the text describes. The six originals stay in `docs/screenshots/`, because the root `README.md` shows them. They were taken on 4 December 2026. The other two show the sign-in page as it was before the username step; they contradict the text, so they are not used. Retaking the sign-in pictures and the four others is needed before the next release (see Risks).
- **The website.** `docs/site/` keeps its Astro project, and is reworked to read the flat folder: one collection, the menu from `README.md`, a top bar with a link back to the application, and a checker in the build that names every mistake it finds.
- **The description of the documentation.** `docs/development.md` (the section on the documentation site), the README and the platform specification change with it.

Nothing changes in the server. It serves the built website under `/docs/` exactly as before, with the same security policy, and the page addresses in the server's tests are fixtures of their own.

## Impact

- **Addresses change.** `/docs/users/signing-in/` becomes `/docs/signing-in/`, and `/docs/admin/mail/` becomes `/docs/mail/`. Old addresses answer 404. Nothing inside PicoIDP links to a page below `/docs/` other than `/docs/` itself (the console's and the profile's links), so the programs keep working. Links from outside, such as a bookmark or a chat message, break. *Rejected:* redirects from the old addresses. They would be a second table of pages to keep true, and the server would need code for them; the owner has said that when in doubt, leave it out.
- **The pictures in the program grow.** The four screenshots are 1920 pixels wide. They are shrunk to 1280 pixels before they are stored, which keeps the website well below the limit of 3 MB that the build checks.
- **Editing.** An author works on a page as a file, in any editor or in a git server. The website is built only when someone asks for it: `development/dev docs` or the release build.

## Rejected alternatives

- **Keeping two folders, `users/` and `admin/`.** The menu would still need two sources of order, and a page for administrators could not sit next to the page it refers to. Picogit's way keeps one list.
- **A separate menu file, `docs/users/menu.yml`.** It would be the second place where the list of pages lives. The README already needs to name every page for a reader of the git server, so it is written once, there.
- **Keeping the SVG drawings as they are.** They render on the website, but picogit stores drawings as pictures in WebP or PNG, because a picture from an SVG file can carry programs. Keeping one convention for both projects was the point of the change.
- **Retaking the screenshots now.** That needs the development stack running with test data, and a command that repeats it. This change reuses the four existing screenshots that still match their pages, marks them as dated, and leaves the two that do not match out; a command that takes them again is a separate change.

## Risks

- **Stale screenshots.** The admin app may have changed since 4 December 2026 in small ways (labels, the sidebar), and the sign-in page has changed in a way that made two pictures wrong. → The pictures that remain are listed in `docs/site/shots.json` with their date; retaking them, and the two left out, is the first item of the release checklist.
- **Broken links after the move.** Some twenty-odd links could be missed. → The build checks every link to a page or a heading, so a missed link fails the build and is named.
- **A page that stops being true.** Documentation that is not true is worse than none. → Each page is checked against the running program when it is changed; this change moves text and does not rewrite it.
