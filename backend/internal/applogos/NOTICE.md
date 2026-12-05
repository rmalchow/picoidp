# Built-in application logos

The `*.svg` files in this directory are generated; do not edit them by hand.

- **Source**: Simple Icons, https://simpleicons.org, npm package `simple-icons` 16.39.0. Each file is
  one mark's path unchanged, in its Simple Icons brand colour (black where that colour has a contrast
  below 1.5:1 against white), centred on a white disc.
- **Licence**: CC0 1.0 Universal (public domain dedication). Only marks that release offers under CC0
  are taken; the generator refuses any other.
- **Trademarks**: The marks are trademarks of their respective owners. Their use here identifies the
  applications and implies no endorsement.

To regenerate (for example after changing the list of names or the pinned version), run from the
repository root:

```sh
node frontend/scripts/app-logos.mjs
```

It rewrites every `*.svg` here and `frontend/projects/admin/src/app/app-logos.ts`, the picker's list.
