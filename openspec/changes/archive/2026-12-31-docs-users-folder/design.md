## Context

The documentation is Markdown, one file per page, turned into a website at build time. **Markdown** is plain text with a few marks: `# ` makes a heading, `**` makes bold, `| a | b |` lines make a table, `![alt](file.webp)` shows a picture. **Astro** is the program that turns those files into web pages; PicoIDP already uses it, pinned at one version in `docs/site/package.json`. The build writes the pages to `backend/internal/docs/dist/site/`, and the binary embeds that folder and serves it under `/docs/` (openspec `docs-site`, archived; its rules are in the platform specification).

The owner's git server, picogit, does the same job with a flatter arrangement, and the two projects should look the same to the person who maintains them. The table below is what changes, with the numbers for this repository on 31 December 2026.

| | today in picoidp | after this change | picogit |
|---|---|---|---|
| Folders of pages | `docs/users/` and `docs/admin/` | `docs/users/` only | `docs/users/` only |
| Top of each file | a block between `---` lines (**front matter**: settings read by the build, here `title`, `description`, `order`) | nothing; the first line is `# <title>` | nothing |
| Menu | from `order:` in the front matter of every file | from the list in `README.md` | from the list in `README.md` |
| Links between pages | `/docs/users/signing-in/#remember-me`, the website's address | `signing-in.md#remember-me`, the file beside it | the same as after |
| Drawings | SVG beside the page | WebP in `images/`; SVG sources outside the site | WebP or PNG in `images/` |
| Screenshots | six in `docs/screenshots/`, placed in no page | four resized copies in `images/`, placed in pages, listed in `shots.json` (two left out, see decision 6); the six originals stay for the root `README.md` | `shots.json` lists each picture with what it shows |
| Top bar | the name, "Documentation" | the name, "Documentation", and "Open PicoIDP" back to the application | "Open picogit" |

Why the files must read well without the website: a git server (picogit, Forgejo, any other) shows `README.md` when a folder is opened, and shows each `.md` file as text with its headings, tables and pictures. A block of `title:` lines at the top is clutter there. A link `/docs/users/signing-in/` leads nowhere there, whereas `signing-in.md` opens the file beside the reader.

## Decisions

### 1. The files

- **Flat.** Every page is `docs/users/<name>.md`, pictures are `docs/users/images/<name>.webp`. A name uses `a-z`, `0-9` and `-` only.
- **The first line is the title**: `# Signing in and My profile`. The website shows it as the page's heading and as its entry in the menu. A page has one `#` heading, the title; body headings start at `##`.
- **No front matter.** The description is the text after the colon in `README.md`. *Rejected:* keeping front matter for the description only. It would be the second place a page's facts live, and the git server would still show it.
- **Plain Markdown.** Tables, fenced code, lists, pictures, links. No HTML, except in code. Anything the build must see in a page is in Markdown.
- **The menu is `README.md`.** Its `##` headings are the groups, its list entries the pages. Example, from the new file:

```markdown
## Running PicoIDP

- [Installation](installation.md): the first start, up to the first administrator's sign-in
- [Mail](mail.md): how sign-in codes leave the server, and what to do when they do not arrive
```

  On the website the group title becomes a heading of the menu, the link's text its entry, and the text after the colon the description on the start page. The build reads the order from the file, so reordering is an edit of one file.

- **Introduction in `README.md`.** Two or three sentences, then the menu. The overview page (`overview.md`) is the first entry of the first group, so the introduction does not repeat it.

### 2. The renames

Only one page changes its name, because two pages would otherwise share `overview.md`:

| Was | Becomes | Title |
|---|---|---|
| `docs/users/overview.md` | `overview.md` | Overview |
| `docs/admin/overview.md` | `run-overview.md` | Running PicoIDP |

The other 21 pages keep their names. Within the admin guide a name clash is not possible, and between the two guides only `overview` clashes.

No title names its guide. "Running PicoIDP" is the name of a group in the menu, not a word every title in it must repeat.

### 3. Links

A link to another page is a link to its file:

