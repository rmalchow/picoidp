## Decisions

**The token guard compares values, not files.** `idp.css` writes the kit's tokens as plain values
(`--color-bg: #f6f7f9;`), where `_tokens.scss` writes `--color-bg: var(--gray-50);` and, for the primary
family, `var(--accent-text, var(--blue-600))`. The check resolves the palette (`--white`, `--gray-*`,
`--blue-*`, `--green-*`, `--red-*`) and the accent fallbacks in the kit's lines, then requires each token
line of `idp.css`'s light `:root` and dark block, whose name the kit also defines, to appear verbatim.
Today 53 lines are compared. Tokens the kit does not define (`--glow`, `--color-focus`, `--field-height`)
are skipped; four are apart on purpose and named in the script: `--font-sans` (the pages load their own
font file), `--radius-l` and `--shadow-card` (the sign-in card), `--color-on-primary` (written as
`var(--color-text-inverse)`, the same value). Rejected: a list of the copied names (53 names to keep in
step by hand, the drift this is meant to catch) and generating `idp.css` from the kit (a build step for
the server's one stylesheet).

**The 100-character limit sits on the fields, not in the requests.** The five fields whose text goes to
the API as `q` (top-bar search, object lists, pickers, the members/memberships filter, "Who may sign in")
get `maxlength="100"`. The app filter and the logo search filter in the browser and keep no limit.

**A failed expand closes the folder.** Leaving it open would show an open folder with nothing under it,
which reads as "empty". Closing it and showing the error below that tree level lets the administrator
try again with the same click.

**Not done: one shared `AdminApi` fake for the specs.** The 17 specs that fake `AdminApi` each fake
different methods in one line; a helper would not make them shorter.
