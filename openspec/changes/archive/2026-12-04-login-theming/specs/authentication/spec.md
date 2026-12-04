## MODIFIED Requirements

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the sign-in page
and the second-factor page SHALL allow scripts from the idp itself, and no inline script. Without scripts,
every sign-in method except passkeys SHALL work.

#### Scenario: Reset page
- **WHEN** `/password/reset?token=…` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`
