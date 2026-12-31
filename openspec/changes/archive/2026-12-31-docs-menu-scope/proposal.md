## Why

The requirement "Documentation content" says that every Markdown file of `docs/users/` must be named in the menu, `README.md`. That is wrong for one file: `README.md` is the menu, so it cannot name itself, and a reader of the spec who checks the rule literally would conclude that the build must fail on every checkout. The checker (`docs/site/check.mjs`) already exempts `README.md`, and the build passes. The spec must say what the code does.

## What Changes

- The requirement says "every other Markdown file of the folder SHALL be named there exactly once". Nothing else changes; the requirement is restated in full in the delta below.
