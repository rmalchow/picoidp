## Why

"Pixel-perfect" is a claim that a person has to re-check by eye after every change. The shared UI
(`openspec/specs/shared-ui/spec.md`) is about to move parts of the picoidp look out of the apps and the sign-in pages
into `shared-ui/`. Each of those moves has to change nothing a user can see, and nobody can prove that by reading
the diff of a stylesheet.

This change adds the check first, before any screen moves. Its idea is a **screenshot check**: a program opens a
page in a real browser, takes a picture of it (a **screenshot**), and compares the picture with a **baseline**, an
earlier picture that was accepted as correct. If the two differ, the check fails and shows which picture moved.

A worked example, with the real paths this change adds:

- `shared-ui/reference/index.html` is a page that shows every shared component (buttons, chips, cards, menus, tabs,
  forms) with fixed text and fixed sizes, so that its look depends only on the stylesheets in `shared-ui/styles/`.
- The check opens that page at 320, 768 and 1280 px wide, once in the light theme and once in the dark theme. That is
  six pictures, for example `development/reference-shots/baseline/light-768.png`.
- A later change edits the button rule in `shared-ui/styles/forms.css` (the `.kit-btn.primary` background, say) and
  changes its colour by accident. The check renders the page again. The `dark-1280.png` picture no longer matches
  `development/reference-shots/baseline/dark-1280.png`, so `development/dev ui-check` fails and names that file. The
  developer either fixes the rule, or, when the change is meant to change the look, regenerates the baselines on
  purpose with `development/dev ui-check --update-baseline`, and the new PNG files then show up in the diff of that change.

The reference page is the first target because it is a static file: it needs no running server, no database and no
sign-in. The check of the apps and the sign-in pages (which need the full local stack) is a later step, named in the
open items below.

## What Changes

- **The reference page renders every shared component.** `shared-ui/reference/index.html` replaces the skeleton from
  S1. It has one section per stylesheet in `shared-ui/styles/` (`tokens.css` colours, `base.css` type and cards,
  `forms.css` buttons and fields, `lists.css` chips, rows and pills, `menu.css` menus and segmented controls,
  `tabs.css` tabs). Every section holds fixed text and fixed data, so the picture never depends on the time, a user or
  a server.
- **A screenshot tool.** `development/reference-shots/shots.py` opens the page in a headless browser (Chromium
  without a window, driven by Playwright, the Python library that controls browsers), at the three widths and the two
  themes, and writes the six pictures to `development/.cache/reference-shots/out/`. Playwright is the library; Chromium
  is the browser it drives.
- **A container for the browser.** `development/reference-shots/Dockerfile` builds the image the tool runs in. It starts
  from Playwright's own Python image (the browser and the library, at one pinned version, `1.66.0`) and adds nothing else.
  The browser is then the same in every checkout, which is what makes a byte-for-byte comparison meaningful.
- **Baselines.** `development/reference-shots/baseline/` holds the six accepted pictures, committed as PNG files. The
  tool compares each new picture with the file of the same name and fails when the bytes differ.
- **`development/dev ui-check`** runs the tool after the existing `frontend/scripts/check.sh`. A difference fails the run
  and names each changed picture. `development/dev ui-check --update-baseline` rewrites the baseline on purpose.

## Rejected

- **A screenshot tool on the host, with a Chromium installed on the developer's machine.** Each machine would have its
  own fonts and its own Chromium version, so the same page would render with different pixels on two machines, and the
  baseline would be a record of one machine. The container pins the browser and the fonts, so the baseline is the same
  everywhere. The picogit sibling project already made this choice for its visual check, for the same reason, and its
  approach is reused here without its branding or its page list.
- **Rendering the whole app instead of the reference page, for this change.** The apps need the Traefik router, the Go
  server, a database, a signed-in user and the sign-in pages. That takes minutes to start and fails for reasons that
  have nothing to do with styles. A page that is a file has none of these moving parts. The apps join the check when
  their own changes need it (see the open items).
- **A pixel tolerance, or a perceptual diff library.** A tolerance would let a small colour change pass unnoticed, which
  is exactly what the check exists to catch. An exact byte comparison needs no image library and no threshold to tune.
  The price is that any rendering change, even a harmless one, makes the check fail, and the baseline must then be
  regenerated on purpose. That is the intended behaviour: the regeneration is visible in review.
- **Storing the baselines in `shared-ui/`.** The boundary check (`frontend/scripts/check-shared-ui.mjs`) reads the files
  under `shared-ui/` and must stay free of anything that is not shared code. Pictures belong with the tool that makes
  them, in `development/`.

## Open items

- **The apps and the sign-in pages are not in the baseline yet.** They need the local stack (`development/dev up`:
  Traefik, the Go binary, a database, the seeded sample accounts). This environment cannot start that stack, so the
  baseline covers the reference page only. The owner decides when the stack check joins; the tool is written so that a
  second list of pages can be added beside the first.

## Terms

- **Baseline**: the set of pictures that were accepted as correct. A check passes when a new picture is byte-for-byte the
  same as the baseline picture of that name.
- **Snapshot** and **screenshot**: the same thing here, a picture of a page as a browser draws it, written to a file.
- **Headless browser**: a browser without a window, which a program drives. It draws pages exactly as a window would.
- **Playwright**: a library that starts a browser and controls it from code (open a page, set its width, take a picture).
- **Docker image**: a packaged, read-only set of files (an operating system part, a browser, a library) from which a
  container, an isolated process, is started. The same image gives the same result on every machine.
- **Data attribute theme**: the light or dark look is chosen by an attribute on the `<html>` element, `data-theme="dark"`.
  `shared-ui/styles/tokens.css` reads that attribute.
- **Byte-for-byte**: two files are equal only when every byte of them is the same. A PNG with one pixel changed is a
  different file.
