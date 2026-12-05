## ADDED Requirements

### Requirement: Client logo administration
Every client the admin API returns, as an object or as a readable reference, SHALL carry its logo URL as
`logo_url`, `null` without a logo; a client object SHALL also carry `logo`: the built-in logo's name,
`upload` for an uploaded image, or an empty string. A write naming `logo` SHALL set the built-in logo it
names or, with an empty string, remove the logo; `upload` SHALL change nothing when the client has an
uploaded logo and SHALL be refused with 422 naming `logo` otherwise. `PUT /api/clients/{id}/logo` SHALL
take the image as the request body, declared by its content type, and set it under the client logo
rules, reading the body only after the caller's `write` on the client has been established, and SHALL
answer with the client. A body over 2 MiB SHALL be refused with 413 and an image the rules refuse with
422, each naming `logo`. A path id that names no client SHALL be answered with 404.

#### Scenario: Built-in logo set
- **WHEN** an administrator holding `write` on `jellyfin` patches it with `{"logo": "jellyfin"}`
- **THEN** the response carries `"logo": "jellyfin"` and `"logo_url": "/static/app-logos/jellyfin.svg"`

#### Scenario: Upload without permission
- **WHEN** carol, holding `read` but not `write` on `wiki`, puts a PNG to `/api/clients/{wiki}/logo`
- **THEN** the response is 403 and `wiki`'s logo is unchanged

#### Scenario: Upload too large
- **WHEN** a 3 MiB PNG is put to `/api/clients/{wiki}/logo`
- **THEN** the response is 413 naming `logo`, and `wiki`'s logo is unchanged

#### Scenario: Upload marker written back
- **WHEN** `wiki` has an uploaded logo and an administrator patches it with `{"display_name": "Wiki", "logo": "upload"}`
- **THEN** the name changes and `wiki` keeps its uploaded logo

#### Scenario: Logo in references
- **WHEN** an administrator holding `read` on `jellyfin`, which has the built-in logo `jellyfin`, reads an audit page with a `client.update` event targeting it
- **THEN** the event's target reference carries `"logo_url": "/static/app-logos/jellyfin.svg"`
