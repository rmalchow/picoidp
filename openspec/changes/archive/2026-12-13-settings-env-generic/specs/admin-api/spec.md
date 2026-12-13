## MODIFIED Requirements

### Requirement: Theme administration
`GET /api/theme` SHALL return the default theme and `GET /api/clients/{id}/theme` the client's theme: its
own values, empty or `null` where it inherits, a URL and content type for each stored image, its last
change, and its configured fields, each with its source (`IDP_SETTINGS_FILE` or the variable's name).
The default's answer SHALL also give the fields clients may override. A client's answer SHALL also give
the fields the client may not override, and the default theme's values as the default's answer gives
them. A path id that names no client SHALL be answered with 404.

`PATCH` of either SHALL change the texts, the accent, the font, the corners, the shadow and the background
preset the body names; an empty string SHALL
make a field inherit again, and a field set to `null` SHALL be refused with 400 naming it. The default's
`PATCH` SHALL also replace the fields clients may override, given as `overridable`, a list of field
names; a list naming a field that is not a theme field SHALL be refused with 422 naming `overridable`,
and a client's `PATCH` naming `overridable` SHALL be refused with 400.

`PUT` of `…/logo` or `…/background` under either SHALL take the image as the request body, declared by
its content type, and set it under the theme image rules, reading the body only after the caller's
permission has been checked; `DELETE` SHALL remove it. A background preset and a background image
SHALL replace each other as the theme rules state; a preset SHALL be configured or locked when the
background is. A body over 2 MiB SHALL be refused with 413, and a
value or image the rules refuse with 422, each naming the field.

The following SHALL be refused with 409 naming the field, without reading an image body, and nothing
SHALL change:

- a write giving a configured field, `overridable` included, another value than the configured one, and
  a `PUT` or `DELETE` of a configured image, saying it is set by configuration;
- otherwise, setting a client's field that the client may not override to a value other than its current
  one, and a `PUT` of such an image.

Emptying a field the client may not override, and a `DELETE` of such an image, SHALL be accepted when it
is not configured. Every write SHALL answer with the resulting theme as `GET` would, configured values
and fields included.

#### Scenario: Client theme read
- **WHEN** an administrator holding `read` on crm requests `GET /api/clients/{crm}/theme` while crm's theme sets only the heading `Sign in to Sales CRM`
- **THEN** the response holds that heading, empty wordmark, message and accent, and `null` logo and background

#### Scenario: Default read with overrides
- **WHEN** the default does not let clients override the logo and the background, and `GET /api/theme` is requested
- **THEN** the response gives the overridable fields `wordmark`, `heading`, `message`, `accent`, `font`

#### Scenario: Client read carries the default
- **WHEN** carol, holding `read` on crm and nothing on the root folder, requests `GET /api/clients/{crm}/theme` while the default theme has the wordmark `ACME` and does not let clients override the logo
- **THEN** the response gives the default's wordmark `ACME` and lists `logo` as not overridable

#### Scenario: Field made to inherit
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"accent": ""}`
- **THEN** crm's sign-in page shows the default theme's accent

#### Scenario: Font patched
- **WHEN** an administrator holding `write` on the root folder patches the default theme with `{"font": "noto-sans"}`
- **THEN** the response gives the font `noto-sans`, and `GET /api/theme` gives it too

#### Scenario: Null refused
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"heading": null}`
- **THEN** the response is 400 naming `heading`, and crm's theme is unchanged

#### Scenario: Overrides replaced
- **WHEN** an administrator holding `write` on the root folder patches the default theme with `{"overridable": ["heading", "wordmark"]}`
- **THEN** the response gives the overridable fields `wordmark`, `heading`

#### Scenario: Unknown overridable field
- **WHEN** an administrator patches the default theme with `{"overridable": ["heading", "require_mfa"]}`
- **THEN** the response is 422 naming `overridable`, and the default theme is unchanged

