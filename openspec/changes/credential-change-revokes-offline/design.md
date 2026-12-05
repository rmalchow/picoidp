## Context

### Sessions, sign-ins, and which of them a credential change ends today

Two kinds of state keep a user signed in, in two packages that do not import each other's tables:

- **Sessions** (`sessions` table, `auth.Session`, `backend/internal/auth`): one per browser that
  signed in on the base host, carried by the `__Host-idp_session` cookie. Idle timeout 8 hours,
  maximum age 168 hours.
- **Sign-ins** (`grants` table, `oidc.grant`, `backend/internal/oidc/oidc.go:118`): one per user per
  application sign-in. A row is created by `issueCode` (`backend/internal/oidc/authorize.go:247`)
  holding a 60-second authorization code; the code exchange at `/oauth2/token` turns it into a
  refresh-token family (the row keeps the hash of the current refresh token, rotated on every use).
  Every row records the `session_id` it was made in and its `scope`.

Whether a sign-in depends on its session is decided by one function, `grant.offline()`
(`oidc.go:141`: the scope contains `offline_access`). `grantAlive`
(`backend/internal/oidc/grants.go:49`), which the code exchange, every refresh, the introspection of
a refresh token and the admin session check run (`token.go`, `admin.go`), re-checks the session only
for an online sign-in. Concretely, for alice with
three rows in `grants`:

| id | client | session_id | scope | after alice's session S1 ends |
|---|---|---|---|---|
| g1 | `wiki` | S1 | `openid` | refused at the next refresh (`SessionValid` false), then deleted |
| g2 | `wiki` | S1 | `openid offline_access` | **keeps working** for up to 90 days |
| g3 | `idp-admin` | S1 | `openid profile groups` | the admin session ends with S1 |

`idp-admin` is the built-in admin client (`oidc.New`, `oidc.go:64`): its grant types are
`authorization_code` only, so it never receives `offline_access` and its sign-ins are always online.

The two packages already talk through function-field **hooks** — a `func` field on one service that
the other package's constructor sets, so that the transaction stays one and neither package imports
the other's model:

| hook | on | set by | runs when |
|---|---|---|---|
| `EndSessions` | `directory.Service` | `auth.New` | a user becomes inactive |
| `EmailChanged` | `directory.Service` | `auth.New` | an administrator changes a user's address |
| `EndGrants` | `directory.Service` | `oidc.New` (`oidc.go:71`) | a user becomes inactive: deletes **every** grant of the user |
| `SessionRotated` | `auth.Service` | `oidc.New` (`oidc.go:75`) | a browser signs in again as the same user: moves its grants to the new session |

### Where credentials are written

`users.password_hash` is written in exactly four places, and second factors are added in two:

| site | file:line | credential change? |
|---|---|---|
| `ResetPassword` (reset link; also serves the administrator's reset and the bootstrap's set-password mail, which only mail a link) | `resets.go:173`, write at `:196` | **yes** — ends every session |
| `ChangePassword` (My profile, `POST /api/me/password`) | `service.go:445`, write at `:474` | **yes** — ends every other session |
| `rehash` (sign-in upgrades the hash parameters of the same password) | `service.go:261`, write at `:268` | no: same secret |
| `CompleteSignUp` (new user) | `signup.go:338` | no: the user is created in that transaction, no grant can exist |
| `firstFactor`, from `ConfirmTOTP` (`totp.go:149`) and `FinishPasskeyRegistration` (`passkeys.go:298`) | `totp.go:171` | **yes** — ends every other session, issues recovery codes |

The admin API sets no password and adds no factor; it only sends a reset link (whose use then goes
through `ResetPassword`) and removes factors.

### The finding as a request trace

1. Intruder, in alice's browser (session S1):
   `GET /oauth2/authorize?client_id=wiki&scope=openid%20offline_access&…` → 303 with a code
   (`issueCode` writes g2 with `session_id = S1`).
2. Intruder, from elsewhere: `POST /oauth2/token grant_type=authorization_code` → refresh token R.
3. Alice, still in S1: My profile › Security › change password → `ChangePassword` updates
   `password_hash`, deletes her other sessions, keeps S1.
4. Intruder: `POST /oauth2/token grant_type=refresh_token&refresh_token=R` → **200** today.

After this change step 3 also deletes g2, and step 4 answers `400 {"error":"invalid_grant"}`.

## Goals / Non-Goals

**Goals**

- A password reset, a password change and the first second factor revoke every offline sign-in of
  the user, atomically with the credential write.
