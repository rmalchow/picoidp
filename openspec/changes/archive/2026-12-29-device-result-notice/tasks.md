## 1. Code

- [x] 1.1 `internal/web/web.go`: `view` gains `Done` and `Closable`, commented as notice-page fields
- [x] 1.2 `internal/web/device.go`: `DeviceDone` sets `Done`, `DeviceCancelled` sets `Closable`
- [x] 1.3 `internal/web/templates/notice.html`: the check mark for `Done`; no button for `Done` or `Closable`
- [x] 1.4 `internal/web/templates/layout.html`: `icon-check`

## 2. Tests

- [x] 2.1 `internal/web/device_test.go`: allowed and denied pages contain no `<a class="button" href="/">`, and the allowed one the check mark
- [x] 2.2 `internal/web/golden_test.go`: `notice-done` and `notice-closable` golden files, written with `-update` and nothing else changed

## 3. Verification

- [x] 3.1 `npx openspec validate --strict` passes for `2026-12-29-device-result-notice`
- [ ] 3.2 Hand check on the dev stack: allow and deny a device sign-in, the page shows no button (owner)
