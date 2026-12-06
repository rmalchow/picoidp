## MODIFIED Requirements

### Requirement: Theme administration
`GET /api/theme` SHALL return the default theme and `GET /api/clients/{id}/theme` the client's theme: its
own values, empty or `null` where it inherits, with a URL and content type for each stored image, its
last change, and its configured fields, each with its source: `IDP_SETTINGS_FILE` or the variable's
name. The default's answer SHALL also give the fields clients may override; a client's answer SHALL also
give the fields the client may not override and the default theme's values as the default's answer gives
them. `PATCH` of either SHALL change the texts, the accent and the font the body names, an empty string
making a field inherit again; a field set to `null` SHALL be refused with 400 naming it. The default's
`PATCH` SHALL also replace the fields clients may override, given as `overridable`, a list of field names;
a list naming a field that is not a theme field SHALL be refused with 422 naming `overridable`, and a
client's `PATCH` naming `overridable` SHALL be refused with 400. `PUT` of `…/logo` or `…/background` under
either SHALL take the image as the request body, declared by its content type, and set it under the theme
image rules, reading the body only after the caller's permission has been checked; `DELETE` SHALL remove
it. A body over 2 MiB SHALL be refused with 413 and a value or image the
rules refuse with 422, each naming the field. A write giving a configured field another value than the
configured one, `overridable` included, and a `PUT` or `DELETE` of a configured image, SHALL be refused
with 409 naming the field and saying it is set by configuration, without reading an image body, and
nothing SHALL change. Otherwise, setting a client's field that the client may not override to a value
other than its current one, and a `PUT` of such an image, SHALL be refused with 409 naming the field,
without reading an image body, and nothing SHALL change; emptying such a field and a `DELETE` of such an
image SHALL be accepted. Every write SHALL answer with the resulting theme as `GET` would, configured
values and fields included. A path id that names no client SHALL be answered with 404.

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
- **WHEN** `IDP_SETTING_ACCENT=#0b5cad` is set, the settings file sets `default.wordmark: ACME`, and an administrator holding `read` on the root folder requests `GET /api/theme`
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
- **WHEN** `IDP_SETTING_ACCENT=#0b5cad` is set while the stored default accent is `#c2410c`, and an administrator holding `write` on the root folder patches the default theme with `{"wordmark": "ACME"}`
- **THEN** the response is 200 with the wordmark `ACME`, the accent `#0b5cad`, and `IDP_SETTING_ACCENT` as the accent's source

#### Scenario: Configured logo upload
- **WHEN** the default's logo is configured and an administrator holding `write` on the root folder puts a PNG to `/api/theme/logo`
- **THEN** the response is 409 naming `logo` and the body is not read
