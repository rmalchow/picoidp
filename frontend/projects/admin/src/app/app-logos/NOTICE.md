# Application logo catalogue

The admin app offers these logos for picking a client's logo; a picked logo is drawn as a 256×256 PNG and
uploaded like any other image. Each logo is kept here in its final form, `svg/<name>.svg`: the mark on a
white disc, simplified once when it was added. Nothing regenerates them; do not edit them by hand.

Every logo's source, licence, author and, where its licence asks for it, licence text are recorded in
`logos.json`; the admin app's build carries them as `/admin/app-logo-credits.html`, which `/attributions`
links.

**Trademarks**: The marks are trademarks of their respective owners. Their use here identifies the
applications and implies no endorsement.

**Licence rule**: a mark is taken under any licence the script knows (CC0, Unlicense, CC BY and CC BY-SA
in any version, MIT, ISC, BSD-2/3-Clause, Apache-2.0, MPL-2.0, the GPL family), except a non-commercial
one; an unknown id fails the run. A mark under its owner's own terms is recorded as `LicenseRef-custom`
with the URL of those terms in `terms`, and only when showing it to identify the application is
permitted. Every logo is plain shapes: no image, style, script or reference.

## Adding a mark

- **From Simple Icons** (the release pinned as `simple_icons`): add `{ "name": "<slug>", "origin":
  "simple-icons" }` to `logos.json`, plus `author` (and `notice`) when its licence asks for them. The
  script fills in `title`, `source`, `upstream`, `license` and `terms` from the release.
- **From a project's own file**: clean the file into `marks/<name>.svg`: a root `<svg viewBox>` with only
  `<path>` and `<g>` elements carrying `d`, `fill`, `fill-rule`, `clip-rule` and `transform`, the upstream
  colours kept. Then add a `"origin": "manual"` entry with `name`, `title`, `source` (the upstream file at
  a commit, never a branch), `license`, `author`, `notice` (the upstream licence file verbatim, where the
  licence asks for it), `terms` where it applies, and `attribution` for the credit's wording.
- `"scale": 0.8` draws a mark that crowds the disc's rim smaller.

Then, from the repository root:

```sh
node frontend/scripts/app-logos.mjs                 # most marks
node frontend/scripts/app-logos.mjs --precision 2   # a detailed mark (fine lines, small text)
```

It checks every entry, draws only the marks without a file in `svg/`, simplifies each with svgo at one
decimal (two with `--precision 2`, or when svgo fails), and rewrites `logos.json`, `catalogue.ts` and
`../../../public/app-logo-credits.html`; on any failure it writes nothing. Look at the new logo next to
its source before committing: a detailed mark that lost its fine lines is re-added with `--precision 2`
(delete its `svg/` file first).

The licence texts in `licenses/` (those a logo's licence asks to accompany it: Apache-2.0 and the GPL
family) are verbatim from SPDX `license-list-data` v3.29.0 (`text/<id>.txt`; the `-only` and `-or-later`
ids share one file).
