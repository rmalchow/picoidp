## Why

The documentation is served on the base host, the host that serves sign-in and My profile. An installation may give the admin app its own host (`IDP_ADMIN_URL`, the "separate layout"). On that host `/docs/` answers 404 today, and the admin app's footer links to it: someone who clicks "Documentation" in the admin app lands on a "Page not found".

The owner's decision: the documentation may be read from either host. On the admin host, `/docs/` (and anything below it) does not serve pages of its own; it answers 302 with the same path on the base host, so the reader ends up on the same page of the same site. The footer then links to `/docs/`, a plain address that works on both hosts, and the server decides where it goes.

## Words used

- **Host**: the part of an address before the path, for example `www.idp.example.org`. Two hosts can serve the same program.
- **302**: an HTTP answer meaning "found elsewhere, temporarily": the browser follows the `Location` header to the other address. The answer tells the browser where to go; the page itself is not on this host.
- **Footer**: the line at the foot of every view of the apps, with the version, the links to the documentation, the GitHub project and the attributions.

## Example

An administrator works on `https://admin.idp.example.org/admin/` (the admin host). They click "Documentation" in the footer, which links to `/docs/`:

```
GET https://admin.idp.example.org/docs/signing-in/?x=1
  302 Found
  Location: https://www.idp.example.org/docs/signing-in/?x=1
GET https://www.idp.example.org/docs/signing-in/?x=1
  200 OK  (the page)
```

The query is kept, so an address with a query behaves the same on both hosts.

## What Changes

- The admin host answers `GET /docs` and `GET /docs/…` with 302 to the same path on the base host (`IDP_BASE_URL`). Other methods keep their answers.
- Nothing is served on the admin host under `/docs/` itself, so no copy of the site and no second content policy is needed.
- The admin app's footer and the profile app's footer get `docsHref="/docs/"` and their label. The kit's footer only shows the Documentation link when it gets that address; both apps omitted it, so it has been missing since the kit stopped providing a default.
- The admin-ui and platform specifications say so.

## Rejected

- **Serving the site on both hosts.** Two copies of the same site, one per host, with the same headers and the same risk of drift. The redirect keeps one copy.
- **An absolute footer link to the base host** (`https://www.idp…/docs/`), built from the server's configured address in the apps. The apps would need to know the base address; a relative link plus the server's redirect needs nothing.
- **404 on the admin host, as before.** A reader who opens the admin host cannot find the documentation from it.
- **308**, as the admin-host redirect for `/admin` uses. The owner chose 302: the documentation may move, and a permanent answer would be cached by browsers.

## Impact

Behaviour changes only on the admin host, for `/docs` and `/docs/…`: 404 becomes 302. The base host is unchanged. The apps' footers show a Documentation link where it was missing.
