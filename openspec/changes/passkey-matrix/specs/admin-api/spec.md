## MODIFIED Requirements

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the default sign-in policy: each field's own value, `null` where unset,
each field's effective value, and the fields clients may override. `GET /api/clients/{id}/policy` SHALL
return the client's own values, `null` where unset, the fields it may not override, each field's
effective value, the default's effective value of each field, and whether the
client's principals admit users of its effective sign-up folder, by listing it or a folder above it. Both
SHALL list, as related objects, the clients other than the built-in admin client whose principals list
the effective sign-up folder or a folder above it, none where there is no existing effective folder. Both
SHALL name every existing folder they refer to as a related object; a sign-up folder that does not
exist SHALL be given by its id alone, and a configured one that was not found as `null` wherever it is
given, naming no related object. Both SHALL name
the policy's configured fields, `overridable` included, each with its source: `IDP_SETTINGS_FILE` or the
variable's name. `PATCH` of either
SHALL change the fields the body names, `null` unsetting a field, and the default's `PATCH` SHALL also
replace the overridable fields, given as a list of field names. A sign-up folder SHALL be given as a
folder id; one that is not a folder on which the caller holds `create` SHALL be refused with 422 naming
`signup_folder_id`. A passkey use other than `sign-in`, `second-factor`, `none` or `null` SHALL be
refused with 422 naming the field. An `overridable` list naming a field that
is not a policy field SHALL be refused with 422 naming `overridable`; a client's `PATCH` naming
`overridable` SHALL be refused with 400. Giving a configured field, `overridable` included, another value
than the configured one, `null` included unless the configured sign-up folder was not found, SHALL be
refused with 409 naming the field and saying it is set by configuration, and nothing SHALL change. Otherwise, setting a client's field that the client may not
override to a value other than its current one SHALL be refused with 409 naming the field, and nothing SHALL change;
unsetting it SHALL be accepted. Every write SHALL answer
with the resulting policy as `GET` would, configured values and fields included. A path id that names no client SHALL be answered with 404. Every change SHALL
record one `policy.update` event in the same transaction, targeting the client for a client's policy and
the root folder for the default, naming each changed field with its old and new value; a change that
changes nothing SHALL record nothing.

#### Scenario: Default read
- **WHEN** an administrator holding `read` on the root folder requests `GET /api/policy` while the default requires a second factor and lets clients override it
- **THEN** the response holds `require_mfa` true, `require_passkey` null and the overridable fields `require_mfa`

#### Scenario: Client read with a locked value
- **WHEN** the default requires a second factor and does not let clients override it, crm's own `require_mfa` is false, and an administrator holding `read` on crm requests `GET /api/clients/{crm}/policy`
- **THEN** the response holds `require_mfa` false, lists `require_mfa` as not overridable, and gives its effective value as true

#### Scenario: Built-in passkey uses read
- **WHEN** the default sets no passkey use and an administrator holding `read` on the root folder requests `GET /api/policy`
- **THEN** the response holds `passkey_key` null and gives its effective value as `second-factor`

#### Scenario: Passkey use overridden
- **WHEN** the default lets clients override `passkey_synced_uv`, and an administrator holding `write` on hr patches hr's policy with `{"passkey_synced_uv": "second-factor"}`
- **THEN** the response gives `passkey_synced_uv` as hr's own and effective value `second-factor`, and a `policy.update` event records `passkey_synced_uv` null → `second-factor`

#### Scenario: Unknown passkey use
- **WHEN** an administrator holding `write` on the root folder patches the default with `{"passkey_key": "always"}`
- **THEN** the response is 422 naming `passkey_key`, and the default is unchanged

#### Scenario: Locked field refused
- **WHEN** an administrator holding `write` on crm patches crm's policy with `{"require_mfa": true}` while the default does not let clients override `require_mfa`
- **THEN** the response is 409 naming `require_mfa`, and crm's policy is unchanged

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own `require_mfa` false while the default does not let clients override it, and an administrator holding `write` on crm patches crm's policy with `{"require_mfa": null}`
- **THEN** the response is 200, and crm stores no own `require_mfa`

