## MODIFIED Requirements

### Requirement: Profile app responses
Every response of the profile app SHALL carry `X-Content-Type-Options: nosniff`, `Referrer-Policy:
no-referrer` and a Content-Security-Policy that allows scripts, fonts and connections only from the idp
itself, images from the idp itself and from `data:` and `blob:` URLs, and no plugins; the app SHALL NOT be
framed (`frame-ancestors 'none'`).
The entry page SHALL be sent with `Cache-Control: no-store`; files whose name carries a content hash SHALL
be cacheable for a year as immutable. Scripts and stylesheets SHALL be sent compressed when the request
accepts gzip.

#### Scenario: Entry page
- **WHEN** a signed-in user loads `/profile/apps`
- **THEN** the response carries `Cache-Control: no-store` and a Content-Security-Policy containing `frame-ancestors 'none'`

#### Scenario: Compressed script
- **WHEN** a hashed script of the profile app is requested with `Accept-Encoding: gzip, br`
- **THEN** the response carries `Content-Encoding: gzip`, `Vary: Accept-Encoding` and `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Compression refused
- **WHEN** the same script is requested with `Accept-Encoding: gzip;q=0`
- **THEN** the response is the script uncompressed
