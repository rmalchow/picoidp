## Why

A review of the frontend (`findings/simplification.html`, F4 and "Go ↔ TS rules that must agree") found
the same few lines written many times: seven actions each clearing the notice, setting busy, catching the
error and clearing busy again; five copies of the kind tables (`users`, `Users`, …); four hand-written
query-string ladders in `admin-api.ts`, where a field added to `SearchQuery` and forgotten in the ladder
type-checks and never reaches the server; five debounce timers; two hand-built large avatars beside the
kit's `Avatar`; three `Application` types; two copies of the outside-click/Escape logic; the button and
pill-search styles copied per app. Two places also behaved wrongly, quietly: expanding a folder in the
picker's tree swallowed a failed load (the folder showed as open, empty), and the "may grant anywhere" /
"may create anywhere" answers cached by `AdminApi` survived a reload of the session. And no search field
limited its length, so a 101-character query answered 400.

## What Changes

- Tidy, no visible change: `Action` (notices.ts) runs an action's notice/busy/error steps; `KINDS`,
  `PLURAL`, `TITLE` and `STEPS` live once in `rules.ts`; one `params()` turns a query object into request
  parameters; `debounced()` (debounce.ts) replaces the five timers; `Dismiss` moves to the kit and
  `FolderField` uses it; the large avatars are the kit's `Avatar`; one `Application` type in the kit;
  `a.button`, `button.ghost` and the pill search field (`.kit-search`) move to the kit's `_forms.scss`,
  and the app filter keeps one `<input>`; dead code goes (`TreeStore.collapse`/`toggle`, `Tree`'s
  re-filter, the audit labels for the steps `signup_confirm`/`password_change` and the `amr` value
  `recovery`, none of which the server writes any more, a second local-date helper, unused kit exports);
  the root-folder test is written once (`rootFolder`).
- Visible: a folder in the picker's tree whose sub-folders fail to load closes again and the tree shows
  the error. The five search fields the API answers take at most 100 characters.
- Behind the scenes: `loadSession()` drops the cached "anywhere" answers, so they are asked anew.
- `backend/scripts/check.sh` checks that the design tokens `backend/internal/web/static/idp.css` copies
  from the kit's `_tokens.scss` still carry the kit's values.

## Capabilities

### Modified Capabilities

- `admin-ui`: "Search and object picking" gains the tree's load error and the 100-character limit.
