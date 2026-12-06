## MODIFIED Requirements

### Requirement: Caller
Without `IDP_ADMIN_URL`, the caller SHALL be the user of the request's idp session, provided that
session's stored factor kinds meet the sign-in setting; a session that does not SHALL be answered as
no caller, and SHALL NOT be ended. On the admin host, the caller SHALL be the user of the request's
admin session, provided its stored factor kinds meet the setting, and the idp session cookie SHALL be
neither read nor set there. A cookie that names no valid session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her idp session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Ended admin session
- **WHEN** a request on the admin host carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: One host, setting not met
- **WHEN** `IDP_ADMIN_URL` is unset, a second factor is required, and alice's idp session's factors are `password`
- **THEN** `GET /api/session` is answered with 401, and her idp session remains valid for the profile app

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax) holding 256 random bits, stored only as a hash. It SHALL record the factor
kinds of the sign-in it was made from. It SHALL be valid only while the idp session it was signed in
through is valid, while its user is active, and for at most 8 hours after sign-in; it SHALL end with
that idp session, whichever way that session ends, and SHALL NOT become valid again. Each use of an
admin session SHALL count as a use of that idp session. Its code SHALL be usable once. An admin
session whose factor kinds do not meet the setting SHALL NOT make its user the caller, and SHALL NOT be
ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin host for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart
- **THEN** her idp session and her admin session are both still valid

#### Scenario: Eight hours
- **WHEN** an admin session was signed in 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was signed in with her password and TOTP code, and `second_factors` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Sign-out after a method was switched off
- **WHEN** alice's admin session no longer meets the setting and she confirms "Sign out" on the admin host
- **THEN** her idp session has ended and every sign-in made in it is revoked

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the sign-in setting: each field's stored value, `null` where unset, each
field's effective value, built-ins and configured values included, `second_factors` as a list; the
number of enabled users by the second factors they hold, as `enrolment` with `totp_only`,
`passkey_only`, `both` and `none`; the clients other than the built-in admin client whose principals
list the effective sign-up folder or a folder above it, none where there is no existing effective
folder; and every existing folder it refers to as a related object. A sign-up folder that does not
exist SHALL be given by its id alone, and a configured one that was not found as `null` wherever it is
given, naming no related object. It SHALL name the configured fields, each with its source:
`IDP_SETTINGS_FILE` or the variable's name. `PATCH /api/policy` SHALL change the fields the body names,
`null` unsetting a field. A `second_factors` that is not a list naming `totp`, `passkey` and `mail`
each at most once, or `null`, SHALL be refused with 422 naming `second_factors`; the empty list SHALL
switch every second factor off. A sign-up folder SHALL be given as a folder id; one that is not a
folder on which the caller holds `create` SHALL be refused with 422 naming `signup_folder_id`. Giving a
configured field another value than the configured one, `null` included unless the configured sign-up
folder was not found, SHALL be refused with 409 naming the field and saying it is set by
configuration. A change after which the caller's own sign-in would not meet the effective setting
SHALL be refused with 403 naming `second_factors`, and one after which passkeys could not sign in on
their own while the caller's sign-in was made without a password SHALL be refused with 403 naming
`passkey_sign_in`, each saying to sign in with what that setting accepts first. A refused change SHALL
change nothing. Every write SHALL answer with the resulting setting as `GET` would. Every change SHALL
record one `policy.update` event in the same transaction, targeting the root folder and naming each
changed field with its old and new value; a change that changes nothing SHALL record nothing. There
SHALL be no sign-in setting of a client.

#### Scenario: Nothing stored
- **WHEN** nothing is stored or configured and an administrator holding `read` on the root folder requests `GET /api/policy`
- **THEN** the response holds `second_factors` and `passkey_sign_in` null and gives their effective values `["totp","passkey"]` and false

#### Scenario: Enrolment counts
- **WHEN** of the enabled users, three hold only a TOTP secret, two only passkeys, one both and four neither, and a disabled user holds a TOTP secret
- **THEN** `GET /api/policy` gives `enrolment` `{"totp_only": 3, "passkey_only": 2, "both": 1, "none": 4}`

#### Scenario: Methods changed
- **WHEN** alice, holding `write` on the root folder and a session of `password passkey`, patches the setting with `{"second_factors": ["passkey", "mail"]}`
- **THEN** the response gives `second_factors` `["passkey","mail"]`, and a `policy.update` event names alice, targets the root folder and records `second_factors` null → `["passkey","mail"]`

#### Scenario: Setting the caller would not meet
- **WHEN** bob, holding `write` on the root folder and a session of `password totp`, patches the setting with `{"second_factors": ["passkey"]}`
- **THEN** the response is 403 naming `second_factors`, and the setting is unchanged

#### Scenario: Passkey sign-in switched off from a passwordless session
- **WHEN** `passkey_sign_in` is on, and alice, holding `write` on the root folder and a session made with her passkey alone, patches the setting with `{"passkey_sign_in": false}`
- **THEN** the response is 403 naming `passkey_sign_in`, and the setting is unchanged

#### Scenario: Unknown method
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"second_factors": ["sms"]}`
- **THEN** the response is 422 naming `second_factors`, and the setting is unchanged

#### Scenario: Former field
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
- **WHEN** `IDP_SETTING_SECOND_FACTORS=passkey` is set and `GET /api/policy` is requested
- **THEN** the response gives `second_factors` `["passkey"]` and names `IDP_SETTING_SECOND_FACTORS` as its source

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_SECOND_FACTORS=passkey` is set and an administrator holding `write` on the root folder patches the setting with `{"second_factors": ["totp"]}`
- **THEN** the response is 409 naming `second_factors` and saying it is set by configuration, and the setting is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the setting with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored
