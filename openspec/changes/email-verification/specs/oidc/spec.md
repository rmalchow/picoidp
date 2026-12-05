## MODIFIED Requirements

### Requirement: Claims by scope
The claims SHALL be fixed by scope, with no per-client mapping. `openid` SHALL give `sub`. `profile` SHALL
give `name`, `preferred_username`, `given_name` and `family_name` when set, and `picture`, the absolute URL
of the user's avatar, when the user has one. `email` SHALL give `email` and `email_verified`, the
latter true exactly when the user's email is verified. `groups`
SHALL give `groups` when the client sends groups, and no `groups` claim otherwise: the groups the user is a
member of, without expired memberships, limited to the groups the client lists as principals, each named by
its name or, if the client chooses, by its path of folder names.

#### Scenario: Picture
- **WHEN** alice has an avatar and the scope includes `profile`
- **THEN** the ID token's `picture` is an absolute URL on the issuer that serves her avatar

#### Scenario: Email not verified
- **WHEN** an administrator changed alice's email and the scope includes `email`
- **THEN** the ID token carries her new `email` and `email_verified` `false`

#### Scenario: Email verified
- **WHEN** nina signed up through her sign-up link and the scope includes `email`
- **THEN** the ID token carries `email_verified` `true`

#### Scenario: Groups limited to the client
- **WHEN** alice is in `wiki-editors` and `staff`, the client `wiki` lists `wiki-editors`, and the scope includes `groups`
- **THEN** `groups` is `["wiki-editors"]`

#### Scenario: Folder principals add no groups
- **WHEN** alice is in `wiki-editors`, the client `wiki` lists only the folder `staff`, and the scope includes `groups`
- **THEN** `groups` is `[]`

#### Scenario: Groups as paths
- **WHEN** `wiki-editors` sits in the folder `apps/wiki` and the client chooses paths
- **THEN** `groups` contains `/apps/wiki/wiki-editors`

#### Scenario: Groups not sent
- **WHEN** alice is in `wiki-editors`, `wiki` lists it and does not send groups, and the scope includes `groups`
- **THEN** the ID token has no `groups` claim
