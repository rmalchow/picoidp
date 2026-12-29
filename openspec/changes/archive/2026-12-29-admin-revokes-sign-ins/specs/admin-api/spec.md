## ADDED Requirements

### Requirement: User sign-ins over the API
`GET /api/users/{id}/sign-ins` SHALL list the user's sign-ins at clients that hold a refresh token and
have not ended, of every grant type, without the admin app's sessions, each with a reference that is not
the sign-in's id, the client's client id and name, its kind (`browser` or `device`), the time it was
allowed, the time of its last use and the time it ends. `DELETE /api/users/{id}/sign-ins/{ref}` SHALL
revoke that sign-in and SHALL answer 404 for a reference that is not one of that user's. `POST
/api/users/{id}/sign-ins/revoke-devices` SHALL revoke, in one transaction, every sign-in of the user made
by the device grant, including one whose device code has not been exchanged, SHALL leave the user's
sessions and other sign-ins unchanged, and SHALL answer with the number revoked for each client. All three
SHALL require the permission `credentials` on the user. A revocation SHALL be recorded with the
administrator as actor and the user as target: one sign-in as `user.sign_in.revoke` naming the client, all
device sign-ins as one `user.device_sign_ins.revoke` carrying the counts; when nothing was revoked nothing
SHALL be recorded. The user SHALL be mailed once that their sign-in settings changed. A device
authorization approved while the device sign-ins are revoked SHALL either be revoked and counted or stay
uncounted.

#### Scenario: List
- **WHEN** alice holds a sign-in of `wiki` made in the browser and one of `kubectl` made by the device grant, and an administrator with `credentials` on alice lists her sign-ins
- **THEN** the list has two entries, of kind `browser` and `device`, each with its last use

#### Scenario: Ending one
- **WHEN** the administrator deletes the entry of `kubectl`
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`, `wiki`'s succeeds, and a `user.sign_in.revoke` event names the administrator, alice and `kubectl`

#### Scenario: Ending all device sign-ins
- **WHEN** alice holds two device sign-ins of `picogit`, one of `kubectl` and a browser sign-in of `wiki`, and the administrator revokes her device sign-ins
- **THEN** the answer counts 2 for `picogit` and 1 for `kubectl`, their refreshes are refused, `wiki`'s refresh succeeds, alice's sessions are valid, and one `user.device_sign_ins.revoke` event carries the counts

#### Scenario: Approved and not yet exchanged
- **WHEN** alice has allowed `kubectl`'s device authorization, `kubectl` has not polled since, and the administrator revokes her device sign-ins
- **THEN** `kubectl`'s next poll is refused with `invalid_grant`

#### Scenario: Without the permission
- **WHEN** an administrator without `credentials` on alice calls any of the three
- **THEN** the request is refused as the other credential actions are, and nothing changes

#### Scenario: Foreign reference
- **WHEN** the administrator deletes `/api/users/{alice}/sign-ins/{ref}` with the reference of bob's sign-in
- **THEN** the response is 404 and bob's sign-in is unchanged
