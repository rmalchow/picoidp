# Design: reference-screenshots

This file records the decisions a reviewer would ask about. The reasons for the change as a whole, and the options
that were rejected, are in `proposal.md`.

## Decision 1: where the tool, the image and the baselines live

The tool is `development/reference-shots/shots.py`, the image is `development/reference-shots/Dockerfile`, and the
accepted pictures are `development/reference-shots/baseline/*.png`. The picture output of a run goes to
`development/reference-shots/out/`, which is git-ignored.

Worked example. A run writes these paths, and only the first two are committed:

| Path | Committed | Content |
|---|---|---|
| `development/reference-shots/shots.py` | yes | the tool |
| `development/reference-shots/baseline/light-320.png` | yes | accepted picture, light theme, 320 px |
| `development/reference-shots/out/dark-1280.png` | no | the picture of the current run, written on every run |

Why under `development/` and not `shared-ui/`: the boundary check reads every file under `shared-ui/`, and the folder
is meant to be copied out as one unit later. A tool and PNG files there would travel with it for no reason. The
`development/` folder already holds the local stack, and the tool needs the same Docker entry point as the other
development commands.

## Decision 2: one image, pinned to the Playwright version

The image starts from `mcr.microsoft.com/playwright/python:v1.66.0-noble` and runs `pip install playwright==1.66.0`
on top. The image tag, the pip version and the base tag are set in one place, the `Dockerfile`, and carry the same
version number, so the Python library and the browser it drives can never differ. When the tag is bumped, the
baseline is regenerated in the same change, because the browser's drawing can change between versions.

The picogit sibling uses the same base and the same pinning rule. Its image is not reused: its tag belongs to another
repository, and a picoidp check should not stop working because a sibling project rebuilt its image.

## Decision 3: the image is built by `development/dev` when missing

`development/dev ui-check` checks `docker image inspect idp-reference-shots:1.66.0-1` and builds the image from
`development/reference-shots/` when it is absent, as it already does for `idp-go-dev`. The `-1` suffix is bumped when
the Dockerfile changes, the same rule the go-dev image uses (`development/dev` comment "Bump the tag when ...").

## Decision 4: exact byte comparison, no tolerance

Each new picture is compared with the baseline file of the same name by its bytes. A file that differs in any byte
fails. The alternative, a pixel comparison with a tolerance, would need an image library in the image and a threshold
chosen by feel. Inside one pinned image the same page draws the same bytes, so exact equality is achievable; the
check's value is that it refuses any change at all unless the baseline is regenerated on purpose.

Worked example: the `.kit-btn.primary` background changes from the blue of `--color-primary-fill` to a slightly
different blue. The `light-768.png` bytes change, the run prints `changed: light-768.png`, and the run exits with 1.

## Decision 5: regeneration is an explicit flag

`development/dev ui-check --update-baseline` runs the same tool with `--update-baseline`, which writes the six pictures
into `development/reference-shots/baseline/`. Without the flag the tool never writes to the baseline folder. A missing
baseline file is a failure, not a silent pass, with the message "no baseline for light-320.png: run ui-check
--update-baseline once and commit the result". The flag is the only way the baseline changes, so a review of the
change shows the new PNG files in the diff.

## Decision 6: the reference page is the only target now

The tool's list of targets holds one entry, the reference page at `file:///src/shared-ui/reference/index.html` (the
repository is mounted read-only at `/src`). The apps and the sign-in pages need the local stack, which this change does
not start. The list is a plain table in `shots.py`, so a second table for the stack's pages can be added later
without changing the comparison code. This is recorded as an open item in `proposal.md` and `tasks.md`.

## Decision 7: which components the reference page shows

The page shows every component that is plain HTML and CSS in `shared-ui/styles/`: the colour tokens, the typography
and cards in `base.css`, the buttons, fields and form layout in `forms.css`, the chips, rows, pills and lists in
`lists.css`, the menus and segmented controls in `menu.css`, and the tabs in `tabs.css`.

Not shown: the top bar (`.bar-dark`, `.bar-accent` in `base.css`) and every selector that styles an element named by an
Angular component (`idp-icon`, `idp-avatar`, `idp-chip`, `idp-brand`, `idp-app-logo`). Those components still live in
`frontend/projects/kit/`, and they move with their own changes. The page shows what the stylesheets style today, and
each later move adds its component to the page in the same change, so the check covers the move.

## Decision 8: fixed data and fixed fonts

The page has no script, no date, no random value and no network request. Its text is fixed in the HTML. Fonts are the
ones the image ships, so `font-family` falls through to the same system face everywhere. Animations are switched off for
the capture (`animations="disabled"`, Playwright's option for finished transitions), and the caret is hidden.

## Decision 9: the theme is set before the capture

The dark theme is `<html data-theme="dark">`, as `shared-ui/styles/tokens.css` reads it. The tool sets the attribute
after the page loads, waits for `document.fonts.ready`, and then captures. The light theme sets `data-theme="light"`
explicitly, so the result never depends on the browser's own colour scheme.

## Decision 10: ui-check order

The screenshot check runs after `frontend/scripts/check.sh` and only when that succeeded. The frontend script needs the
`profile-ui` container and the shared `node_modules`; the screenshot check needs only Docker and the repository, so it
runs on the host after the container exits. A failure in the screenshot check does not hide a failure in the frontend
check, because the frontend check runs first and its exit code stops the command.
