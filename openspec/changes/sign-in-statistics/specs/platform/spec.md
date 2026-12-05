## MODIFIED Requirements

### Requirement: Request logging
The binary SHALL log one line per request with method, path, status, duration, a request id and the
client address in its recorded form, and SHALL NOT log query strings. It SHALL return the request id in
`X-Request-Id`, adopting an incoming `X-Request-Id` only when it consists of 1 to 64 characters from
`A-Z a-z 0-9 . _ -`, and generating one otherwise.

#### Scenario: Query string with a code
- **WHEN** `GET /callback?code=abc123` is served
- **THEN** the access log line contains `/callback` and does not contain `abc123`

#### Scenario: Malformed incoming request id
- **WHEN** a request carries `X-Request-Id: evil\nlevel=ERROR`
- **THEN** the response carries a newly generated request id and the log does not contain the incoming value

#### Scenario: Client address logged
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is unset and `POST /login` arrives from `203.0.113.7`
- **THEN** its access log line names `203.0.113.7` as the client

## ADDED Requirements

### Requirement: Recorded client address
`IDP_AUDIT_CLIENT_ADDRESS` SHALL be `full`, `truncated` or `none`, default `full`, and SHALL govern the
form in which the client address is written to the access log and to audit events: `full` the address,
`truncated` its IPv4 /24 or IPv6 /48 prefix, `none` nothing. Any other value SHALL be refused at start.
The setting SHALL NOT change the address used by the throttle or recorded on a session.

#### Scenario: Truncated IPv4
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `truncated` and a request arrives from `203.0.113.7`
- **THEN** its access log line and any audit event it records name `203.0.113.0/24` and not `203.0.113.7`

#### Scenario: Truncated IPv6
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `truncated` and a request arrives from `2001:db8:1:2::7`
- **THEN** the recorded form is `2001:db8:1::/48`

#### Scenario: None
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `none` and alice signs in from `203.0.113.7`
- **THEN** neither the log nor the audit trail contains `203.0.113`, and her session overview shows `203.0.113.7`

#### Scenario: Invalid value
- **WHEN** the binary starts with `IDP_AUDIT_CLIENT_ADDRESS=hashed`
- **THEN** it exits non-zero and the message names `IDP_AUDIT_CLIENT_ADDRESS`