| Written today | Written after |
|---|---|
| `[Permissions](/docs/users/permissions/)` | `[Permissions](permissions.md)` |
| `[Remember me](/docs/users/signing-in/#remember-me)` | `[Remember me](signing-in.md#remember-me)` |
| `[Troubleshooting](/docs/admin/troubleshooting/)` | `[Troubleshooting](troubleshooting.md)` |
| `[the admin guide](/docs/admin/)` | `[Running PicoIDP](run-overview.md)` |
| `[Overview](/docs/users/)` | `[PicoIDP documentation](README.md)` |
| `(#remember-me)` in the same page | unchanged |
| `(https://cloudnative-pg.io/…)` | unchanged |

The heading after `#` is the GitHub-style slug of the heading text: `## Remember me` becomes `#remember-me`. The build checks each one against the headings of the target page, as it does today.

*Rejected:* writing `/docs/…` links in the files and having the build rewrite them for the git server. That is the reverse of what the file must do: a reader of the git server would see links that do not work.

### 4. Addresses

A page is `/docs/<name>/`: `/docs/signing-in/`, `/docs/mail/`. The old addresses `/docs/users/<name>/` and `/docs/admin/<name>/` answer 404 with the site's not-found page, as any unknown address does. The start page stays at `/docs/`, `/docs` still redirects there.

The renamed admin overview answers at `/docs/run-overview/`. There is no page at `/docs/admin/`.

There is no table of redirects (see the proposal). An address that moved is found from the menu.

### 5. Pictures

- **Where.** `docs/users/images/`. The build copies each picture the pages show; a picture that no page shows fails the build.
- **Naming.** `<page>-<what>.webp`, the page being the one the picture was made for (`permissions-access-dark.webp` for `permissions.md`). A name is never reused for another picture.
- **Alt text.** Every picture has a description that says what it shows, for a reader who cannot see it. The build fails on an empty one.
- **Drawings and screenshots.** Both are WebP. A drawing is a diagram: its entry in `shots.json` says `"drawn": true`. In dark mode the website turns a drawing over, so that its white background becomes dark and its lines stay readable (as today); a screenshot is shown as it was taken. The build adds a class to a drawing's picture, and `docs.css` applies the turn to that class only.

  The class is put on by the build, not by the author, so an author cannot forget it. The build finds the drawings through the name the built file keeps (`overview-idp.<hash>.webp`), and fails if a drawing's file cannot be found under that name, so that a change of Astro's naming is caught and not silently wrong.

- **The list.** `docs/site/shots.json` describes every picture. The build fails when a picture is missing from the list, or when the list names a file that does not exist:

```json
{ "file": "signin.webp", "shows": "the sign-in page, with the username and password fields and the passkey button", "taken": "2026-12-04", "width": 1280 }
{ "file": "overview-idp.webp", "shows": "the pieces of the idp: browser, sign-in pages, My profile, admin app and the applications", "drawn": true, "width": 1280 }
```

  `taken` is the date of the screenshot. A screenshot older than the last change to the admin app or to the sign-in pages is a review item for the release, not a build failure, since the build cannot know what a screenshot shows.

- **Size.** Screenshots were taken at 1920 pixels wide; they are stored at 1280 pixels, WebP, quality 85, because the site has a limit of 3 MB for everything it contains. Drawings are stored at 1280 pixels wide, or at their SVG width when that is smaller. The conversion is done once, by hand, with `magick` and `cwebp`, and the result is committed. The website does not convert pictures.

- **The SVG sources** go to `docs/site/drawings/`. They are not part of the website, not checked by the build, and the README of that folder says how a drawing becomes a WebP file.

