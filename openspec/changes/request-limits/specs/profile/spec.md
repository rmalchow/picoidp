## MODIFIED Requirements

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the request's session, identified by the
session cookie alone, and SHALL answer 401 without a valid session. Responses SHALL be JSON with
`Cache-Control: no-store`; errors of the defined endpoints SHALL carry a machine-readable code and, for a refused value, the field
name. A request with a method other than GET, HEAD or OPTIONS SHALL be refused with 403 when the browser
marks it as cross-origin. A request body SHALL be accepted only with the content type the endpoint
declares, and refused with 415 otherwise; a JSON body with an unknown field SHALL be refused. A JSON body
SHALL be at most 64 KiB, read no further, and a larger one SHALL be refused with 413; an image body SHALL
be bounded by its own rules.

#### Scenario: No session
- **WHEN** `GET /api/me` arrives without a session cookie
- **THEN** the response is 401 with a JSON error

#### Scenario: Cross-site write
- **WHEN** `PATCH /api/me` arrives with a valid session cookie and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and nothing changes

#### Scenario: Form post
- **WHEN** `POST /api/me/password` arrives with `Content-Type: application/x-www-form-urlencoded`
- **THEN** it is refused with 415 and the password is unchanged

#### Scenario: Oversized JSON body
- **WHEN** `PATCH /api/me` arrives with a JSON body of 100 KiB
- **THEN** it is refused with 413 and the profile is unchanged

### Requirement: Password change
`POST /api/me/password` SHALL change the caller's password. It SHALL require the current password, which
SHALL be checked through the sign-in throttle; a wrong current password SHALL be refused with a distinct
error code and change nothing. A current password over 1024 characters SHALL be such a wrong one,
refused without the stored password being read. A new password SHALL obey the password rules. A change SHALL end every other
session of the caller and invalidate any pending reset link, and keep the current session.

#### Scenario: Wrong current password
- **WHEN** alice posts a password change with a wrong current password
- **THEN** the change is refused and her password and sessions are unchanged

#### Scenario: Password changed
- **WHEN** alice changes her password while she has two other sessions
- **THEN** the other two sessions end and the current one stays

#### Scenario: Throttled
- **WHEN** alice posts a sixth password change within one second of her fifth wrong current password
- **THEN** it is refused with 429 and a `Retry-After` header

#### Scenario: Over-long current password
- **WHEN** alice posts a password change with a current password of 2000 characters
- **THEN** it is refused as a wrong current password, counted by the throttle, and her password is unchanged
