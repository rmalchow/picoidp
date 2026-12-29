## Why

When a device sign-in is allowed, the browser shows the notice "Your device is signed in. You can close this
page." That is the right message, but the page is otherwise quiet: a plain circle with the same information
mark as any notice, and a **Continue** button under it. Pressing Continue goes to `/`, which for a
browser without a session of the profile is the normal sign-in form. The page the person just finished turns
into a sign-in page, which reads as if the device sign-in had not worked.

The same button sits under "Your device was not signed in" (a denied confirmation).

## What Changes

- The result of an allowed device confirmation shows a **check mark** in place of the information mark.
- The results of an allowed and of a denied device confirmation show **no button**. The message says that the
  page can be closed, and that is the way on.
- Nothing else: the wording, the language picker, the expired and unmeetable pages, and every other notice keep
  their button.

### Worked example

alice enters `KDRT-WQPL` at `/device` and allows `kubectl` on `/device/confirm`. Before this change the page
reads "Your device is signed in. You can close this page." under a circle, with a **Continue** button. If she
presses it, the browser goes to `/` and, having no session of the profile, lands on the sign-in form. After
this change the page shows a check mark, the same sentence, and nothing else: she closes the tab.

| Result | Mark | Button |
|---|---|---|
| allowed | check mark (was the information mark) | none (was **Continue** to `/`) |
| denied | information mark | none (was **Continue** to `/`) |
| expired, unmeetable | information mark | **Continue** (unchanged) |

### Rejected

- **Pointing the button at `/profile`.** Rejected: a device sign-in has no next page to go to; the profile would
  be another way out of a finished task, and a browser without a session still gets the sign-in form.
- **Naming the client in the message** ("kubectl is signed in"). Rejected for this change: it adds a translated
  placeholder to `msg.device_done` in seven languages for a point the page already makes by its context. It can
  follow if the owner asks.
- **Auto-closing the window.** Rejected: browsers only allow a script to close a window it opened.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: the result page of a device confirmation has no way-on button, and an allowed one a check mark.

## Impact

- **Backend, `internal/web`:** `view` gains `Done` (check mark, no button) and `Closable` (no button);
  `answerDevice` sets them for `DeviceDone` and `DeviceCancelled`; `templates/notice.html` renders them;
  `templates/layout.html` gains an `icon-check` template.
- **Tests:** `internal/web/device_test.go` asserts that the allowed and denied pages have no `<a class="button" href="/">`;
  `golden_test.go` gains the golden files `notice-done` and `notice-closable`.
- **Translations:** none; the messages are unchanged.
- **Migrations, API, settings:** none.
