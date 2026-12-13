## Why

An access token is a signed JWT that lives 5 minutes (`defaultAccessTTL = 300`). The idp can't take back
a JWT it has signed, but its own two endpoints that answer about a token, **userinfo**
(`/oauth2/userinfo`, "who is this?") and **introspection** (`/oauth2/introspect`, "is this token still
good?"), already refuse a token whose **sign-in** is gone. A *sign-in* here is the stored grant row in
`grants`: one per client per session, holding the refresh token's hash; the access token carries a
`grant_ref` naming it.

Two gaps, found in the security review (findings X-02):

1. **A password change left the other sessions' online grants behind.** Setting a new password on your
   phone ends your other browser sessions, and the hook `CredentialChanged` revoked the *offline* grants
   (`offline_access`, the ones that survive the session) and admin sessions. The *online* grants of the
   ended sessions stayed in `grants` until the periodic purge. Their refresh tokens were already dead
   (a refresh checks the session), but userinfo and introspection only checked that the grant row
   existed. So for up to five minutes, a token taken from the laptop still answered "valid" at the very
   endpoints a resource server asks.
2. **The same after an idle or expired session.** A session that ends after 8 idle hours isn't
   signed out explicitly, so its online grants stay until the purge, with the same effect.

A sign-out never had the gap: `EndSession` deletes the session's grants in the same transaction.

## What Changes

- `CredentialChanged` revokes every grant whose session is not the one making the change (and all, when
  none stays), offline ones as before.
- `grantExists` (used by userinfo and introspection) also requires, for an online grant, that its session
  is still valid: the same `auth.SessionValid` a refresh already calls.

## Impact

- `backend/internal/oidc/grants.go`, `oidc.go`; test in `userinfo_test.go`.
- Spec `oidc`: Refresh tokens, UserInfo, Introspection.
- No convenience is lost: those tokens' refresh tokens were already refused.
