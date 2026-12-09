## MODIFIED Requirements

### Requirement: Caller
In both layouts, the caller SHALL be the user of the request's admin session, provided its stored
factor kinds meet the admin app's effective requirement at the time of the request; the idp session
cookie SHALL NOT make anyone the caller, and on the admin host it SHALL be neither read nor set. An
admin session that does not meet that requirement SHALL be answered as no caller and SHALL NOT be ended by that. A cookie that names
no valid admin session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her admin session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Idp session alone
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends only her idp session cookie to `GET /api/session`
- **THEN** it is answered with 401

#### Scenario: Ended admin session
- **WHEN** a request carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: Requirement not met
- **WHEN** alice's admin session's factors are `password totp`, and tess sets `admin_second_factor_methods` to `[passkey]`
- **THEN** alice's next `GET /api/session` is answered with 401, and her idp session remains valid for the profile app

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Strict) holding 256 random bits, stored only as a hash, and SHALL be made only by
redeeming a code of the built-in admin client whose idp session proved a factor its user holds within
the last 5 minutes. It SHALL record the factor kinds of the sign-in it was made from. It SHALL end after
1 hour without a request, 8 hours after it was made, with the idp session it was made from, whichever
way that session ends, when its user is no longer active, when the browser holding it enters the
administration again, and when a password of its user is set or deleted or a factor added, replaced or
removed, or recovery codes issued, whoever does it and from whichever session, except that a change in
My profile keeps the admin sessions made from the idp session making it; it SHALL NOT become valid
again. Each use of an admin session SHALL count as a use of that idp session. Its code
SHALL be usable once. An admin session whose factor kinds do not meet the admin app's effective
requirement SHALL NOT make its user the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin app for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart, within 8 hours of entering
- **THEN** her idp session and her admin session are both still valid

#### Scenario: An hour away
- **WHEN** alice's admin session made no request for an hour
- **THEN** a request carrying it is answered with 401

#### Scenario: Eight hours
- **WHEN** an admin session was made 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was made from her password and TOTP code, and `second_factor_methods` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Factor removed in My profile
- **WHEN** alice removes her authenticator app in My profile, from the idp session her admin session was made from
- **THEN** her admin session and her idp session remain

#### Scenario: Factor removed by an administrator
- **WHEN** carol removes alice's second factors while alice has an admin session
- **THEN** alice's admin session has ended

#### Scenario: Entered again
- **WHEN** alice's browser holds an admin session and enters the administration again
- **THEN** the earlier admin session has ended

#### Scenario: Proof too old
- **WHEN** alice's idp session last proved a factor 6 minutes ago and a code of `idp-admin` issued earlier is redeemed
- **THEN** no admin session is made

