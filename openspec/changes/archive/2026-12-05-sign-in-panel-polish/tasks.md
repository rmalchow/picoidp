Paths are under `frontend/projects/admin/src/app/` unless written out. UI only: no backend, API or
schema change.

## 1. Step names (design Decision 4)

- [x] 1.1 `policy-controls.ts`: `LEVEL_STEPS`' middle step (`mfa`) labelled "TOTP"; values unchanged; update the doc comment
- [x] 1.2 `policy-editor.ts`: nothing else names the step; the kept-value line follows through `STEP_TEXT`

## 2. Bands and the shared column grid (Decisions 1, 2, 3, 5)

- [x] 2.1 `policy-editor.ts` template: each section's form holds bands (`.band` → `.expl` + `.ctl`): Sign-in strength as the Required sign-in band (no own heading) and the "Which passkeys count" band (`<h3>` in `.expl`), Sign-up as one band (no own heading); the section intro line under the head removed
- [x] 2.2 Band explanations with the texts of Decision 2 (default / client variants); remove `LEVEL_HELP`, `HELP`, `helpOf` and the per-row help spans; rows keep label, configured pill, controls, field errors and the kept-value line
- [x] 2.3 Each `.ctl` starts with its header row (default: "Clients may override" in column 3; client: "Default", "This client"), the configured-`overridable` pill only in the header of each section's first band (Decision 3); bar bands add the step-name row over each bar column, Required sign-in included (legend Password · TOTP · Passkey)
- [x] 2.4 Styles: `--bar-max: 13rem`, `--policy-cols` on `:host` as in Decision 3; `.band` `minmax(0, 1fr) minmax(0, 2fr)`; `.ctl` uses `var(--policy-cols)`; kept-value line `grid-column: 2 / -1` within `.ctl`; remove `.pk-head` and `.intro`
- [x] 2.5 Sign-up's info box and warnings, and a section's `generalError`, at the top of the band's `.ctl` spanning `1 / -1` (Decision 5)
- [x] 2.6 Owner feedback 15:42–15:50 (Decision 8): one header row per band with step names and column titles on one bottom line; `--bar-max: 16rem`, label column `minmax(10rem, 1fr)`, column 3 `--follow` wider than column 2 so both bars match, also when narrow (`var(--bar-cols)`); "Default" and "This client" in the `.adm-label` font, each underlined across its column, the column gap between the rules

## 3. Narrow panel (Decision 6)

- [x] 3.1 `:host { container-type: inline-size }`; `@container (max-width: 52rem)` replaces `@media (max-width: 48rem)`: bands one column (explanation above), labels above their rows, two control columns `minmax(0, 1fr) minmax(0, 1fr)`, kept-value line spanning both

## 4. Tests (test policy of 2026-12-05)

- [x] 4.1 `policy-editor.spec.ts`: the tests that pick the middle Required sign-in step by name use "TOTP"; no new tests (layout is cosmetic)
- [x] 4.2 `policy-editor.spec.ts`: follow the removed classes, or the assertions pass on nothing: the `controls()` helper and the "all disabled" check select `.grid input` (an empty list would make "same controls in both modes" and `every(disabled)` pass vacuously), so point them at `.ctl`; the client test reading `.intro` ("What crm demands at sign-in.") reads the first band's `.expl` instead

## 5. Docs

- [x] 5.1 `docs/users/admin-app.md`: the Settings bullet describes the bands (explanation left, controls right), Required sign-in as Password → TOTP → Passkey, the column grid
- [x] 5.2 `docs/users/sign-in-policy.md`: Required sign-in steps Password, TOTP (Require MFA; a passkey used as second factor, a recovery code, or a passkey with PIN or biometrics signing in alone also satisfies it), Passkey
- [x] 5.3 Nothing to commit for the embedded documentation: `dev ui-check` builds it into the git-ignored `backend/internal/docs/dist/site/` (`docs/development.md`, "Build and embedding"); 6.1 checks that it builds

## 6. Checks

- [x] 6.1 `development/dev ui-check` passes
- [x] 6.2 `development/dev check` and `development/dev test` pass
- [x] 6.3 `npx openspec validate sign-in-panel-polish --strict` passes
- [ ] 6.4 Owner hand check on the dev stack: Settings › Sign-in and a client's Sign-in tab, wide and narrow, viewing and editing (nothing moves; "Clients may override" in one column across bands and sections; the 52rem breakpoint) — deferred: archived before this check (2026-12-05)
