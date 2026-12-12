## Why

Every sign-in page fetched `/static/idp.css` (about 30 KB) and its scripts in full each time: they were sent with
`Cache-Control: no-cache` but no entity tag, so a browser could not revalidate them, and uncompressed. The apps'
scripts and stylesheets (about 700 KB for admin, 440 KB for My profile) were sent uncompressed as well.

## What Changes

- The sign-in pages' stylesheet and scripts under `/static/` are served as `fonts.css` already is: an ETag of their
  content (304 on `If-None-Match`), still `no-cache`, and gzip-compressed when the request accepts gzip
  (`Vary: Accept-Encoding`). No spec describes these files' headers, so only the code changes for them.
- The apps' scripts and stylesheets are sent gzip-compressed when accepted, compressed once at their first request;
  their cache headers do not change.

## Impact

`backend/internal/spa/spa.go`, `backend/internal/web/{web.go,fonts.go}` and their tests; spec `profile` (Profile app
responses).