### Requirement: Client administration
Creating a confidential client and `POST /api/clients/{id}/secret` SHALL return the client's new secret
in that response only; rotating the secret of a public client SHALL be refused with 409.
A client SHALL carry `send_groups`, whether it sends the groups claim, true unless created with `false`.
A client SHALL carry its sign-in requirement as `require_second_factor`, `second_factor_methods` (a
list, `[]` for the server's), `require_user_verification`, `refuse_passkey_alone` and
`refuse_mail_fallback`, settable on creation and by update; a refused value SHALL be answered with 422
naming the field. Every client answer SHALL also carry `server_requirement`, the effective values of
`second_factor_required`, `second_factor_methods`, `second_factor_user_verification`,
`passkey_first_factor` and `mail_fallback` at the time of the answer, whatever the caller may read of the sign-in setting.
`GET /api/clients/{id}/principals` SHALL list the client's principals as rows, each with the principal's
id and kind and when it was added, newest first, paged by the listing cursor with `after` naming a
principal, as `{items, next, total}`; `kind`, repeatable, SHALL keep principals of those kinds, and `q`
SHALL keep principals the caller can read that match it as search matches them.
`POST /api/clients/{id}/principals` SHALL add the user, group or folder the body names to the client's
principals, changing nothing when it is already listed; a client named as principal SHALL be answered with
422. `DELETE /api/clients/{id}/principals/{principal}` SHALL remove one principal, and SHALL be answered
with 404 when it is not listed. Both SHALL answer with the client.

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on `wiki` rotates its secret
- **THEN** the response carries the new secret, and a later `GET` of `wiki` does not

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` and `read` on `staff/engineering` posts `{"principal_id": "<staff/engineering>"}` to `/api/clients/{wiki}/principals`
- **THEN** the response is 200, and `GET /api/clients/{wiki}/principals` lists a row naming `staff/engineering` with kind `folder`

#### Scenario: Added twice
- **WHEN** `wiki` lists `wiki-editors` and an administrator holding `write` on `wiki` and `read` on `wiki-editors` adds it again
- **THEN** the response is 200, `wiki` lists `wiki-editors` once, and no event is recorded

#### Scenario: Unreadable principal removed
- **WHEN** `wiki` lists `wiki-editors`, and an administrator holding `write` on `wiki` but not `read` on `wiki-editors` deletes `/api/clients/{wiki}/principals/{wiki-editors}`
- **THEN** the response is 200 and `wiki` no longer lists `wiki-editors`

#### Scenario: Concurrent edits kept
- **WHEN** `wiki` lists `wiki-editors`, one administrator adds `staff/engineering` and another, from an earlier read, removes `wiki-editors`
- **THEN** `wiki` lists exactly `staff/engineering`

#### Scenario: Removing an unlisted principal
- **WHEN** `wiki` does not list carol and an administrator holding `write` on `wiki` deletes `/api/clients/{wiki}/principals/{carol}`
- **THEN** the response is 404

#### Scenario: Client as principal
- **WHEN** an administrator holding `write` on `wiki` and `read` on the client `crm` adds `crm` to the principals of `wiki`
- **THEN** the response is 422 naming `principal_id`, and `wiki` is unchanged

#### Scenario: Principals listed, readable or not
- **WHEN** carol, holding `read` on `wiki` and on `staff/engineering` but not on the group `wiki-editors`, requests `GET /api/clients/{wiki}/principals` while `wiki` lists both, `wiki-editors` added last
- **THEN** the rows are `wiki-editors` with kind `group`, then `staff/engineering` with kind `folder`, the total is 2, and no name is returned

#### Scenario: Principals filtered by text
- **WHEN** carol, as above, requests `GET /api/clients/{wiki}/principals?q=edit`
- **THEN** no row is returned, since the only matching principal is one she cannot read

#### Scenario: Requirement set
- **WHEN** an administrator holding `write` on GitLab patches it with `{"require_second_factor": true, "second_factor_methods": ["passkey"]}` while the server's methods are `[totp, passkey]`
- **THEN** the response gives both as sent, and a `client.update` event records both changes

#### Scenario: Method the server does not allow
- **WHEN** the server's `second_factor_methods` is `[totp]` and an administrator holding `write` on GitLab patches it with `{"second_factor_methods": ["passkey"]}`
- **THEN** the response is 422 naming `second_factor_methods`, and GitLab is unchanged

#### Scenario: Server's floor in the answer
- **WHEN** carol, holding `read` on Harbor but not on the root folder, requests `GET` of Harbor while the server requires a second factor
- **THEN** the answer's `server_requirement` gives `second_factor_required` true

#### Scenario: Groups sent by default
- **WHEN** an administrator creates the client `crm` without naming `send_groups`
- **THEN** `GET` of `crm` answers `"send_groups": true`

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the sign-in setting: each field's stored value, `null` where unset, each
field's effective value, built-ins and configured values included, `second_factor_methods` and
`admin_second_factor_methods` as lists; the
number of enabled users by the second factors they hold, as `enrolment` with `totp_only`,
`passkey_only`, `both` and `none`; the clients other than the built-in admin client whose principals
list the effective sign-up folder or a folder above it, none where there is no existing effective
folder; and every existing folder it refers to as a related object. A sign-up folder that does not
exist SHALL be given by its id alone, and a configured one that was not found as `null` wherever it is
given, naming no related object. It SHALL name the configured fields, each with its source:
`IDP_SETTINGS_FILE` or the variable's name. `PATCH /api/policy` SHALL change the fields the body names,
`null` unsetting a field. A `second_factor_methods` or `admin_second_factor_methods` that is not a list
naming `totp` and `passkey` each at most once, or `null`, SHALL be refused with 422 naming the field;
the empty `second_factor_methods` SHALL leave users no method to enrol, and the empty
`admin_second_factor_methods` SHALL mean the server's methods. `admin_require_second_factor` SHALL be
given with its effective value and its configured source, never a stored one, and any write naming it
SHALL be refused with 409 saying it is set only by configuration. A sign-up folder SHALL be given as a folder id; one that is not a
folder on which the caller holds `create` SHALL be refused with 422 naming `signup_folder_id`. Giving a
configured field another value than the configured one, `null` included unless the configured sign-up
folder was not found, SHALL be refused with 409 naming the field and saying it is set by
configuration. A change after which the caller's admin session would not meet the admin app's effective
requirement SHALL be refused with 403, saying to sign in with what that setting accepts first: naming
`passkey_first_factor` or `admin_refuse_passkey_alone` where the session was made with a passkey alone
and a passkey alone would no longer be accepted, and otherwise the first changed field among
`second_factor_methods`, `second_factor_user_verification`, `mail_fallback`,
`admin_second_factor_methods`, `admin_require_user_verification` and `admin_refuse_mail_fallback`. A refused change SHALL
change nothing. Every write SHALL answer with the resulting setting as `GET` would. Every change SHALL
record one `policy.update` event in the same transaction, targeting the root folder and naming each
changed field with its old and new value; a change that changes nothing SHALL record nothing. There
SHALL be no sign-in setting of a client; a client's own requirement is part of the client.

#### Scenario: Nothing stored
- **WHEN** nothing is stored or configured and an administrator holding `read` on the root folder requests `GET /api/policy`
- **THEN** the response holds every stored sign-in field null and gives the effective values `second_factor_required` true, `second_factor_methods` `["totp","passkey"]`, `second_factor_user_verification` false, `mail_fallback` false, `passkey_first_factor` false, `admin_require_second_factor` true and `admin_second_factor_methods` `[]`

#### Scenario: Break-glass field not writable
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"admin_require_second_factor": false}`
- **THEN** the response is 409 naming `admin_require_second_factor` and saying it is set only by configuration, and the setting is unchanged

#### Scenario: Enrolment counts
- **WHEN** of the enabled users, three hold only a TOTP secret, two only passkeys, one both and four neither, and a disabled user holds a TOTP secret
- **THEN** `GET /api/policy` gives `enrolment` `{"totp_only": 3, "passkey_only": 2, "both": 1, "none": 4}`

#### Scenario: Methods changed
- **WHEN** alice, holding `write` on the root folder and a session of `password passkey`, patches the setting with `{"second_factor_methods": ["passkey"], "mail_fallback": true}`
- **THEN** the response gives both, and a `policy.update` event names alice, targets the root folder and records `second_factor_methods` null → `["passkey"]` and `mail_fallback` null → true

#### Scenario: Setting the caller would not meet
- **WHEN** bob, holding `write` on the root folder and a session of `password totp`, patches the setting with `{"second_factor_methods": ["passkey"]}`
- **THEN** the response is 403 naming `second_factor_methods`, and the setting is unchanged

#### Scenario: Admin app tightened past the caller
- **WHEN** bob, holding `write` on the root folder and a session of `password totp`, patches the setting with `{"admin_second_factor_methods": ["passkey"]}`
- **THEN** the response is 403 naming `admin_second_factor_methods`, and the setting is unchanged

#### Scenario: Admin app tightened
- **WHEN** alice, holding `write` on the root folder and a session of `password passkey passkey_uv`, patches the setting with `{"admin_second_factor_methods": ["passkey"], "admin_require_user_verification": true}`
- **THEN** the response gives both, and the admin app counts only a passkey with user verification from then on

#### Scenario: Requiring no second factor keeps the admin app's
- **WHEN** an administrator patches the setting with `{"second_factor_required": false}`
- **THEN** the change is stored, and the admin app still requires a second factor

#### Scenario: Passkey sign-in switched off from a passwordless session
- **WHEN** `passkey_first_factor` is on, and alice, holding `write` on the root folder and a session made with her passkey alone, patches the setting with `{"passkey_first_factor": false}`
- **THEN** the response is 403 naming `passkey_first_factor`, and the setting is unchanged

#### Scenario: Unknown method
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"second_factor_methods": ["mail"]}`
- **THEN** the response is 422 naming `second_factor_methods`, and the setting is unchanged

#### Scenario: Former field
- **WHEN** an administrator patches the setting with `{"second_factors": ["totp"]}`
- **THEN** the response is 400, and the setting is unchanged

#### Scenario: Older former field
- **WHEN** an administrator patches the setting with `{"sign_in": "password"}`
- **THEN** the response is 400, and the setting is unchanged

#### Scenario: No client path
- **WHEN** an administrator requests `GET /api/clients/{crm}/policy`
- **THEN** the response is 404

#### Scenario: Sign-up folder set
- **WHEN** an administrator holding `write` on the root folder and `create` on `signups` patches the setting with `{"allow_signup": true, "signup_folder_id": "<signups>"}`
- **THEN** the response gives both as stored and effective values and names `signups` as a related object

#### Scenario: Sign-up folder without create
- **WHEN** an administrator holding `write` on the root folder but not `create` on `staff` patches the setting with `{"signup_folder_id": "<staff>"}`
- **THEN** the response is 422 naming `signup_folder_id`, and the setting is unchanged

#### Scenario: Clients admitting sign-ups
- **WHEN** the effective sign-up folder is `/people/signups`, wiki's principals list the folder `/people`, and crm's are the group `sales`
- **THEN** `GET /api/policy` lists wiki and not crm as the clients admitting users of the sign-up folder

#### Scenario: Deleted sign-up folder
- **WHEN** the sign-up folder was deleted and `GET /api/policy` is requested
- **THEN** the response gives the folder's id and names no related object for it

#### Scenario: Configured fields reported
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=passkey` is set and `GET /api/policy` is requested
- **THEN** the response gives `second_factor_methods` `["passkey"]` and names `IDP_SETTING_SECOND_FACTOR_METHODS` as its source

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=passkey` is set and an administrator holding `write` on the root folder patches the setting with `{"second_factor_methods": ["totp"]}`
- **THEN** the response is 409 naming `second_factor_methods` and saying it is set by configuration, and the setting is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the setting with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored
