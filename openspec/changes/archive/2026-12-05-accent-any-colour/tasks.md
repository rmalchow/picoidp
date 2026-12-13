## 1. Server

- [x] 1.1 `directory/theme.go`: `normalizeAccent` checks syntax only; remove `MinAccentContrast`, `cutRatio` and the refusal; the contrast maths move to `web/theme.go`, their only user (design, Implementation notes)
- [x] 1.2 `web/theme.go`: `css()` emits `--accent-on`, `--accent-hover`, `--accent-text`, `--accent-text-dark` (design Decision 1, hovered rows `#eceef2` / `#232932`), with a small mixing helper
- [x] 1.3 `web/static/idp.css`: `body.accent` reads the variables (Decision 2, sign-in pages); update the block comment that says white text is checked
- [x] 1.4 Tests: `web/theme_contrast_test.go` proves, over every colour on a 5-unit grid, text on fill ≥ 4.5:1 and both text shades ≥ 4.5:1 against their backgrounds; `web/theme_test.go` checks the five emitted names and `#f59e0b`'s values; change the tests that assert the old refusal (`directory/theme_test.go`, `config/settings_test.go`, `web/admin_theme_test.go`) to accept `#f59e0b`, keeping one malformed-value refusal

## 2. Admin app

- [x] 2.1 Kit `_tokens.scss`: light and dark mixins per the Decision 2 token table (`--color-primary` the drawn shade; new `--color-primary-fill`, `--color-primary-fill-hover`, `--color-on-primary`; drop `--ac-hover`, `--ac-light`), today's literals as fallbacks; comment naming `web/theme.go`
- [x] 2.2 Primary buttons (`kit/src/styles/_forms.scss:82-83`, `admin/src/styles.scss:91-92`) use the fill tokens and `--color-on-primary`
- [x] 2.3 `theme-preview.ts`: button text and built-in logo shade computed by the same rule; one spec test with `#f59e0b` (black, `#935f07`) — not written (no-test mode)
- [x] 2.4 `theme-editor.ts`: the preset popover (Decision 3), closing on preset click, Escape, outside click and the swatch; "More colours…" with the native input; one spec test for pick-and-close — not written (no-test mode); the refusal-message test becomes a saved light accent

## 3. Docs and checks

- [x] 3.1 `docs/users/theming.md` (accent rules: any colour, text colour chosen automatically, the picker; drop the refusal message), `docs/admin/preconfigured-settings.md` (the `accent` comment and table row, the "bad accent contrast" refusal), `docs/admin/troubleshooting.md` (drop the `2.14:1` row)
- [x] 3.2 `development/dev test`, `check`, `ui-check`: not run in this change (owner's no-test mode of 2026-12-05); covered by the combined run at the end of the series. `npx openspec validate --all --strict` passes at archive
- [x] 3.3 By hand: set `#f59e0b` as the default accent and look at `/login` and the admin app in light and dark (buttons black on amber, toggles and fill bars in the darker shade); the picker picks and closes on one click — deferred: archived before this check (2026-12-05) — auto-checked 2026-12-12 (headless Chromium, Playwright); picker also in Firefox. Accent set to `#f59e0b` for about a minute, then put back to `#0b5cad`. Light scheme: `--color-primary` `#935f07`. The Sign-in panel's fill bars are now the "Signing in with" table, whose ticks use that shade
