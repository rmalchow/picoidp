## 1. Browser check

- [x] 1.1 Read cores, platform, WebGL renderer and time zone in the browsers on this machine (Chromium and Chrome headless with and without GPU, ANGLE on GL and on Vulkan; Firefox with and without `resistFingerprinting`; WebKitGTK), twice each across a restart; record the results and what could not be checked in design.md

## 2. Store

- [x] 2.1 Migration `00010_known_browser.sql` (sqlite, postgres, mysql): delete remembered sign-ins and challenges, add `remembered_sign_ins.device_hash` not null, create `known_networks` (`TestKnownBrowserMigration`)
- [x] 2.2 `kek.RememberDevice` (`idp/remember-device`)
- [x] 2.3 `RememberTTL` 30 days; `Remembered.DeviceHash`; `deviceOK`, `deviceHash`, `deviceMatches`
- [x] 2.4 Known networks: `networkOf` (/24, /48), `networkHash`, `learnNetwork` (upsert, cap 20), `networkKnown` (14 days), `forgetNetworks`; purge after 14 days

## 3. Flow

- [x] 3.1 `Requester.Device` from the posted `device` field; the flow keeps it beside its key (`flowState.D`, `applyChoice`, `carried`)
- [x] 3.2 `makeRemembered` only with a well-formed device value, storing its keyed hash
- [x] 3.3 `completeLogin` learns or refreshes the network for every sign-in but a step-up (a resume reaches it only after passing)
- [x] 3.4 `Resume`: after a verifying signature, the device and network check; a mismatch ends the row, records `remember.mismatch` (`check`), counts `resume/mismatch`, mails `remember-ended` once, leads to the password page
- [x] 3.5 `endOthers` forgets known networks but the change's own (`Current.Addr` from My profile, `requester.Addr` in the flow, none for an administrator)

## 4. Mail, statistics, pages

- [x] 4.1 Mail template `remember-ended` (browser and system of the last use, when made, when tried; no value, hash or address); `describeUserAgent`
- [x] 4.2 `stats.All` gains `resume/mismatch`; admin statistics totals gain "Mismatch"
- [x] 4.3 `remember.js`: device value (normalised graphics card, Brave), a fresh key pair at every tick; `device` fields in `layout.html` and `resume.html`; golden pages updated
- [x] 4.4 Cookie lifetime 30 days

## 5. Tests

- [x] 5.1 auth: making needs a device value, hashes bound to the row, the flow keeps the value with its key, nothing logged or audited (`TestRememberDevice`)
- [x] 5.2 auth: device, network and both mismatches, the event, the mail, the count; a failed signature mails nothing (`TestResumeMismatch`)
- [x] 5.3 auth: networks learned, same /24 and /48 pass, refresh, step-up learns nothing, 14 days and purge, cap, per-user hashes, credential changes (`TestKnownNetworks`); `describeUserAgent`
- [x] 5.4 web: no device value no row; same device resumes; another device ends the row and clears the cookie (`TestRememberMismatch`); 30-day cookie
- [x] 5.5 mail template test; admin `stats-page.spec.ts`; `frontend/scripts/remember.test.mjs` (device value, normalisation, Brave, a fresh key replacing the stored one, the resume posting the value)

## 6. Docs

- [x] 6.1 `docs/users/signing-in.md`, `docs/users/caveats-and-faq.md` (30 days, the checks, the mail), `docs/users/audit-log.md` (`remember.mismatch`)
- [x] 6.2 `docs/admin/security.md` (30 days, Known browser, threats, privacy-notice line), `docs/admin/mail.md` (`remember-ended`)
- [x] 6.3 `CHANGELOG.md` under Unreleased

## 7. Finish

- [x] 7.1 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [x] 7.2 Archive the change; move `docs/proposals/known-browser` to the archive and update the proposals index
