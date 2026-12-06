## Context

The separate-host layout already had everything an admin session needs: the built-in public client
`idp-admin`, a PKCE flow run by the binary against its own base host, and an admin session that is the
`grants` row of that client, whose cookie is in the refresh-token format. The one-host layout bypassed
all of it and let the admin API read the idp session.

## Decisions

### 1. One mechanism: the separate host's flow, mounted under `/admin/login` everywhere

Two layouts, one code path. On one host, `/login` is the sign-in page, so the admin entry cannot live
there; under `/admin/login` it can live in both layouts. A walk-through on one host:

```
GET  https://www.idp.acmealias.org/admin/users          no __Host-idp_admin
 303 /admin/login?return=/admin/users
 303 /oauth2/authorize?client_id=idp-admin&redirect_uri=https://www.idp.acmealias.org/admin/login/callback&…
     (session proved 2 minutes ago)
 303 /admin/login/callback?code=…&state=…&iss=…            sets __Host-idp_admin (Strict)
 303 /admin/users                                          200, the app
```

Rejected: making the admin cookie on one host directly from the idp session (no OIDC round trip).
It would be a second way to make the same thing, and the grant row already gives us "ends with the
idp session", "ends when the user is inactive" and the stored factor kinds for free.

Rejected: keeping `/login`, `/login/callback`, `/logout` on the admin host next to `/admin/login` on
one host. Two sets of paths for one thing.

### 2. Proof: `proved_at` within 5 minutes, checked at authorize and at the code exchange

`sessions.proved_at` and `auth.ProofWindow` exist since profile-show-remove (My profile's removals).
The authorization endpoint now returns a new outcome `Proof` for `idp-admin` when the session's
`proved_at` is missing or older than 5 minutes; the web layer turns it into
`/login?enrol=proof&return=<canonical authorization request>`. `prompt=none` gets `login_required`.
The code exchange (`AdminSignIn`) checks the same again, so the rule holds "whatever the request says".

§5 says "a password for users without a second factor". Before this change, a password-only sign-in
recorded no `proved_at`, and "Confirm it's you" for such a user proved nothing. Now `finish` (the
end of every sign-in flow) sets the proof time to the time of the last factor when the user holds no
second factor. For holders nothing changes: the held step already sets it. Effect on My profile: none,
since a user without a second factor has nothing to remove.

Rejected: a full re-sign-in on every entry (the proposal's rejected variant): the 5-minute window makes
entry right after a sign-in direct.

### 3. `SameSite=Strict` and the reload page

With `Strict`, a browser never sends the cookie on a request started from another site, including a
top-level link, and including the last hop of a redirect chain that started on another site. Two cases
matter:

- a link to `https://admin.idp.acmealias.org/admin/objects/…` in a mail;
- the separate layout's callback: the chain starts on the base host, so on a different site the
  redirect from the callback to `/admin/` arrives without the cookie it just set.

The gate answers such a request (no admin cookie, `Sec-Fetch-Site: cross-site`) with a small page
carrying `<meta http-equiv="refresh" content="0;url=<same address>">`. That navigation starts on the
admin origin, so it carries the cookie. Browsers that send no `Sec-Fetch-Site` get the ordinary
redirect to `/admin/login`. No script is needed (the CSP stays as it is).

Rejected: `SameSite=Lax` (the old value): it sends the cookie on cross-site top-level GETs, which is
exactly what §5 wants closed. Rejected: serving the app shell without a gate and letting the API's 401
start the entry: it changes the gate everywhere for a corner case.

### 4. Lifetimes in the grant row

`expires_at` is the idle end (now + 1 h, moved on by a use at most once a minute, never past
`max_expires_at`); `max_expires_at` is the 8-hour end. The idp session's validity, the user's activity
and the stored factor kinds are checked on every request, as before. The `CredentialChanged` hook,
which every password write and factor add/remove/replace calls through `endOthers`, now deletes the
user's `idp-admin` grants besides the offline ones, including one made from the session that made the
change.

### 5. Sign-out ends the admin session only and clears the proof

`POST /admin/logout` (same-origin only) deletes the grant and sets `proved_at` of its idp session to
NULL, then shows "You have left the administration." with a link back. Without clearing the proof,
someone at the same browser within 5 minutes could re-enter without a factor. The idp's own `/logout`
ends the idp session and with it every admin session made from it; on one host it also clears the
admin cookie.

Rejected: "sign out everywhere" from the admin app (the proposal's rejected variant).

### 6. 401 in the admin app: navigate on reads, keep the form on writes

A 401 means the admin session ended. On a GET nothing typed is lost, so the app goes to
`/admin/login?return=<path>`. On a write (POST, PATCH, PUT, DELETE) the page stays as it is and a banner
offers "enter the administration again" in a new tab; once back, the user presses Save again, and the
next successful request lowers the banner. This keeps any unsaved form where it is, at the cost of one
extra tab, without storing form state anywhere.

## Risks / Trade-offs

- A browser that neither sends `Sec-Fetch-Site` nor carries Strict cookies over the separate host's
  callback would loop between the gate and the entry; every current browser sends the header.
- Operators with bookmarks to the admin host's `/login` get a 404; `/admin/` works.
