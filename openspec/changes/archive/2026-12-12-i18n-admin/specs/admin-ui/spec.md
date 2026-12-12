## MODIFIED Requirements

### Requirement: Admin app session handling
When the admin API answers a read with 401, the app SHALL send the browser to `/admin/login` on its own
origin with the current path as the return target, but not twice within 15 seconds: then it SHALL
instead say that the administration could not be entered and offer to try again. When it answers a write with 401, the app SHALL
keep the page and anything entered in it, and SHALL show a notice that the administration session has
ended with a link that enters the administration again in a new tab; the notice SHALL go once a later
request succeeds. The top bar SHALL show the caller's avatar and display name as one button that opens
a menu offering, in this order, "My profile" linking to the profile app, a switch to the other colour
theme labelled by the theme it switches to, and, set apart and last, "Sign out", which SHALL end the
admin session and the admin app's session at once by posting to `/admin/logout` on the app's own
origin, in both layouts, and land on the sign-in page. Until the
user picks a theme the app SHALL follow the system's; a link to the profile app SHALL carry the picked
theme, and a theme carried by a link from the profile app SHALL be adopted and kept. The menu SHALL be
operable by keyboard and SHALL close on Escape and on a click outside it. Before that button the top bar SHALL show the
language menu (platform, App languages), storing a choice through `PATCH /api/session` on the app's own
origin.

#### Scenario: Session ended elsewhere
- **WHEN** alice ends her session for the admin app in My profile while the admin app is open on `/admin/objects/{id}/access`, and then reloads that view
- **THEN** the browser is sent to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Unsaved form kept
- **WHEN** alice's admin session ended an hour ago and she saves an edited display name
- **THEN** the page and her edit stay, a notice offers to enter the administration again in a new tab, and saving again after that succeeds and removes the notice

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** the menu's "My profile" links to `https://www.idp.acmealias.org/profile/`

#### Scenario: Theme switch named by its target
- **WHEN** an administrator who has not picked a theme, on a system in light mode, opens the menu and chooses "Dark mode"
- **THEN** the app turns dark, keeps dark on the next visit, and the menu then offers "Light mode"

#### Scenario: One-click sign-out
- **WHEN** an administrator chooses "Sign out" in the menu, on one host or on an admin host of its own
- **THEN** the admin session and the session for the admin app end without a confirmation page, the browser lands on the sign-in page whose return target is the admin app's authorization request, and the session for My profile stays

#### Scenario: Theme carried to the profile app
- **WHEN** an administrator who picked the dark theme follows "My profile" to `https://www.idp.acmealias.org/profile/`
- **THEN** the profile app shows and keeps the dark theme

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

#### Scenario: Entry without a session
- **WHEN** the admin app is sent to `/admin/login`, comes back, and its next read is again answered with 401 within 15 seconds
- **THEN** the browser stays on the page, which says that the administration could not be entered

#### Scenario: Language chosen in the admin app
- **WHEN** alice chooses "Deutsch" in the admin app's language menu on the admin host
- **THEN** the app turns German without a reload and `PATCH /api/session` on the admin host carries `{"locale":"de"}`
