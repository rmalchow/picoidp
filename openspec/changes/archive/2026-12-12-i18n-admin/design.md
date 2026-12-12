## Context

- The kit's mechanism (`i18n-profile`): `translator()` makes an app's `t` from its catalogs, a pipe per app
  (`T`, name `t`) types keys under `strictTemplates`, the language is a signal, `useLanguage()` switches it, the top
  bar's `LangMenu` sends a choice with `PATCH` to the address the app names (`languageSave`).
- The admin app (`frontend/projects/admin/src/app`) has about 45 components and a module of shared words and rules,
  `rules.ts`, whose tables are built **at module load**: `STEPS = { signin: 'Sign-in (session)', … }`,
  `TITLE = { folder: 'Folders', … }`, `PERMISSIONS = [{ p: 'read', meaning: 'see it …' }, …]`, `UNVERIFIED = { text:
  'Unverified', … }`; its `scopeSentence()` composes the Overview's "You can see and change everything in this
  folder. You cannot create, delete or move objects …" from English fragments.
- **Two layouts** (`IDP_ADMIN_URL`): the admin app on the base host under `/admin/`, or on its own host. On its own
  host only the admin API is mounted: `/api/session`, `/api/objects/…` and so on; `/api/me` is not, and the idp
  session cookie of the base host never reaches it (`__Host-` cookies are bound to their host). The app's caller is
  found from the admin session cookie alone (`handler.caller`).

## Decisions

### 1. One catalog in parts, with a prefix per part

```
admin/src/app/i18n.ts           merges the parts; exports t, T, Key
admin/src/app/messages/
  common.ts    common.*, kind.*                       Save, Cancel, Folder, User, …
  rules.ts     perm.*, step.*, title.*, rules.*, list.*, scope.*
  shell.ts     shell.*, nav.*, overview.*, search.*, picker.*, tree.*, list…, pane.*, notice.*, confirm.*, chip.*
  objects.ts   attr.*, field.*, folder.*, group.*, user.*, client.*, logo.*, secret.*, create.*, action.*
  access.ts    access.*, grant.*, rel.*, approvals.*, audit.*
  settings.ts  settings.*, theme.*, preview.*, policy.*, stats.*, chart.*
```

Each part exports `en` and `de: Translation<typeof en>`, so each German part is checked against its own English
part, and `i18n.ts` spreads them into one catalog. A single file of about 700 entries per language would work as
well; parts keep a diff about the audit log in the audit log's file and let a reviewer see one area's German at a
time. The prefixes keep parts from overriding each other's keys (a spread would do that silently).

Rejected: **one catalog per component.** Forty-five pairs of tiny files, and shared words duplicated in each.

### 2. Storing a choice: `PATCH /api/session`

The admin app needs an address that, on its own origin and in both layouts, knows the caller and can write the
caller's language. The candidates:

| Route | Works on the admin host | Cost |
|---|---|---|
| `PATCH /api/me` | no: not mounted there, and the base host's session cookie is not sent | none |
| `PATCH /api/me` on the base host, cross-origin | no: the CSP's `connect-src 'self'`, and the session cookie is `SameSite` | a CORS policy |
| `PATCH /api/objects/{own id}` with `locale` | yes | needs `write` on oneself, which a delegated administrator usually lacks; records a `user.update` event and moves `updated_at` |
| `localStorage` only | yes | the choice never reaches `users.locale`, the mails or the sign-in pages |
| **`PATCH /api/session` `{"locale": "de"}`** | **yes, both layouts** | one method on an existing resource |

`/api/session` is already the admin app's "who am I" (`GET`: user, roots, brand, version). The `PATCH` reuses
`setLocale` from `PATCH /api/me`: an offered tag is written to `users.locale` without audit event and without
touching `updated_at`, and the pick cookie is set on **the host that served the request**; any other value is
`422 invalid` naming `locale`; the answer is `204`. It needs no permission beyond an admin session: one's own
language is one's own.

What the cookie means in the separate layout, with the admin host `admin.idp.example.org`:

