# picoidp CI/UX alignment (branch ci-ux-align)

Guideline: picorules/ci-ux.md, sections 1-10 (section 8.2 is the picoidp change list).

## Applied
- CSS format (8.2 item 1): kit _tokens/_base/_forms/_tabs/_lists and the admin and profile styles are plain CSS (tokens.css, base.css, forms.css, tabs.css, lists.css, menu.css, admin styles.css). Light and dark come from one light-dark() block. stylePreprocessorOptions and inlineStyleLanguage removed from frontend/angular.json.
- Tokens (8.2 item 5, D1, D2, D6): picoidp names and values are canonical. Added the missing tokens (focus ring, font mono, kind and bar palettes, z-index, measure, dialog widths, scrim, --color-link as an alias of --color-primary). Literal colours and shadows removed from toggle.ts, mfa.ts and the theme preview.
- Duplicates (8.2 items 3, 6, 7): one .kit-card, one .kit-pill, one kit-menu with one z-index token, kit-btn primary/danger/ghost/icon/link, one .kit-section padding (--section-padding = --space-4).
- Renames (8.2 item 3): .card, .pill, .perm-pill, .chip, .row, .empty, .icon-btn, .link-btn, .kit-msg renamed to kit-*. App layout classes use idp-. Active states use is-active, is-current, is-inactive.
- Accessibility (section 6, A1-A5, A3): revoke button always visible; row and access actions visible without hover; menus keep a visible focus ring; toggle focus ring on the track; implied permission text muted with no opacity; placeholders at full opacity (F2).
- Notices (8.2 item 10, D13): the success notice is persistent until dismissed, navigation or the next action. NOTICE_MS removed. role=status kept.
- Pager (8.2 item 11): page numbers dropped (cursor paging, section 4.5).
- Theme (section 12): idp.theme kept; ?theme= hand-off kept; external ../static/scheme.js in the head of both app index.html files (CSP is script-src 'self').
- i18n (8.2 items 12-19): generator literal-text check (C12) with allow.txt; markup check (C13) and area-prefix check (C14) for all catalogues; API errors are codes plus reason (idp-shared/src/messages.ts no longer holds English text); shell.reentry_* replaced by one key per state with {link}; signin.json renamed server.json, profile and admin moved under app/; Intl.ListFormat for lists; language names from Intl.DisplayNames.
- CSS check (9): frontend/scripts/check-css.mjs (Node built-ins only), wired into frontend/scripts/check.sh after the i18n step. Rules: hex, rgb/hsl, px font-size outside tokens.css; undefined var().

## Decisions applied (section 10, provisional default used)
D1 picoidp names; D2 picoidp radii; D4 muted text plus "(removed)" only where the state applies (not applied broadly); D6 --color-primary with --color-link alias; D8 light-dark() with evergreen floor, no fallback block; D9 partial (kit copy only, see open); D11 licence page exempt, English only, recorded in i18n/README.md and allow.txt; D13 persistent notice.

## Not applied / open
- D10 (profile language order): OPEN, owner decision. Current order kept; recorded in i18n/README.md.
- D15 (Angular selector prefix): not applied. Element selectors unchanged.
- D9 canonical copy at picorules/ci-ux/kit/tokens.css: not created (picorules is read-only for this change; no shared files).
- idp.css replacement and drift check C1: NOT done. backend/internal/web/scheme_test.go (TestSchemeTwins) requires the duplicate dark blocks in idp.css; removing them fails the test. Needs a generator or an owner call on the test.
- CSS check fails on 12 undefined-var hits: var(--accent), --accent-on, --accent-hover, --accent-text, --accent-text-dark. These are the app accent contract, emitted at runtime by backend/internal/web/theme.go (~line 239). Owner decision: allowlist the runtime names, or define static defaults in tokens.css. Left failing on purpose.
- Breakpoints (3.6), kit reference page (C10), C15 computed keys: not done.
- F7, F10, F17, F18, F19: not done. visibility:hidden remains on profile groups.ts (.acts) and mfa.ts (.hold).
- Error mapping gap: conflicts such as client_id_taken fall back to a generic "already exists" text. Needs per-field keys.
- The 37 new kit keys have machine-made translations, not native-reviewed.
- Admin initial bundle warning (about 718 kB against a 500 kB budget). Baseline not compared.

## Checks run (worktree)
- node frontend/scripts/i18n.mjs --check: PASS (exit 0)
- node frontend/scripts/check-css.mjs: FAIL, 12 violations (open item above)
- ng build admin, ng build profile: PASS (exit 0)
- ng test admin, ng test profile (--watch=false): PASS (exit 0)
- go test -count=1 ./... (backend): PASS (exit 0)
- Verified by reading only: the browser rendering of both apps and both themes; the translations of new keys.
