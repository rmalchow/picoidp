# Built-in application logos

The `*.svg` files in this directory are generated; do not edit them by hand. Every logo's source,
licence, author and, where its licence asks for it, licence text are recorded in `logos.json`, and the
running idp shows them at `/attributions`.

**Trademarks**: The marks are trademarks of their respective owners. Their use here identifies the
applications and implies no endorsement.

**Licence rule**: a mark is taken under any licence the generator knows (CC0, Unlicense, CC BY and CC
BY-SA in any version, CC BY-ND, MIT, ISC, BSD-2/3-Clause, Apache-2.0, MPL-2.0, the GPL family), except a
non-commercial one; an unknown id fails the run. A mark under its owner's own terms is recorded as
`LicenseRef-custom` with the URL of those terms in `terms`, and only when the terms permit showing it to
identify the application. A mark whose terms forbid altering it is marked `"unaltered": true` and drawn
exactly as its source renders, never recoloured or scaled.

## Adding a mark

- **From Simple Icons** (the release pinned as `simple_icons`): add `{ "name": "<slug>", "origin":
  "simple-icons" }` to `logos.json`, plus `author` (and `notice`, `unaltered`) when its licence asks for
  them. The generator fills in `title`, `source`, `upstream`, `license` and `terms` from the release.
- **From a project's own file**: clean the file into `marks/<name>.svg`: a root `<svg viewBox>` with only
  `<path>` and `<g>` elements carrying `d`, `fill`, `fill-rule`, `clip-rule` and `transform`, the
  upstream colours kept; no style, script or reference. The one exception: a mark marked `unaltered` may
  hold one `<image>` whose `href` is a base64 `data:image/png`, `jpeg` or `webp` URI (the drawn file at
  most 48 KiB; every other one at most 32 KiB). Then add a `"origin": "manual"` entry with `name`,
  `title`, `source` (the upstream file at a commit, never a branch), `license`, `author`, `notice` (the
  upstream licence file verbatim, where the licence asks for it), `terms`/`unaltered` where they apply.
- `"scale": 0.8` draws a mark that crowds the disc's rim smaller; never on an `unaltered` entry.

The licence texts in `licenses/` (those a logo's licence asks to accompany it: Apache-2.0 and the GPL
family) are verbatim from SPDX `license-list-data` v3.29.0 (`text/<id>.txt`; the `-only` and
`-or-later` ids share one file).

## Regenerating

From the repository root:

```sh
node frontend/scripts/app-logos.mjs
```

It checks every entry, rewrites every `*.svg` here, `logos.json` (sorted, Simple Icons fields filled)
and `frontend/projects/admin/src/app/app-logos.ts`, the picker's list; on any failure it writes nothing.
