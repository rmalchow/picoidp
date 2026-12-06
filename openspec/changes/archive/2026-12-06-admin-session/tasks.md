## 1. Backend

- [x] 1.1 Built-in client `idp-admin` in both layouts, redirect URI `<admin origin>/admin/login/callback`
- [x] 1.2 Authorization outcome `Proof` for `idp-admin` without a proof within 5 minutes; code exchange checks it again
- [x] 1.3 A sign-in of a user holding no second factor records its proof time
- [x] 1.4 Admin session lifetimes: 1 h idle (moved on by use), 8 h; ended by `CredentialChanged`
- [x] 1.5 Entry `/admin/login`, `/admin/login/callback`, `POST /admin/logout` on the admin origin of both layouts; old admin-host `/login`, `/logout` removed
- [x] 1.6 Admin cookie `SameSite=Strict`; caller reads only it; gate's reload page for cross-site navigations
- [x] 1.7 Admin sign-out ends the admin session only and clears `proved_at`; idp sign-out clears the admin cookie

## 2. Frontend

- [x] 2.1 Kit `UserMenu`/`TopBar`: `signOutAction` instead of `signOutPost`; admin posts to `/admin/logout`
- [x] 2.2 Admin interceptor: 401 on reads to `/admin/login`, on writes the re-entry banner

## 3. Tests and docs

- [x] 3.1 Go tests (oidc `TestAdminEntry`, web `TestAdminAppOneHost`, `TestAdminSessionEnds`, adjusted host and policy tests) and vitest specs (`reentry.spec.ts`, user menu) written, not run
- [x] 3.2 Docs: admin app, security, overview, configuration, troubleshooting