#### Scenario: Overridable not on a client
- **WHEN** an administrator patches crm's theme with `{"overridable": []}`
- **THEN** the response is 400

#### Scenario: Locked field refused
- **WHEN** the default does not let clients override the accent, crm has no own accent, and an administrator holding `write` on crm patches crm's theme with `{"accent": "#c2410c"}`
- **THEN** the response is 409 naming `accent`, and crm's theme is unchanged

#### Scenario: Locked field emptied
- **WHEN** crm keeps its own accent `#c2410c` while the default does not let clients override the accent, and an administrator holding `write` on crm patches crm's theme with `{"accent": ""}`
- **THEN** the response is 200, and crm stores no own accent

#### Scenario: Locked image upload
- **WHEN** the default does not let clients override the logo and an administrator holding `write` on crm puts a PNG to `/api/clients/{crm}/theme/logo`
- **THEN** the response is 409 naming `logo` and the body is not read

#### Scenario: Locked image removed
- **WHEN** crm keeps its own logo while the default does not let clients override the logo, and an administrator holding `write` on crm deletes `/api/clients/{crm}/theme/logo`
- **THEN** the response is 200, and crm stores no own logo

#### Scenario: Upload without permission
- **WHEN** carol, holding `read` but not `write` on crm, puts a 2 MiB PNG to `/api/clients/{crm}/theme/logo`
- **THEN** the response is 403 and crm's logo is unchanged

#### Scenario: Logo uploaded
- **WHEN** an administrator holding `write` on the root folder puts a PNG with `Content-Type: image/png` to `/api/theme/logo`
- **THEN** the response is 200 and its `logo.url` serves the stored logo

#### Scenario: Upload too large
- **WHEN** a 3 MiB JPEG is put to `/api/clients/{crm}/theme/background`
- **THEN** the response is 413 naming `background`, and crm's background is unchanged

#### Scenario: Not a client
- **WHEN** an administrator holding `admin` on the root folder requests `GET /api/clients/{alice}/theme` for the user alice
- **THEN** the response is 404

#### Scenario: Configured fields reported
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, the settings file sets `default.wordmark: ACME`, and an administrator holding `read` on the root folder requests `GET /api/theme`
- **THEN** the response holds the accent `#0b5cad` and the wordmark `ACME`, and names `IDP_SETTING_ACCENT` as the accent's source and `IDP_SETTINGS_FILE` as the wordmark's

#### Scenario: Configured overrides reported
- **WHEN** the settings file sets `default.theme_overridable: [heading]` and `GET /api/theme` is requested
- **THEN** the response gives the overridable fields `heading` and names `IDP_SETTINGS_FILE` as the source of `overridable`

#### Scenario: Configured overrides refused
- **WHEN** the settings file sets `default.theme_overridable: [heading]` and an administrator patches the default theme with `{"overridable": ["heading", "message"]}`
- **THEN** the response is 409 naming `overridable`

#### Scenario: Nothing configured
- **WHEN** no setting is configured and `GET /api/clients/{crm}/theme` is requested
- **THEN** the response names no configured field

#### Scenario: Configured field refused
- **WHEN** the settings file sets `clients.crm.heading: Sign in to Sales CRM` and an administrator holding `write` on crm patches crm's theme with `{"heading": "CRM", "accent": "#c2410c"}`
- **THEN** the response is 409 naming `heading`, and crm's theme is unchanged

#### Scenario: Configured value repeated
- **WHEN** the settings file sets `clients.crm.heading: Sign in to Sales CRM` and an administrator holding `write` on crm patches crm's theme with `{"heading": "Sign in to Sales CRM", "accent": "#c2410c"}`
- **THEN** the response is 200 with crm's accent `#c2410c`, and one `theme.update` event records the accent alone

