## MODIFIED Requirements

### Requirement: Admin sign-out
`POST /admin/logout`, refused when cross-origin as admin API writes are, SHALL be a complete sign-out: it
SHALL end the request's admin session and the idp session it was made from, clear the admin session
cookie, clear the idp session cookie where both are on one host, and answer with a page saying that the
user is signed out, linking to `/admin/`. Ending the idp session SHALL end every admin session made from
it.

#### Scenario: Sign-out
- **WHEN** alice chooses "Sign out" in the admin app
- **THEN** her admin session and her idp session have ended, My profile asks her to sign in, and entering the admin app again starts a new sign-in

#### Scenario: Sign-out by link
- **WHEN** a page on another site embeds `<img src="https://admin…/admin/logout">` while alice has an admin session
- **THEN** her admin session remains

#### Scenario: Signed out of the idp
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401
