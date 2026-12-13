## MODIFIED Requirements

### Requirement: Client logo
A client SHALL have no logo or one uploaded image; uploading a logo SHALL replace the previous one, and
removing it SHALL remove it. A logo given by name SHALL be refused naming `logo`; a name stored by an
earlier release SHALL count as no logo. An uploaded logo SHALL be accepted under the
rules of theme images for format, recognition by decoding, upload size, pixel limits, the order of checks
and normalising one image at a time, SHALL be scaled down, keeping its aspect ratio and never scaling up,
to fit 256×256 pixels, and SHALL be stored only as the idp's own encoder produces it from the pixels: as
JPEG when uploaded as JPEG and as PNG otherwise. A refused image SHALL leave the previous logo in place.
Every change of a logo SHALL be recorded as a `client.update` event naming `logo` with its old and new
value, an uploaded image by its format and byte size and, when new, its pixel size, never its data.
Deleting a client SHALL delete its uploaded logo.

#### Scenario: Logo by name
- **WHEN** the logo of `wiki` is set to `confluence`
- **THEN** it is refused naming `logo`, and the logo of `wiki` is unchanged

#### Scenario: Name stored by an earlier release
- **WHEN** `jellyfin`'s stored logo is the name `jellyfin`
- **THEN** `jellyfin` has no logo URL, and the pages and apps show the generic application icon for it

#### Scenario: Upload fitted
- **WHEN** a 1024×1024 PNG is uploaded as the logo of `immich`, which has an uploaded logo
- **THEN** `immich`'s logo is a PNG of 256×256 pixels and no longer the previous one

#### Scenario: Upload refused
- **WHEN** an SVG document is uploaded as the logo of `wiki`, which has an uploaded logo
- **THEN** it is refused naming `logo`, and the previous image remains

### Requirement: Client logo files
The idp SHALL serve without authentication a client's uploaded logo at `GET /client-logos/{client object
id}` with its stored content type, an entity tag derived from its content and `Cache-Control: no-cache`;
a query string SHALL NOT change the response. It SHALL be served with `X-Content-Type-Options: nosniff`,
a Content-Security-Policy that sandboxes them, and `Cross-Origin-Resource-Policy: same-origin`. A client
without an uploaded logo and any other id SHALL be answered with 404. A client's logo URL SHALL be
host-relative: the uploaded logo's file with a version parameter derived from its content; a client
without a logo SHALL have none.

#### Scenario: Revalidated
- **WHEN** `wiki`'s uploaded logo is requested with `If-None-Match` carrying its current entity tag
- **THEN** the response is 304 without a body

#### Scenario: New upload, new URL
- **WHEN** `wiki`'s uploaded logo is replaced
- **THEN** `wiki`'s logo URL differs from the one before

#### Scenario: Client without an upload
- **WHEN** `GET /client-logos/{jellyfin}` is requested while `jellyfin` has no uploaded logo
- **THEN** the response is 404

## REMOVED Requirements

### Requirement: Built-in application logos
**Reason**: The logo catalogue moves into the admin app as an aid for picking an upload (admin-ui "Application logo catalogue").
**Migration**: Pick the logo in the admin app's Logo card again; it is uploaded as an image.
