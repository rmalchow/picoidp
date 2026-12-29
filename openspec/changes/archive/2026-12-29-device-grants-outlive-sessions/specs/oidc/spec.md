## MODIFIED Requirements

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the session it was issued in, the browser's
session for its client, is valid, and at most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at most 90 days after the code exchange, except a device sign-in with `offline_access`, made by the device flow, which SHALL keep it for `IDP_DEVICE_TOKEN_IDLE` (default 90 days) after its last use and at most `IDP_DEVICE_TOKEN_MAX` (default 365 days) after the first exchange of the device code, both judged at each use by the limits in force then. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr` and `sid`, and the `acr` the token format computes under the
client's effective requirement at the time of the refresh. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. A session signed
in again or stepped up by the same user keeps its id, so the sign-ins made in it SHALL stay with it and
their `sid` SHALL stay the same.
When a user becomes inactive, every sign-in of that user SHALL be revoked and SHALL NOT become valid again
when the user is re-enabled. Every new password, every deletion of a password and every factor added, replaced or removed SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
that stays, and every sign-in made in a session the change ends; the user's other sign-ins SHALL keep depending only on their session. Every explicit end of a session SHALL revoke the sign-ins made in it, except device sign-ins with `offline_access`, which SHALL stay and SHALL keep the `sid` of the ended session. Ended sign-ins SHALL be deleted by a periodic purge.

#### Scenario: Rotation
- **WHEN** the client `wiki` refreshes with its refresh token
- **THEN** the response carries a new refresh token, and the one used is refused afterwards

#### Scenario: Replayed refresh token
- **WHEN** an old refresh token of a sign-in is presented after it was rotated
- **THEN** it is refused, and the sign-in's current refresh token is refused as well

#### Scenario: Online sign-in ends with the session
- **WHEN** alice signed in to `wiki` without `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Offline sign-in outlives the session
- **WHEN** alice signed in to `wiki` with `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Signing out of My profile leaves the wiki
- **WHEN** alice signed in to `wiki` without `offline_access` and then signs out of My profile
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Step-up for one app keeps another app's online sign-in
- **WHEN** alice is signed in to `wiki` without `offline_access`, and `grafana` sends her through `/login` and its step-up with `acr_values=mfa`
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Re-enabled user's offline sign-in stays revoked
- **WHEN** alice signed in to `wiki` with `offline_access`, and her account is disabled and then re-enabled
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Factor removal ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, and then removes her authenticator app in My profile
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and so is `grafana`'s, its session having ended with the removal

#### Scenario: Online sign-in of the session that stays
- **WHEN** alice holds an online sign-in of `wiki` made in her session for `wiki`, and signs in again for `wiki` in that browser, adding a passkey at that sign-in's enrolment step
- **THEN** her session for `wiki` keeps its id, and `wiki`'s next refresh succeeds

#### Scenario: Password change ends the other sessions' sign-ins
- **WHEN** alice signed in to `wiki` without `offline_access` on her laptop, and sets a new password on her phone
- **THEN** the sign-in of `wiki` made on the laptop is revoked, and `wiki`'s access token of it is refused at userinfo

#### Scenario: Device sign-in outlives a sign-out
- **WHEN** alice allowed `kubectl`'s device authorization for `openid offline_access` in her session for `kubectl`, `kubectl` exchanged the device code, and alice then signs out of that session
- **THEN** `kubectl`'s next refresh succeeds, and userinfo accepts the access token it returns

#### Scenario: Browser sign-in with offline_access ends at the sign-out
- **WHEN** alice signed in to `wiki` with `offline_access` by the authorization code grant and then signs out of her session for `wiki`
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Device sign-in without offline_access ends at the sign-out
- **WHEN** alice allowed `tv`'s device authorization for `openid` and then signs out of the session she allowed it in
- **THEN** `tv`'s next refresh is refused with `invalid_grant`

#### Scenario: Password change ends a device sign-in whose session is gone
- **WHEN** alice allowed `kubectl` for `openid offline_access`, signed out of that session, and then sets a new password
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Disabled user's device sign-in
- **WHEN** alice allowed `kubectl` for `openid offline_access`, signed out of that session, and her account is then disabled
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Device sign-in unused for 80 days
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access` and refreshes for the first time 80 days later
- **THEN** the refresh succeeds

#### Scenario: Device sign-in unused for 91 days
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access` and refreshes for the first time 91 days later
- **THEN** the refresh is refused with `invalid_grant`

#### Scenario: Device sign-in after a year
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access`, refreshed every 80 days, and refreshes again on day 366
- **THEN** the refresh is refused with `invalid_grant`

#### Scenario: Shortened idle limit
- **WHEN** `kubectl` last refreshed 20 days ago and the idp is restarted with `IDP_DEVICE_TOKEN_IDLE=240h`
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme before the hint is checked or a client is looked up; an
`id_token_hint` SHALL be bounded by the request's own limits alone. An ID token hint SHALL be accepted only
when signed by a published key of the idp, expired or not. A post-logout redirect URI SHALL be honoured
only when it is registered for the client named by the hint or by `client_id`, which SHALL agree when both
are given. A request failing any of these checks SHALL be answered with an error page, and nothing SHALL
end.

