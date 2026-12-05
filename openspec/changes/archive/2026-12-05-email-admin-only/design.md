## Context

How a user's email can change today, end to end. Two HTTP surfaces reach the same function:

| surface | route | handler | permission check | store |
|---|---|---|---|---|
| **self-service API** (the JSON API under `/api/me/…` that the profile app at `/profile` calls, authenticated by the sign-in session cookie alone) | `PATCH /api/me` | `patchMe`, `backend/internal/web/me.go` | `access.CanUpdateUser` | `directory.UpdateUser` |
| **admin API** (the JSON API under the rest of `/api` that the admin app at `/admin` calls; in the one-host layout authenticated by the *same* idp session cookie, on a separate admin host by an admin session that `/admin` obtains silently from the idp session; either way only if the session meets the default sign-in policy — `caller` in `backend/internal/web/admin.go`) | `PATCH /api/objects/{id}` | the `directory.KindUser` case in `backend/internal/web/admin_objects.go` | `access.CanUpdateUser` | `directory.UpdateUser` |

Both handlers build a `directory.UserPatch` (`backend/internal/directory/users.go`: pointers for
`Username`, `Email`, `DisplayName`, `GivenName`, `FamilyName`, `Enabled`, `ExpiresAt`; `nil` means "leave
alone"). A value equal to the stored one is turned into `nil` first (`same(...)` in both handlers), so
a client that sends the whole form back with one field edited asks only for that one field — and needs
only that field's permission. `me_test.go` asserts that convention ("the whole form sent back with
only the name changed is fine").

`access.CanUpdateUser` (`backend/internal/access/check.go`) then decides:

```go
if actor.ID == userID && selfFields(p) {   // only display/given/family name set
	return true, nil
}
return s.Can(ctx, actor.ID, Write, userID)  // anything else: write on the user
```

`selfFields` is the access-control spec's "Self-service profile" rule: names need nothing, every other
field needs `write` on the user, "the user's own username and email included". `CanUpdateUser` does not
know which surface called it.

`GET /api/me` (`profileOf` in `me.go`) returns `editable`, the list of fields the profile app may offer
as inputs: always `display_name`, `given_name`, `family_name`; plus `username` and `email` when the
caller holds `write` on themselves. The profile app (`frontend/projects/profile/src/app/profile.ts`,
`ProfileSection`) shows an input for exactly those fields while the Names section is being edited, and
for the others plain text with "Only an administrator can change this." — but that hint shows only in
edit mode.

When the email does change, `UpdateUser` calls the `EmailChanged` hook inside its transaction, which
voids a pending reset token (authentication spec, "Email changed"). That stays as it is.

### Worked example

alice sits in `staff/engineering`. Two situations, before and after this change:

| who | holds | request | today | after |
|---|---|---|---|---|
| alice | nothing | `PATCH /api/me` `{"display_name":"Alice Smith"}` | 200 | 200 |
| alice | nothing | `PATCH /api/me` `{"display_name":"A","email":"a@example.org"}` | 403, nothing changes | 403, nothing changes |
| alice | `write` on herself | `PATCH /api/me` `{"email":"alice.smith@example.org"}` | 200, email changed | **403** `{"error":"forbidden","field":"email"}`, nothing changes |
| alice | `write` on herself | `PATCH /api/me` `{"username":"asmith"}` | 200 | 200 (unchanged) |
| alice | `write` on herself | `PATCH /api/me` `{"username":"alice","email":"alice@example.org","display_name":"Alice S."}` (whole form, only the name edited) | 200 | 200 |
| alice | `write` on herself | `GET /api/me` → `editable` | `display_name, given_name, family_name, username, email` | `display_name, given_name, family_name, username` |
| alice | `write` on herself | `PATCH /api/objects/{alice}` `{"email":"alice.smith@example.org"}` (admin app) | 200 | 200 (unchanged) |
| carol | `write` on `staff` (recursive) | `PATCH /api/objects/{alice}` `{"email":"…"}` | 200 | 200 (unchanged) |

The two admin-API rows are the owner's decision: administrators keep changing emails, their own
included, under the existing permission rules.

## Goals / Non-Goals

**Goals**

- No email change through the self-service API, whoever the caller is and whatever they hold.
- The profile app shows the email read-only, with a hint, at all times.
- Everything else as today: username, the admin API, the permission rules, the audit trail.

**Non-goals**

- An `email_verified` flag, verification mails, restricting the self-service reset to verified
  addresses: the follow-up change `email-verification`.
- A user-initiated "request an email change" flow (enter new address, confirm by mail). Not asked for;
  it would need a new table and a new mail. If wanted later, it builds on `email-verification`.
- Notifying the old address of a change. Not asked for here.
- Changing who may change usernames.

## Decisions

### 1. The rule lives in `patchMe`, not in `access.CanUpdateUser`

`patchMe` refuses the request when the patch it built would change the email — after the
`same(...)` step, before calling `CanUpdateUser`:

```go
if p.Email != nil {
	apiError(w, http.StatusForbidden, "forbidden", "only an administrator can change your email", "email")
	return
}
```

`CanUpdateUser` and `selfFields` stay as they are. That is what the owner's split needs: the same
actor, alice holding `write` on herself, is refused on `/api/me` and allowed on `/api/objects/{id}`.
The difference is the surface, not the permission, so the check belongs to the surface.

Rejected:

- **A surface flag on `CanUpdateUser`** (`CanUpdateUser(ctx, actor, id, p, selfService bool)`): moves
  a rule about one endpoint into the permission package, and makes both callers pass a boolean that one
  of them always sets the same way.
- **A separate `access.CanUpdateOwnProfile`**: a second function to keep in step with `CanUpdateUser`
  for every field added later, for a rule that is one `if`.
- **Refusing email in `CanUpdateUser` for `actor.ID == userID`**: would also refuse an administrator
  editing their own user object in the admin app, which the owner explicitly keeps allowed.
- **Removing `Email` from the decoded struct**, so that `email` becomes an unknown JSON field: the
  self-service API refuses unknown fields with 400 `bad_request` ("malformed JSON body"). That reads as a
  client bug, names no field, and would also refuse the harmless whole-form round trip below.

### 2. Status 403 `forbidden`, naming the field

A field the caller may not change is answered today with 403 `forbidden` ("you may change only your
names"), the whole update refused (profile spec, "Own profile"). The email refusal uses the same status
and code, so a client handles both alike. It additionally carries `"field": "email"` — the profile spec
already says a refused value names its field — and its own message, "only an administrator can change
your email", because "you may change only your names" would be wrong for a user who may change their
username.

Rejected: **422** (the value is not invalid; any value is refused); **400** (see Decision 1).

### 3. An unchanged email in the body is no change

A request carrying `email` equal to the stored address is treated like every other unchanged field:
no change, no refusal. The check runs on `p.Email` (after `same(...)`), not on `in.Email`.

"Equal" is byte-equal, as `same(...)` compares today. Stored `alice@example.org`, sent
`Alice@Example.org`: that is a change (`UpdateUser` would store the new spelling, the uniqueness key
`email_key` being case-folded), so it is refused like any other. No normalisation is added for this.

The check sits *before* `CanUpdateUser`, so a caller without `write` who sends names plus a new email
gets the email message rather than "you may change only your names". Both are 403 and change nothing
(the existing scenario "Email without write" holds either way); the email message is the more precise
one. The profile app cannot provoke this answer at all — it never sends `email` — so the fact that it
shows field errors only under an input (and email has none) loses nothing.

Rejected: **refusing any request whose body contains `email`**, even unchanged. It would be the more
literal reading of "a patch carrying it is refused", but it breaks the existing, tested convention that
a client may send the whole form back, and it would make email the only field where an unchanged value
is an error. The owner's goal — the address cannot be changed here — is met either way. The profile app
never sends it (it sends only editable fields it changed, `changes` in `profile.ts`), so this is about
other clients of the API only.

### 4. `editable` never lists `email`; username as before

`profileOf` appends only `"username"` when the caller holds `write` on themselves. The `profile` JSON
keeps `email` as a value (the user must see which address resets go to).

### 5. What this change does and does not stop, until `email-verification`

The borrowed-browser attack from the proposal, replayed after this change. alice holds `write` on
herself and is signed in; mallory sits down at her browser for a minute.

| step | one-host layout (`IDP_ADMIN_URL` unset) | separate admin host |
|---|---|---|
| `PATCH /api/me` `{"email":"m@evil.example"}` | 403 (this change) | 403 (this change) |
| open `/admin`, find alice's own user | same idp cookie is the admin caller | `/admin/login` → `/oauth2/authorize` → signed in without a prompt by the idp session |
| `PATCH /api/objects/{alice}` `{"email":"m@evil.example"}` | 200 | 200 |
| `/password/forgot` for `alice` | link goes to mallory | link goes to mallory |

So for the people who could use the self-service path at all — exactly those holding `write` on
themselves, which is an ACL entry and therefore admin-API access — the takeover remains one detour
longer. That is the owner's decision (an administrator editing their own user object is an
administrator action), not an oversight, and it is recorded here so nobody mistakes this change for the
fix. The only sessions it shuts out are those that do **not** meet the default sign-in policy: the
admin API treats them as no caller (admin-api spec, "Caller"), `/api/me` accepts them. Example: the
default policy demands a second factor, alice signed in with password only; before, `PATCH /api/me`
changed her email; now nothing she can reach does.

A delegate holding `write` on another user (S1's main path) is unaffected as well.

Both remaining paths are closed by `email-verification`: every email change clears the verified flag,
and the self-service reset mails only verified addresses. What this change contributes is that after it
exactly one API changes an address, and the profile app stops presenting the address as the user's to
manage.

Rejected, because they would change "the existing permission rules" the owner kept unchanged:

- **Demanding recent authentication (`recent()`, 15 minutes) or the current password for an email
  change through the admin API when the target is the caller**: would blunt the borrowed-session detour,
  but is a new rule on the admin API. Worth raising in `email-verification` if the flag turns out not to
  be enough.
- **Refusing `write` on oneself as an ACL entry**: removes a documented setup (username self-service)
  and is a migration of existing entries.

### 6. Profile app: the hint shows for every read-only field at all times

In `profile.ts` the template today shows "Only an administrator can change this." under a read-only
field only while the Names section is being edited:

```html
@if (editing() && !editable(f.key)) { <div class="muted hint">Only an administrator can change this.</div> }
```

The change drops `editing() &&`: the hint shows under every field the server does not list in
`editable`, in and out of edit mode. Since `editable` no longer contains `email`, the email always gets
it; a user without `write` on herself sees it under the username too, which is equally true. Whether an
input is offered stays driven by `editable` alone. The app gains no email-specific code.

Rejected:

- **Showing the hint always for email only** (`(editing() || f.key === 'email') && !editable(f.key)`),
  the first draft of this change: a field name hard-coded into the template for no behaviour the simpler
  rule does not already give.
- **Hard-coding email as read-only in the app** regardless of `editable`: a second copy of the rule.
  The server enforces it, and app and server ship in the same binary, so they cannot disagree.
- **Removing the email from the profile page**: the user would no longer see where reset links and
  application mails go.
- **A different text**, e.g. "Ask an administrator to change your email address": the existing text is
  already in the app and the docs (`docs/users/signing-in.md` quotes it). For a user holding `write` on
  herself the text is slightly loose (she can change it herself, in the admin app); the docs say so, the
  hint stays short.

### 7. Existing `write`-on-self entries stay

No migration touches ACL entries. An entry granting a user `write` on themselves keeps its other
effects (username in My profile, and all of `write` in the admin app, the own email included); it
simply no longer reaches the email through My profile. The docs that describe it for email are updated
to name the admin app, and `docs/admin/security.md` keeps warning that `write` on oneself lets a user
claim any address.

## Risks / Trade-offs

- **Users who used to keep their own address current now need an administrator.** Accepted by the
  owner; the hint and the FAQ say so.
- **S1 stays open until `email-verification` lands** (Decision 5): the delegate path, and for a user
  holding `write` on herself the detour through the admin API with the same session. This change alone
  is not a security fix; that change comes right after this one.

## Migration Plan

None: no schema change, no data change. Rollback is reverting the commit.