#### Scenario: Write answer keeps configured fields
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, while the stored default accent is `#c2410c`, and an administrator holding `write` on the root folder patches the default theme with `{"wordmark": "ACME"}`
- **THEN** the response is 200 with the wordmark `ACME`, the accent `#0b5cad`, and `IDP_SETTING_ACCENT` as the accent's source

#### Scenario: Configured logo upload
- **WHEN** the default's logo is configured and an administrator holding `write` on the root folder puts a PNG to `/api/theme/logo`
- **THEN** the response is 409 naming `logo` and the body is not read

#### Scenario: Looks patched
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"background_preset": "grid", "corners": "large", "shadow": "strong"}`
- **THEN** the response gives the background preset `grid`, the corners `large` and the shadow `strong`

#### Scenario: Preset over an uploaded background
- **WHEN** crm has a background image and an administrator holding `write` on crm patches crm's theme with `{"background_preset": "aurora"}`
- **THEN** the response gives the background preset `aurora` and a `null` background

#### Scenario: Configured background refuses a preset
- **WHEN** the default's background image is configured and an administrator patches the default theme with `{"background_preset": "dots"}`
- **THEN** the response is 409 naming `background`, and the default theme is unchanged

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the sign-in setting:

- each field's stored value, `null` where unset, and its effective value, built-ins and configured values
  included, `second_factor_methods` and `admin_second_factor_methods` as lists;
- `enrolment`: the number of enabled users by the second factors they hold, as `totp_only`,
  `passkey_only`, `both` and `none`;
- the clients other than the built-in admin client whose principals list the effective sign-up folder or
  a folder above it, none where there is no existing effective folder;
- every existing folder it refers to, as a related object;
- the configured fields, each with its source (`IDP_SETTINGS_FILE` or the variable's name).

A sign-up folder that does not exist SHALL be given by its id alone, and a configured one that was not
found as `null` wherever it is given, naming no related object.

`PATCH /api/policy` SHALL change the fields the body names, `null` unsetting a field. A
`second_factor_methods` or `admin_second_factor_methods` that is neither `null` nor a list naming `totp`
and `passkey` each at most once SHALL be refused with 422 naming the field. The empty
`second_factor_methods` SHALL leave users no method to enrol; the empty `admin_second_factor_methods`
SHALL mean the server's methods. `admin_require_second_factor` SHALL be given with its effective value
and its configured source, never a stored one, and any write naming it SHALL be refused with 409 saying
it is set only by configuration. A sign-up folder SHALL be given as a folder id; one that is not a folder
on which the caller holds `create` SHALL be refused with 422 naming `signup_folder_id`. Giving a
configured field another value than the configured one, `null` included unless the configured sign-up
folder was not found, SHALL be refused with 409 naming the field and saying it is set by configuration.

A change after which the caller's admin session would not meet the admin app's effective requirement
SHALL be refused with 403, saying to sign in with what that setting accepts first. The refusal SHALL name
`passkey_first_factor` or `admin_refuse_passkey_alone` where the session was made with a passkey alone
and a passkey alone would no longer be accepted, and otherwise the first changed field among
`second_factor_methods`, `second_factor_user_verification`, `mail_fallback`,
`admin_second_factor_methods`, `admin_require_user_verification` and `admin_refuse_mail_fallback`.

A refused change SHALL change nothing. Every write SHALL answer with the resulting setting as `GET`
would. Every change SHALL record one `policy.update` event in the same transaction, targeting the root
folder and naming each changed field with its old and new value; a change that changes nothing SHALL
record nothing. There SHALL be no sign-in setting of a client; a client's own requirement is part of the
client.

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
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]` is set and `GET /api/policy` is requested
- **THEN** the response gives `second_factor_methods` `["passkey"]` and names `IDP_SETTING_SECOND_FACTOR_METHODS` as its source

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]` is set and an administrator holding `write` on the root folder patches the setting with `{"second_factor_methods": ["totp"]}`
- **THEN** the response is 409 naming `second_factor_methods` and saying it is set by configuration, and the setting is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the setting with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored
