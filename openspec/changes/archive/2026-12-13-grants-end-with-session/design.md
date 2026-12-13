## Decision 1: check the session at use, and delete at the credential change

Two places could close the gap, and both are taken:

- **At use** (`grantExists`): for an online grant, one more indexed lookup per userinfo or introspection
  call (`sessions` by id, then the user). This covers every way a session ends without a sign-out:
  idle, maximum age, the purge lagging behind. It is the same rule a refresh already applies
  (`grantAlive` → `SessionValid`), so the two answers can no longer disagree.
- **At the credential change** (`CredentialChanged`): delete the grants of the ended sessions at once,
  in the change's transaction. Strictly the use-time check already covers them, since those sessions are
  deleted too. The delete makes the state honest: no row says "signed in to wiki" for a session that's
  gone, and the audit-free purge isn't the one cleaning up after a security event.

Worked example, alice with two browsers:

| Before the change | laptop session L, grant of wiki (online) | phone session P, grant of wiki (online) |
|---|---|---|
| alice sets a new password on the phone | L deleted; **grant of L deleted now** (before: kept until the purge) | P kept; its grant kept |
| wiki asks userinfo with the laptop's token | 401: grant gone | 200 |

## Rejected

- **Leave it at the purge.** The purge runs hourly; the access token's 5 minutes are the window that
  matters, and the purge doesn't help within it.
- **A foreign key from grants to sessions with cascade.** `grants.session_id` has no foreign key on
  purpose: an offline grant must outlive its session. A conditional cascade isn't expressible.
