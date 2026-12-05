## Context

How a user's email can change today, end to end. Two HTTP surfaces reach the same function:

| surface | route | handler | permission check | store |
|---|---|---|---|---|
| **self-service API** (the JSON API under `/api/me/…` that the profile app at `/profile` calls, authenticated by the sign-in session cookie alone) | `PATCH /api/me` | `patchMe`, `backend/internal/web/me.go` | `access.CanUpdateUser` | `directory.UpdateUser` |
| **admin API** (the JSON API under the rest of `/api` that the admin app at `/admin` calls, authenticated by the admin session) | `PATCH /api/objects/{id}` | the `directory.KindUser` case in `backend/internal/web/admin_objects.go` | `access.CanUpdateUser` | `directory.UpdateUser` |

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

Rejected: **refusing any request whose body contains `email`**, even unchanged. It would be the more
literal reading of "a patch carrying it is refused", but it breaks the existing, tested convention that
a client may send the whole form back, and it would make email the only field where an unchanged value
is an error. The owner's goal — the address cannot be changed here — is met either way. The profile app
never sends it (it sends only editable fields it changed, `changes` in `profile.ts`), so this is about
other clients of the API only.

### 4. `editable` never lists `email`; username as before

`profileOf` appends only `"username"` when the caller holds `write` on themselves. The `profile` JSON
keeps `email` as a value (the user must see which address resets go to).

### 5. Residual risk until `email-verification`, recorded, not closed here

After this change an administrator's own email can still be changed by whoever drives that
administrator's admin session — an administrator editing their own user object is an administrator
action (owner decision). A borrowed browser where the administrator is signed in to the admin app still
gives the same takeover as before through `PATCH /api/objects/{id}`; so does a delegate holding `write`
on another user (S1's main path). Both are closed by `email-verification`: every email change clears
the verified flag, and the self-service reset mails only verified addresses. This change takes away the
path that a plain user session reaches, which needs no administrator at all, and makes the profile app
honest about who changes the address.

### 6. Profile app: hint always visible for email, no hard-coded rule

In `profile.ts` the email field's hint "Only an administrator can change this." is shown whenever the
email is shown, not only in edit mode; whether an input is offered stays driven by the server's
`editable` list (which no longer contains `email`). The text is the hint the app already uses for
non-editable fields.

Rejected:

- **Hard-coding email as read-only in the app** regardless of `editable`: a second copy of the rule.
  The server enforces it, and app and server ship in the same binary, so they cannot disagree.
- **Removing the email from the profile page**: the user would no longer see where reset links and
  application mails go.
- **A different text**, e.g. "Ask an administrator to change your email address": the existing text is
  already in the app and the docs (`docs/users/signing-in.md` quotes it).

### 7. Existing `write`-on-self entries stay

No migration touches ACL entries. An entry granting a user `write` on themselves keeps its other
effects (username, and all of `write` in the admin app); it simply no longer reaches the email through
My profile. The docs that recommend it for email are updated.

## Risks / Trade-offs

- **Users who used to keep their own address current now need an administrator.** Accepted by the
  owner; the hint and the FAQ say so.
- **The admin path of S1 stays open until `email-verification` lands** (Decision 5). That change comes
  right after this one.

## Migration Plan

None: no schema change, no data change. Rollback is reverting the commit.
