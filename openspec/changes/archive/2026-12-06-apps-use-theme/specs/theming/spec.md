## MODIFIED Requirements

### Requirement: Theme files
The idp SHALL serve without authentication, for `{key}` being `default` or a client's object id, the
merged theme's stylesheet at `GET /theme/{key}.css` and the images stored for that theme at
`GET /theme/{key}/logo` and `GET /theme/{key}/background`, and SHALL answer 404 for a client without a stored theme, for an image not stored,
and for any other key. Sign-in pages SHALL link them with a version parameter derived from the served
content; the profile and admin apps SHALL link the default stylesheet without one, revalidating it at each load.
Each response SHALL carry an ETag derived from its content, and SHALL be cacheable for a year as immutable
only when its version parameter equals the content's version exactly, and to be revalidated otherwise,
a missing version parameter included. An unchanged image SHALL be revalidated without reading its
content. Images SHALL be
served with `X-Content-Type-Options: nosniff`, a Content-Security-Policy that sandboxes them, and
`Cross-Origin-Resource-Policy: same-origin`.

#### Scenario: Current version
- **WHEN** a page links `/theme/default.css?v=…` and that URL is requested
- **THEN** the response is `text/css` with `Cache-Control: public, max-age=31536000, immutable` and an ETag

#### Scenario: Stale version
- **WHEN** the default logo is replaced and its old URL is requested
- **THEN** the response is the new logo with `Cache-Control: no-cache`

#### Scenario: New logo, new URL
- **WHEN** crm's logo is replaced
- **THEN** crm's sign-in page links the logo under another URL than before

#### Scenario: Version prefix
- **WHEN** `/theme/default.css` is requested with `v` set to the first 4 digits of its current version
- **THEN** the response carries `Cache-Control: no-cache`

#### Scenario: No version
- **WHEN** `/theme/default.css` is requested without `v`
- **THEN** the response carries `Cache-Control: no-cache` and an ETag

#### Scenario: Revalidated
- **WHEN** `/theme/default/logo` is requested with `If-None-Match` carrying its current ETag
- **THEN** the response is 304

#### Scenario: Client without a theme
- **WHEN** `/theme/{wiki}.css` is requested while wiki has no stored theme
- **THEN** the response is 404

#### Scenario: App link
- **WHEN** the profile or the admin app's entry page is served
- **THEN** it links `/theme/default.css` without `v`, and a request for it with the ETag of the unchanged stylesheet is answered 304
