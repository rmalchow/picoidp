## MODIFIED Requirements

### Requirement: Sign-out
`/logout` SHALL act on the browser's session for the application of its `return` target, taken under
the return target rules, or My profile's without one. `GET /logout` SHALL show a confirmation form
headed by a question naming that application ("Sign out of My profile?", "Sign out of Wiki?"), with no
further sentence, a "Sign out" button and "Cancel". `POST /logout` SHALL end that session and revoke
every grant made in it, except device sign-ins with `offline_access`, which SHALL stay, an admin session included; SHALL clear the admin session cookie of the base
host when the admin app's session ended; and SHALL redirect to `/login` carrying the return target and
`noresume=1`. The browser's sessions for other applications and its remembered sign-in SHALL stay; the
session cookie SHALL be cleared only when the browser then holds no valid session. Without a session for
that application, `GET` and `POST /logout` SHALL end nothing and redirect to `/login` with the return
target and `noresume=1`.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for wiki, posts the sign-out form of `/logout`
- **THEN** her session for My profile no longer exists, her session for wiki is valid, and the response redirects to `/login` with `noresume=1`

#### Scenario: Sign-out of an application
- **WHEN** bob, refused by wiki's client gate, follows "Sign out" to `/logout?return=` wiki's authorization request and posts the form
- **THEN** his session for wiki and its grants have ended, his session for My profile is valid, and the response redirects to `/login` with `noresume=1` and wiki's request as return target

#### Scenario: Confirmation names the application
- **WHEN** alice opens `/logout?return=` the authorization request of the client named "Wiki"
- **THEN** the page asks "Sign out of Wiki?" and offers "Sign out" and "Cancel", and says nothing more

#### Scenario: Last session
- **WHEN** alice, whose browser holds only her session for My profile, posts the sign-out form
- **THEN** that session no longer exists and the session cookie is cleared

#### Scenario: Remembered sign-in offered after sign-out
- **WHEN** alice, remembered, signs out of My profile
- **THEN** her remembered sign-in is still valid, and the sign-in page served next shows her card and does not resume

### Requirement: Remembered account on the sign-in page
`GET /login` SHALL show, while the remembered cookie names a valid remembered sign-in, except with
`prompt=login`, with `other=1` and in an enrolment link's flow, the remembered account as a card, first in
the account choice and otherwise alone. The card SHALL show the user's avatar or else initial, display
name and username, and SHALL be a button posting to `/login/continue` with the page's return target,
named to assistive technology "Continue as" and the username. Beside it SHALL stand an icon button
without visible words, named "Forget", the username and "on this browser", posting to `/login/forget`
with the return target. The page SHALL add no sentence for them.

Outside the account choice the page SHALL show, besides its messages and an enrolment link's own heading,
only the card and a link "Use a different account" to `/login` with `other=1`, `noresume=1` and the return
target: no name field, no passkey sign-in, no "Remember me" and no "Create account". `GET /login`
with `other=1` SHALL show the sign-in form without the card and SHALL NOT resume. A failed attempt on
the sign-in form SHALL render the form again without the card.

`POST /login/forget` SHALL end the remembered sign-in its cookie names and every session of that
remembered sign-in's user the browser holds, revoking every grant made in them, except device sign-ins with `offline_access`, which SHALL stay. It SHALL clear the
remembered cookie and, when the browser then holds no valid session, the session cookie, and SHALL
redirect to `/login` with the return target and `noresume=1`. Without a valid remembered sign-in it
SHALL end nothing and redirect the same way.

#### Scenario: Card
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with wiki's request as return target
- **THEN** the page shows a card that shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with wiki's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

#### Scenario: The card alone
- **WHEN** that page is served
- **THEN** it shows the card with its ×, and a link "Use a different account" to `/login` with `noresume=1`, `other=1` and wiki's request, and no name field, no passkey button and no "Remember me"

#### Scenario: Use a different account
- **WHEN** alice follows "Use a different account"
- **THEN** the page shows the name field and no card, and a wrong password typed there for `bob` renders the name field again without the card

#### Scenario: Forget
- **WHEN** alice presses × on that page
- **THEN** her remembered sign-in has ended, the remembered cookie is cleared, and the page served next shows the name field and no card

#### Scenario: Forget ends this browser's sessions
- **WHEN** alice, resumed this morning for wiki and Grafana in a shared browser, presses × on the sign-in page
- **THEN** her sessions for wiki and Grafana in that browser have ended, wiki's refresh token from that session is refused, and her remembered sign-in has ended

#### Scenario: Forced sign-in
- **WHEN** alice is remembered and `/login?prompt=login` is served with wiki's request as return target
- **THEN** the page shows the name field and no card

#### Scenario: Nothing remembered
- **WHEN** `/login` is served to a browser without a valid remembered cookie
- **THEN** the page shows no card and no ×

#### Scenario: Forgetting the browser keeps a device sign-in
- **WHEN** alice allowed `kubectl`'s device authorization for `openid offline_access` in a session of her remembered browser, and forgets that browser
- **THEN** `kubectl`'s next refresh succeeds
