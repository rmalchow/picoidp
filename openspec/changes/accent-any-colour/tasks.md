## 1. Server

- [ ] 1.1 `directory/theme.go`: `normalizeAccent` checks syntax only; remove `MinAccentContrast` and the refusal; keep `ContrastWithWhite`/`Luminance`/`Contrast` for the derivation
- [ ] 1.2 `web/theme.go`: `css()` emits `--accent-on`, `--accent-hover`, `--accent-text`, `--accent-text-dark` (design Decision 1), with a small mixing helper
- [ ] 1.3 `web/static/idp.css`: `body.accent` reads the variables (Decision 2)
- [ ] 1.4 Tests: `directory/theme_test.go` and `config/settings_test.go` accept `#f59e0b` and still refuse malformed values; `web/theme_contrast_test.go` proves, over every colour on a 5-unit grid, text on fill ≥ 4.5:1 and both text shades ≥ 4.5:1 against their backgrounds; `web/theme_test.go` checks the five emitted names and `#f59e0b`'s values; `admin_theme_test.go` saves `#f59e0b`; regenerate golden pages if they change

## 2. Admin app

- [ ] 2.1 Kit tokens: light and dark mixins read the variables with today's literals as fallbacks; add `--color-on-primary`; button text (`_forms.scss`, `admin/src/styles.scss`) uses it; the top bar and drawer logo use `--color-primary-text`
- [ ] 2.2 `theme-preview.ts`: button text white or black by the same rule; spec test with `#f59e0b`
- [ ] 2.3 `theme-editor.ts`: the preset popover (Decision 3), closing on preset click, Escape, outside click and the swatch; "More colours…" with the native input; spec tests for pick-and-close, Escape and the saved light accent (no refusal message)

## 3. Docs and checks

- [ ] 3.1 `docs/users/theming.md` (accent rules: any colour, text colour chosen automatically, the picker), `docs/admin/preconfigured-settings.md`, `docs/admin/troubleshooting.md` (no contrast refusal)
- [ ] 3.2 `development/dev test`, `check`, `ui-check`, `npx openspec validate --strict` pass
- [ ] 3.3 By hand: set `#f59e0b` as the default accent and look at `/login` and the admin app in light and dark; the picker picks and closes on one click