- The session that stays after a password change, and its online sign-ins (the admin app's included),
  keep working.
- `auth` stays ignorant of the `grants` table; "offline" keeps one definition.

**Non-Goals**

- Revoking access tokens already issued. They are self-contained JWTs, not tied to a `grants` row;
  they run out within their lifetime (5 minutes by default), exactly as after `EndGrants`. Userinfo and
  the introspection of an access token re-check the user and client (`Admitted`), not the grant; the
  introspection of a refresh token answers `active: false` at once, its row being gone.
- A way for the user to see or revoke individual application sign-ins (Decision 4).
- Changing what sign-out or ending one session does to offline sign-ins (Decision 5).

## Decisions

### 1. A new hook `CredentialChanged` on `auth.Service`, set by `oidc.New`

```go
// internal/auth/service.go, beside SessionRotated
// CredentialChanged, when set (by oidc.New), is called inside the transaction of a password
// reset, a password change and the adding of a user's first second factor.
CredentialChanged func(tx *gorm.DB, userID uuid.UUID) error

// credentialChanged calls the hook when it is set; unset (auth without oidc, as in auth's own
// tests), it does nothing.
func (s *Service) credentialChanged(tx *gorm.DB, userID uuid.UUID) error
```

```go
// internal/oidc/oidc.go, New, inside the existing `if authn != nil`
authn.CredentialChanged = func(tx *gorm.DB, userID uuid.UUID) error {
    var gs []grant
    if err := tx.Select("id", "scope").Where("user_id = ?", userID).Find(&gs).Error; err != nil {
        return err
    }
    var ids []uuid.UUID
    for _, g := range gs {
        if g.offline() {
            ids = append(ids, g.ID)
        }
    }
    if len(ids) == 0 {
        return nil
    }
    return tx.Where("id IN ?", ids).Delete(&grant{}).Error
}
```

It is called **after** the session delete at each of the three sites, inside the same
`Transaction`: in `ResetPassword` after `Delete(&Session{})`, in `ChangePassword` after the delete of
the other sessions, in `firstFactor` after its session delete (one call covers TOTP and passkeys).
If the hook fails, the transaction rolls back and the credential is not changed — a password change
that silently left the intruder's sign-in alive would be worse than an error.

Rejected:

- **A SQL predicate on `scope`** (`WHERE user_id = ? AND scope LIKE '%offline_access%'`): a second
  definition of "offline" beside `grant.offline()`, and a substring test where the Go side splits on
  whitespace (`hasScope`). A user has a handful of grants; reading id and scope is cheap.
- **A stored `offline` column on `grants`**: a migration in three dialects for something the scope
  already says.
- **`auth` deleting from `grants` itself**: `auth` would need `oidc`'s model and its notion of
  offline; the hook pattern exists precisely to avoid that.
- **Reusing `EndGrants`**: see Decision 2.

### 2. Offline sign-ins only, those of the staying session included (owner decision)

The hook deletes every offline sign-in of the user, whichever session it was made in, and no online
one. In the table above: g2 goes, g1 and g3 stay as long as S1 stays.

Rejected:

- **Revoke every sign-in of the user through `dir.EndGrants`** (the reviewer's sketch). g3 is the
  admin app's own session on a separate admin host (`__Host-idp_admin` is a refresh-token-format value
  of an online `idp-admin` grant). An administrator changing their password in My profile would be
  thrown out of the admin app mid-edit, although the profile spec keeps the current session on
  purpose. Online sign-ins of ended sessions need nothing: they already die with their session.
- **Sparing the offline sign-ins of the session that stays** (`grant.SessionID` would allow
  `session_id <> current`). It leaves the finding open for the password change, which is the path
  the worked example takes: the intruder's sign-in was made in exactly the session alice keeps. The
  owner decided against it on 2026-12-05.

### 3. Which events count as a credential change

The three sites of the table "Where credentials are written" marked yes, and nothing else:

- `rehash` writes a new hash of the same password: no secret changed, nothing to revoke.
- Sign-up creates the user in the same transaction; no grant can exist.
- A second or further factor: the user already had a factor, and the spec ends no session there
  either ("Recent authentication" ends sessions only for the first). Kept parallel to it.
- Removing a factor or issuing recovery codes weakens or rotates nothing an intruder holds as a
  sign-in; neither ends sessions today.
- The administrator's reset does not revoke when it is **sent**, only when its link is **used**
  (through `ResetPassword`): sending a mail changes no credential, and revoking on send would let
  anyone with `credentials` permission sign a user's applications out without the user acting.
  (Disabling and re-enabling the user, which fires `EndGrants`, remains the administrator's tool.)

### 4. No list of sign-ins in My profile

Rejected: a list of the user's offline sign-ins under My profile › Security with a revoke button per
row. It needs a new endpoint (`GET`/`DELETE /api/me/grants…`) and a UI section, for a remedy the
password change now gives. AGENTS.md: a new endpoint needs a reason a reviewer would accept.

### 5. Ending one session or signing out does not revoke offline sign-ins

Rejected: `DELETE /api/me/sessions/{id}` also revokes the offline sign-ins made in that session. It
contradicts the oidc scenario "Offline sign-in outlives the session" for one way of ending a session
and not for sign-out, and a user who ends an old session to tidy up would silently break their phone
app. That scenario stays unchanged.

### 6. No consent step

Rejected: asking the user before issuing `offline_access`. "There SHALL be no consent step" is
specified (oidc "Authorization request") and a recorded decision; the worked example would then need one more click from
the intruder, not stop them.

### 7. Nothing new audited or logged

The credential change already records its audit event (`user.password.set` with `via` `reset` or
`change`; `user.mfa.totp.add` / `user.mfa.passkey.add`). The revocation is a documented consequence
of that event, like the sessions it ends, which are not audited either. Rejected: a field
`offline_revoked: <n>` on those events — a change to the audit vocabulary and the admin app's audit
rendering for a number nobody acts on.

### 8. One line in My profile, nothing else in the UI

The profile app confirms a password change with "Your password has been changed. Your other sessions
have ended." (`frontend/projects/profile/src/app/security.ts`). After this change that sentence is
incomplete in the way that surprises users: their phone app asks them to sign in again an hour
later. The sentence gains the applications' long-lived sign-ins, e.g. "Your other sessions and
applications' long-lived sign-ins have ended." The first-factor flow announces no session effect today
and gets none now (its screen is about the recovery codes); the reset page's "Your password has been
set. Sign in with it." (`backend/internal/web/pages.go`) stays, since everything has ended there.

Rejected: a warning *before* the change ("this will sign out your apps") with a confirm step — one
more click on a remedy that should be quick, for a consequence the status line reports anyway.

### 9. Wording in the specs

In the oidc spec "sign-in" is the grant; in the authentication and profile specs it means signing in
at `/login`. The two deltas there therefore say "application sign-in". The oidc delta states the
rule once — the three credential changes revoke the offline sign-ins, and the other sign-ins keep
depending only on their session — rather than saying the credential change "does not revoke" online
sign-ins: a reset ends every session, so its online sign-ins do end, through the session and not
through the hook.

## Risks / Trade-offs

- **[Accepted race with an in-flight authorization]** `issueCode` (`authorize.go:247`) inserts a grant
  outside any lock on the user, after the session was checked. An authorization running concurrently
  with the credential change can insert an offline grant after the hook ran (in the reset case for a
  session the reset is deleting at the same moment). The window is milliseconds and `EndGrants` has
  the same one. Rejected: locking the user row in `issueCode` (`lockUser`, as factor changes do) —
  it would serialize every authorization of a user behind their credential writes to close a window
  an attacker cannot aim at. → Accepted, recorded here.
- **[Legitimate offline clients sign in again]** A phone app or sync job of that user stops at its
  next refresh after the user's credential change and must be signed in again. Intended: it is what
  "change your password" should mean.
- **[An intruder's online sign-in in the staying session]** survives a password change, as the
  session itself does (spec: the current session stays). A reset ends both; so does signing out.
- **[An intruder who still holds the staying session]** can make a **new** offline sign-in right
  after the password change, because the change keeps that browser signed in (the profile spec keeps
  the current session on purpose). The password change is a remedy for a sign-in the intruder took
  away *earlier*, as in the worked example, not for a browser the intruder still sits at. For that,
  the user signs out there (which ends the session) and then changes the password from another
  browser, or uses "Forgot your password?", which ends every session. `docs/admin/security.md` says
  so. Rejected: ending the current session on a password change too — it contradicts the profile
  spec ("keep the current session") and would force a sign-in right after every routine change.
- **[Access tokens]** up to their lifetime (default 5 minutes) after the change; see Non-Goals.

## Migration Plan

None: no schema change, no setting. Offline sign-ins that exist at the upgrade are revoked by the
first credential change of their user after it, like any other.