The sign-out target SHALL be the post-logout redirect URI with `state`, or without one the signed-out
page: `/login` with `noresume=1` and `signedout=1`, the sign-in page saying that the user has been signed
out. A request naming a client SHALL name a session: with a hint, the browser's session for the hint's
audience whose id is the hint's `sid`; without one, the browser's session for `client_id`. A request
naming neither a hint nor `client_id` SHALL name every valid session the browser holds. A request that
names no session the browser holds SHALL end nothing and redirect to the sign-out target. Otherwise the
user SHALL always be asked, with a form protected like every sign-out form, to sign out or to cancel:
headed by the question naming the client ("Sign out of Harbor?"), or, naming every session, by the
question naming the idp by its theme's wordmark ("Sign out of PicoIDP?") and saying that every
application in this browser is signed out. Signing out SHALL delete the sessions named, revoke every sign-in made in them, except device sign-ins with `offline_access`, which SHALL stay, and redirect to the sign-out target. Cancelling SHALL end nothing and redirect to the
post-logout redirect URI with `state`, or to My profile (`/profile/`) without one. Neither SHALL touch the
browser's sessions not named or its remembered sign-in; the session cookie SHALL be cleared only when the
browser then holds no valid session.

#### Scenario: Logout with a hint
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her session for `wiki`, its registered post-logout URI and `state=abc`, and she chooses "Sign out"
- **THEN** her session for `wiki` ends, `wiki`'s refresh token from that session is refused, her session for My profile is valid, and the response redirects to that URI with `state=abc`

#### Scenario: Cancel
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her session for `wiki` and its registered post-logout URI, and she chooses "Cancel"
- **THEN** her session for `wiki` and `wiki`'s refresh token from it remain, and the response redirects to that URI

#### Scenario: Crafted logout link
- **WHEN** a page on another site sends alice's browser to `/oauth2/logout?client_id=wiki`
- **THEN** the response is the confirmation page, and her session for `wiki` remains until she chooses "Sign out"

#### Scenario: Hint after a step-up
- **WHEN** alice's session for `wiki` was stepped up after the ID token was issued, and `wiki` sends her to `/oauth2/logout` with that ID token
- **THEN** the hint names her session for `wiki`, and she is asked to sign out of `wiki`

#### Scenario: Hint of a session the browser does not hold
- **WHEN** `wiki` sends a browser to `/oauth2/logout` with an ID token whose `sid` names no session of that browser, and its registered post-logout URI
- **THEN** nothing ends and the response redirects to that URI without a form

#### Scenario: Unregistered post-logout URI
- **WHEN** a logout request names `post_logout_redirect_uri=https://evil.example/`
- **THEN** the response is an error page and the session remains

#### Scenario: Post-logout URI without a client
- **WHEN** a signed-in browser opens `/oauth2/logout` with a `post_logout_redirect_uri` and `state` but neither `id_token_hint` nor `client_id`
- **THEN** the response is an error page and the session remains

#### Scenario: Forged hint
- **WHEN** a logout request carries an `id_token_hint` not signed by a published key of the idp
- **THEN** the response is an error page and the session remains

#### Scenario: No hint
- **WHEN** alice, whose browser holds a session for `wiki`, opens `/oauth2/logout?client_id=wiki` without `id_token_hint`
- **THEN** the response is a page asking to confirm the sign-out of `wiki`, and the session remains until confirmed

#### Scenario: Nothing named
- **WHEN** alice, whose browser holds sessions for My profile and `wiki`, opens `/oauth2/logout?state=abc` and chooses "Sign out" on the page asking "Sign out of PicoIDP?"
- **THEN** both sessions end, `wiki`'s refresh token from its session is refused, the cookie is cleared, and the response redirects to `/login?noresume=1&signedout=1`, which says she has been signed out

#### Scenario: Nothing named while signed out
- **WHEN** a browser without a session opens `/oauth2/logout?state=abc`
- **THEN** the response redirects to `/login?noresume=1&signedout=1` without a form

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

#### Scenario: Sign-out without a post-logout URI while remembered
- **WHEN** alice, remembered, is sent by `wiki` to `/oauth2/logout` with an ID token of her session for `wiki` and no post-logout URI, and chooses "Sign out"
- **THEN** her session for `wiki` ends, her remembered sign-in is still valid, and the response redirects to `/login` with `noresume=1` and `signedout=1`, which shows her card and does not resume

#### Scenario: Logout keeps a device sign-in
- **WHEN** alice allowed `kubectl`'s device authorization for `openid offline_access` in her session for `kubectl`, and `kubectl` signs her out through `/oauth2/logout` naming that session
- **THEN** `kubectl`'s next refresh succeeds
