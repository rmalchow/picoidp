## Why

After `i18n-profile` the sign-in pages, the mails and My profile speak English or German; the admin app, the
last English-only surface, does not. This change closes the roadmap's **D2** (`docs/proposals/roadmap/changes.html`):
the admin app in English and German, with the same language menu in its top bar, using the kit's mechanism
(`frontend/projects/kit/src/i18n.ts`) unchanged.

Terms used below, briefly (each is explained in `i18n-profile`'s design): a **catalog** maps keys to texts in one
language (`'audit.title': 'Audit log'`); `t` is the function and pipe that looks a key up in the current language;
the **pick** is the browser's chosen language in the host-bound cookie `__Host-idp_lang`; **`users.locale`** is the
user's stored language.

## What Changes

- **Every text of the admin app through catalogs**: about 45 components. Because the app is large, its catalog is
  split by part under `admin/src/app/messages/`: `common` (Save, Cancel, kinds …), `rules` (the shared sentences of
  `rules.ts`: permission meanings, sign-in steps, the Overview's scope sentence), `shell` (top bar, sidebar,
  Overview, search, lists, object pane), `objects` (attribute forms, client editor, creating, actions), `access`
  (Access section, members, approvals, audit log) and `settings` (settings, theme editor and preview, sign-in
  policy, statistics). Each German part is typed against its English part.
- **The language menu in the admin app's top bar**, as in My profile. A choice is stored with
  **`PATCH /api/session`** `{"locale":"de"}` on the admin app's own origin: it writes `users.locale` and sets the
  pick cookie on that host. The admin app may run on its own host (`IDP_ADMIN_URL`), where `/api/me` is not served
  and the idp session cookie is not sent; `/api/session` is the admin app's own "who am I" resource on either
  layout, so it gains a `PATCH` instead of the app gaining a new endpoint.
- **Starting language**: the admin app's entry page carries the language as My profile's does, decided on the
  host serving it from the pick, the admin session user's `users.locale`, `Accept-Language` and
  `IDP_DEFAULT_LANGUAGE`.
- **Audit log and statistics**: the words the app already shows for coded values (an event's action, sign-in
  steps, refusal reasons, factor kinds) are translated by code; an unknown code is shown as it is. Statistics' axis dates follow
  the language through `Intl`. ISO dates (`2027-03-31`, `2027-02-01 00:30:00`) stay ISO.

## Impact

- Backend: `internal/web/adminhost.go` (`adminGate` names the language), `admin.go`, `admin_objects.go`
  (`PATCH /api/session`), `admin_test.go`.
- Frontend: `admin/src/app/i18n.ts` and `messages/*.ts` (new); `rules.ts`; every admin component; `app.ts` passes
  `languageSave="/api/session"` to the kit's top bar.
- Specs: `platform` (App languages), `admin-ui` (Admin app session handling: the menu), `admin-api` (Caller identity:
  `PATCH /api/session`), `authentication` (Language of a user).
- Docs: `docs/users/signing-in.md`, `docs/users/admin-app.md`, `CHANGELOG.md`, `docs/proposals/roadmap/changes.html`.
