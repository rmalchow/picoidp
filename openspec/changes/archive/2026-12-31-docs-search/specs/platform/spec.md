## MODIFIED Requirements

### Requirement: Embedded documentation
The binary SHALL serve the documentation site under `/docs/` on the base host without authentication. On the
admin host (`IDP_ADMIN_URL` set) `/docs` and every path below `/docs/` SHALL NOT be served from the site; they
SHALL be answered 302 with the same path and query on the base host. Every response under `/docs` SHALL carry the
documentation's Content-Security-Policy: `default-src 'none'`, with scripts and workers allowed only from the
site's own origin, WebAssembly compiled only under `'wasm-unsafe-eval'`, and no inline script and no inline style.
The admin app's policy is not affected. `/docs`, and every path naming a directory of the site that holds an index
page, SHALL redirect to the same path with a trailing slash, and such a directory SHALL be answered with its index
page. Any other path SHALL be answered 404 with the site's not-found page. Files whose names carry a content hash
SHALL be cacheable for a year. Every other response under `/docs`, including the not-found page, SHALL carry
`Cache-Control: public, max-age=900`. The binary SHALL keep only the structure of the embedded site (its file and
directory names) in memory, and SHALL read a file's content from the embedded filesystem when a request needs it.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page, and its Content-Security-Policy has `default-src 'none'`, `script-src 'self' 'wasm-unsafe-eval'`, `worker-src 'self'` and `connect-src 'self'`, and no `'unsafe-inline'`

#### Scenario: Without trailing slash
- **WHEN** `GET /docs` arrives
- **THEN** the response redirects to `/docs/`

#### Scenario: Unknown page
- **WHEN** `GET /docs/no-such-page/` arrives
- **THEN** the response is 404 with the site's not-found page and `Cache-Control: public, max-age=900`

#### Scenario: Former address
- **WHEN** `GET /docs/users/signing-in/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Page cache
- **WHEN** `GET /docs/passkeys/` arrives
- **THEN** the response is 200 with `Cache-Control: public, max-age=900`

#### Scenario: Hashed asset
- **WHEN** a stylesheet under `/docs/_astro/` is requested
- **THEN** the response carries `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs/signing-in/?x=1` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs/signing-in/?x=1`

#### Scenario: Admin host without trailing slash
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs`

## ADDED Requirements

### Requirement: Documentation search
The documentation site SHALL be searchable without any server-side search: the build SHALL write a search index into
the site, under `pagefind/`, covering the text of every page and not the top bar, the menu, or the not-found page.
The `pagefind/` files SHALL be served under `/docs/` like every other file of the site, and `idp docs export` SHALL
write them. A page SHALL show a search box in its top bar only when its script runs; without script the box is
absent and the page is the same as before. Typing a word SHALL list the matching pages, each with its title, a
short excerpt and a link to the page. The search SHALL run in the reader's browser with no request for anything but
the site's own files.

#### Scenario: Search index in the build
- **WHEN** the documentation site is built
- **THEN** `pagefind/pagefind.js` exists in the site, and the index covers `/docs/passkeys/` but not `/docs/404.html`

#### Scenario: Search from a page
- **WHEN** a reader types `passkey` in the search box on `/docs/`
- **THEN** the list shows the page "Passkeys" with an excerpt and a link to `/docs/passkeys/`

#### Scenario: Without script
- **WHEN** a page is read with script disabled
- **THEN** no search box is shown, and the page's text and menu are the same as before

#### Scenario: Export
- **WHEN** `idp docs export <dir>` runs
- **THEN** `<dir>/pagefind/pagefind.js` is written with the bytes the server answers at `/docs/pagefind/pagefind.js`