*Rejected:* a command that takes the screenshots again from a running stack. It would be the right tool for the release checklist, and it needs a container with a browser, a test directory and a stand-in identity provider. That is a change of its own (picogit's `docs-shots` is the model).

*Rejected:* keeping SVG drawings on the website. The build must be able to find a picture by its file name; SVG files carry their own text and programs, and picogit's rule is that they are not shown.

### 6. Placement of the screenshots

Each picture goes into the page that describes what it shows, next to the paragraph it helps. The four screenshots that match their text, and their pages:

| Picture | Page | Why there |
|---|---|---|
| `signing-in-profile.webp` | `signing-in.md` | My profile on the Security tab, where two-step sign-in is set up and sessions are ended |
| `admin-app-user.webp` | `admin-app.md` | a user's page: the identity and account fields, above the tabs' contents |
| `applications-client.webp` | `applications.md` | a client's Attributes tab: the URLs, the grant types and the groups claim |
| `permissions-access-dark.webp` | `permissions.md` | the Access tab of a user, the inherited entries marked with their folder |

Two screenshots of the sign-in page were left out. The current sign-in page asks for the username, then (after **Continue**) for the password; `signing-in.md` describes exactly that. The two screenshots show the older single page with both fields, so a reader would see a page that does not exist. They are not copied into `docs/users/images/`; their originals stay in `docs/screenshots/`, which the root `README.md` shows. The retake must bring these back: a sign-in page, and the sign-in page of an application with its own theme, which `theming.md` described with a picture. That picture was removed for the same reason.

The table lists screenshots only. Drawings stay where the text already shows them (for example the five example setups in `example-setups.md`). The rule is the picogit rule: a picture goes where it saves a paragraph of description, not for decoration.

### 7. The website

`docs/site/` keeps its Astro project and its one dependency. What changes:

- **One collection.** `src/content.config.ts` reads `../users/*.md` as `users`. There is no schema, since there is no front matter. The title comes from the first heading, the menu from `README.md`.
- **The menu** is read from `README.md` by `check.mjs` (a function `menuOf`, which the build and the tests share). The start page is `README.md`, and the other pages use `[page].astro`. `sections.ts` goes away.
- **The top bar.** The brand mark and the name "PicoIDP" with "Documentation" beside it, and at the right an "Open PicoIDP" link to `/`, the application. Below 48 rem the menu sits in a disclosure, "All pages", above the text; wider, it is a column beside the text, with the current page marked.
- **The build's checks** are the table of decision 8. They run in the build (`astro:build:done`), list every mistake, and remove the output when there is one, so that the next server does not embed a broken site.
- **Alignment.** A table's alignment is written as `style="text-align: …"` by the Markdown renderer, which the policy blocks. The build turns it into `class="align-…"`, as it does today.

The site has no script, no inline style and no form. The check of the build output, `frontend/scripts/check.sh`, stays as it is.

### 8. What the build checks

| Mistake | Found by |
|---|---|
| a file name outside `a-z`, `0-9`, `-` | the build |
| a page whose first line is not `# …` | the build |
| a page in `README.md` that does not exist, or a page twice in the menu | the build |
| a page that exists but is not in the menu | the build |
| a link to a page that does not exist, or to a heading that is not on it | the build, in the built pages |
| a picture that is named and missing; a picture that no page shows; a picture that is not in `shots.json`, or the other way round | the build |
| a picture without a description | the build |
| HTML in a page, outside code; a block at the top of a file | the build |
| a picture from another place than `images/` | the build, in the built page |
| a `style` attribute or a script in a built page | the build, and `frontend/scripts/check.sh` |
| a symbolic link in `docs/users/`, which could bring any file of the computer into the website | the build |
| website larger than 3 MB | the build |
| a sentence that is no longer true | nobody but a reader; each change names the page it touches |

The check of the menu and of the links is written as functions in `docs/site/check.mjs`, with tests in `docs/site/test/`, which run with `npm test`.

### 9. What does not change

- The server, its routes, its policy and its embedding (`backend/internal/docs`). The server tests use a fixture site of their own.
- The dependency, `astro`, pinned in `docs/site/package.json` and `package-lock.json`.
- The Dockerfile and the release build: they build the site and embed it as before.
- The content of the pages, beyond the first line, the links and the pictures.

## Risks / Trade-offs

- **Screenshots that show an older admin app.** → They are dated in `shots.json`; retaking them is an item of the release checklist (`RELEASING.md`), and a separate change.
- **A page that is no longer true.** The move does not rewrite text, and nothing here changes what the program does.
- **Astro keeps a picture's name in the built file.** The build relies on it to find drawings (decision 5). → The build fails when the name is not found, rather than leaving a drawing without its turn in dark mode.
- **Old addresses break.** → Named in the proposal as a consequence; nothing inside PicoIDP links to them.

## Migration Plan

1. Move the files with `git mv`, so that the history of each page follows it.
2. Remove the front matter, put `# <title>` in, rewrite the links, place the pictures.
3. Convert the drawings and the screenshots.
4. Write `README.md`, `shots.json`, `check.mjs` and the site.
5. Build, test, and check the links by hand in a browser.
6. Archive the change and sync its delta into `openspec/specs/platform/spec.md`.

To take it back: restore `docs/admin/` and the front matter from git history. Nothing else depends on the layout.