#### Scenario: Unknown overridable field
- **WHEN** an administrator holding `write` on the root folder patches the default with `{"overridable": ["require_mfa", "colour"]}`
- **THEN** the response is 422 naming `overridable`, and the default is unchanged

#### Scenario: Overridable not on a client
- **WHEN** an administrator patches crm's policy with `{"overridable": []}`
- **THEN** the response is 400

#### Scenario: Change audited
- **WHEN** carol, holding `write` on crm, sets crm's `require_passkey` from unset to true
- **THEN** a `policy.update` event names carol as actor, targets crm and records `require_passkey` null → true

#### Scenario: Not a client
- **WHEN** an administrator holding `admin` on the root folder requests `GET /api/clients/{alice}/policy` for the user alice
- **THEN** the response is 404

#### Scenario: Sign-up folder set
- **WHEN** an administrator holding `write` on crm and `create` on `crm-signups` patches crm's policy with `{"allow_signup": true, "signup_folder_id": "<crm-signups>"}` while the default lets clients override both
- **THEN** the response gives both as crm's own and effective values and names `crm-signups` as a related object

#### Scenario: Sign-up folder without create
- **WHEN** an administrator holding `write` on crm but not `create` on `staff` patches crm's policy with `{"signup_folder_id": "<staff>"}`
- **THEN** the response is 422 naming `signup_folder_id`, and crm's policy is unchanged

#### Scenario: Sign-up folder not admitted
- **WHEN** crm's effective sign-up folder is `signups` and crm's principals are the groups `sales` and `finance`
- **THEN** crm's policy answer says that its principals do not admit users of its sign-up folder

#### Scenario: Clients admitting sign-ups
- **WHEN** the default's effective sign-up folder is `/people/signups`, wiki's principals list the folder `/people`, and crm's are the group `sales`
- **THEN** `GET /api/policy` lists wiki and not crm as the clients admitting users of the sign-up folder

#### Scenario: Deleted sign-up folder
- **WHEN** the default's sign-up folder was deleted and `GET /api/policy` is requested
- **THEN** the response gives the folder's id and names no related object for it

#### Scenario: Configured fields reported
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set, the settings file sets `default.overridable: [require_mfa]`, and `GET /api/policy` is requested
- **THEN** the response holds `require_mfa` true and the overridable fields `require_mfa`, and names `IDP_SETTING_REQUIRE_MFA` as the source of `require_mfa` and `IDP_SETTINGS_FILE` as that of `overridable`

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set and an administrator holding `write` on the root folder patches the default with `{"require_mfa": false}`
- **THEN** the response is 409 naming `require_mfa` and saying it is set by configuration, and the default is unchanged

#### Scenario: Configured field unset refused
- **WHEN** the settings file sets `clients.crm.require_passkey: true` and an administrator holding `write` on crm patches crm's policy with `{"require_passkey": null}`
- **THEN** the response is 409 naming `require_passkey`, and crm's policy is unchanged

#### Scenario: Configured overridable refused
- **WHEN** the settings file sets `default.overridable: [require_mfa]` and an administrator patches the default with `{"overridable": ["require_mfa", "allow_signup"]}`
- **THEN** the response is 409 naming `overridable`

#### Scenario: Configured lock governs
- **WHEN** the settings file sets `default.overridable: []` while the stored list holds `require_mfa`, and an administrator holding `write` on crm patches crm's policy with `{"require_mfa": true}`
- **THEN** the response is 409 naming `require_mfa`, and crm's policy is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the default with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored

#### Scenario: Policy write answer
- **WHEN** the settings file sets `default.overridable: []`, and an administrator holding `write` on crm patches crm's policy with `{"require_mfa": null}`
- **THEN** the response lists every policy field as not overridable, names no configured field of crm, and gives the effective values with the default's configured values
