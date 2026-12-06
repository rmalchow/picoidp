## Decisions

### 1. `credentials`, not `admin`

The proposal decided it (§4, threat model "carol's three steps"): carol, holding `credentials` on dave,
can change his email to hers, delete his password, type his name, take the code and enrol: a full
takeover in three steps, as with the old reset. Accepted because `credentials` is folder-scoped, granted
deliberately, and dave and his old address are told. Raising it to `admin` would only rename the same
power.

### 2. Not on oneself

Deleting one's own password from the admin app ends one's own session (every session ends) and, for a
user whose address is unverified and outside its window, may leave no way back in. The proposal lists
"self-deletion of a password" as a non-goal. 409 `own_password`, and the app does not offer it.

### 3. The removal is its own event, the administrator its actor

sign-in-by-code's `writePassword(tx, u, hash, keep, via)` records `user.password.set` with the *user*
as actor, right for a user choosing a password. A deletion by carol must name carol, and the proposal's
audit list names `user.password.remove`. So the shared part (end sessions but `keep`, revoke offline
sign-ins, end mail codes) is split out as `endOthers(tx, userID, keep)`; `writePassword` and
`DeletePassword` both call it. This deviates from the hand-off note "use `writePassword(…, nil, nil,
"admin")`", which would have recorded `user.password.set {"via":"admin"}` with alice as actor.

### 4. Deleting opens the code window, verified or not

Without it, a user with an unverified address and no passkey would be stuck: no password, and the
sign-in code goes only to a verified address or within a window. The proposal's §3 lists "password
deletion" among the events that open it.

### 5. Send sign-in ends nothing

The brief listed "each action ends the user's sessions"; §9 req. 15 speaks of credential changes
("a password set or deleted, a factor added, replaced or removed"). Send sign-in changes no credential:
ending the sessions of a user who is merely being reminded where to sign in would be a surprise, and a
second mail ("settings changed") beside the welcome mail says nothing new. Kept as sign-in-by-code
built it.

### 6. No password: 409, not an idempotent 204

A 204 would record an event and mail the user about a change that did not happen. The app offers the
action only when `has_password` is true, so the 409 is only seen in a race.

## Rejected

- "Also remove second factors" as a checkbox in the delete dialog (proposal §10): "Remove…" is one row
  below.
- A generic `DELETE /api/users/{id}/credentials`: two clear endpoints read better in the audit and the
  permissions table.
