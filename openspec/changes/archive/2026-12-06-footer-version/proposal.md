## Why

The apps' footers do not say what is running. "PicoIDP v0.2.1" as the footer's first piece tells an
administrator (and anyone filing an issue) which build they are looking at, without reading logs.

## What Changes

- Both apps' footers start with "PicoIDP" and the server's version, then Documentation, GitHub,
  Attributions as before. The version is the binary's build version (`-X main.version=…`, `dev` in
  development).
- `GET /api/me` and `GET /api/session` carry `version`, the one place each app already reads at start;
  no new endpoint. Both need a signed-in caller, so the version is not shown to anonymous visitors.

Rejected: injecting the version into the apps' `index.html` when it is served. In development the apps
come from `ng serve`, not the binary, so the footer would show nothing there.

## Impact

- `backend/cmd/idp/main.go`, `backend/internal/web` (`Deps.Version`, `profileOut.Version`, the session
  response); `frontend/projects/kit/src/footer.ts` (input `version`), both apps' shells and API types.