1. carol picks Deutsch on `https://idp.example.org/login`: base host cookie `de`; her sign-in stores `users.locale = de`.
2. She enters the administration: the admin host has no cookie, so the admin app starts from `users.locale`: German.
3. She chooses English in the admin app: `users.locale = en`, admin host cookie `en`.
4. Back on the base host, the sign-in pages stay German: the base host's own pick (`de`) still comes first there.
   Her next mail is English (`users.locale`).

Step 4 is the one inconsistency, and it is the same rule the sign-in pages already follow (a browser's pick beats
the stored language). Setting the base host's cookie from the admin host would need a cross-host redirect for a
preference; not worth it.

### 3. Starting language on either host

`adminGate` names the language exactly as My profile's gate does: `appLang(w, r, caller.user.Locale)` (the pick on
this host, the admin session user's language, `Accept-Language`, `IDP_DEFAULT_LANGUAGE`), and `spa.Handler` writes
it into `<html lang>`.

### 4. Tables built at module load become tables of keys or getters

A table such as `STEPS` is read by several components (`audit-list.ts`, `stats-page.ts`). Turning each read into
`t(…)` at every call site would touch them all; instead the table's values became getters
(`words_of(['signin', …], 'step')` in `rules.ts`), so `STEPS[step]` reads the current language when read and the
signal tracking re-renders on a switch. Field tables (`fields.ts`) hold keys, translated where rendered. Nothing
calls `t()` while a module loads: the language can change after.

### 5. Sentences composed per language

`scopeSentence()` no longer glues English fragments. Each piece is an entry with placeholders whose order the
language decides:

| Key | English | German |
|---|---|---|
| `scope.look_folder` | `{verbs} everything in this folder` | `alles in diesem Ordner {verbs}` |
| `scope.no_objects` | `{verbs} objects` | `Objekte {verbs}` |
| `scope.sentence` | `You can {yes}. You cannot {no}.` | `Sie können {yes}. Sie können nicht {no}.` |
| `list.and` / `list.serial_and` | `{rest} and {last}` / `{rest}, and {last}` | `{rest} und {last}` (both) |

"see and change everything in this folder" becomes "alles in diesem Ordner sehen und ändern". The English output is
unchanged, which the existing specs check.

`Intl.ListFormat` was considered for `words()`: English would gain an Oxford comma ("a, b, and c") the app does not
write today, and the specs would change for no reader's benefit.

### 6. Audit log: words by code

The audit log already showed an event's action in words built from its code, a noun and a verb
(`membership.add` → "Membership added"), and words beside coded detail values (the sign-in step, the refusal
reason, the factor kinds). Both are now tables of catalog keys (`audit.noun.membership`, `audit.verb.add`,
joined by `'{noun} {verb}'`, "Mitgliedschaft hinzugefügt"), and an unknown code falls back to the code itself, as
before. Detail keys (JSON field names) and values from the API stay as recorded; the audit filter and
`docs/users/audit-log.md` keep using the action codes.

### 7. Dates

The admin app writes dates in ISO form by design (admin-ui "Dates in the browser's time zone": `2027-01-31`,
`2027-02-01 00:30:00`), which reads the same in every language, so they stay. The statistics chart's axis labels
used Angular's `formatDate(…, 'en-US')` ("Dec 1", "Dec 2026"); they now come from `Intl.DateTimeFormat` in the
current language ("1. Dez.", "Dez. 2026").

### 8. German wording

Sie; the sign-in pages' and My profile's terms (Anmeldung, Passkey, Authenticator-App, Wiederherstellungscodes,
Benutzer, Gruppe, Ordner, Verzeichnis, Freigabe, Zugriff gewähren / entziehen, Design, Einstellungen). Protocol
terms stay English, as German administrators know them from every other identity product: Client, Client-ID,
Secret, Redirect-URI, Scope, Claim, Grant-Type, PKCE, TOTP, and the permission identifiers `read`, `write`,
`members`, `create`, `delete`, `credentials`, `acl`, `admin` (their meanings are translated). The theme preview
shows the sign-in page's own German words (`backend/internal/i18n/catalogs/de.json`), so the preview matches the
page.
