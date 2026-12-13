## Why

The admin app is entered through `GET /admin/login`, which starts an authorization-code flow against the
base host and remembers that flow (its `state`, PKCE verifier and where to go back to) in a cookie of its
own: `__Host-idp_admin_flow_<first 8 characters of the state>`, sealed, 10 minutes. One cookie per flow
is what lets two tabs sign in at once.

The security review (finding X-06) found that nothing ever removed an earlier flow's cookie, and the
return target could be up to 2048 characters, making one cookie about 3.9 KB. A page that gets one click
from a victim can open a popup and reassign its location to `/admin/login` again and again. Each visit
adds a cookie. Behind a proxy that limits request headers to 8 KB (ingress-nginx's default, which the
Helm examples use), three or four visits make every request to the idp host fail with "Request Header Or
Cookie Too Large" for 10 minutes: no sign-in anywhere. Without such a proxy, about 180 visits reach the
browser's per-site cookie cap, which evicts the oldest cookies, the idp's session and Remember me among
them.

## What Changes

- `/admin/login` expires the browser's earlier flow cookies but the newest one, so a browser holds two at
  most (that one and the new flow's).
- The return target is bounded as the sign-in flow's is (`auth.MaxFlowReturn`, 1024 bytes as JSON); a
  longer one becomes `/admin/`.

## Impact

- `backend/internal/web/adminhost.go`; test `TestAdminFlowCookiesBounded`.
- Spec `admin-api`, requirement "Admin entry".
