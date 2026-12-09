## MODIFIED Requirements

### Requirement: Recorded client address
`IDP_AUDIT_CLIENT_ADDRESS` SHALL be `full`, `truncated` or `none`, default `full`, and SHALL govern the
form in which the client address is written to the access log and to audit events: `full` the address,
`truncated` its IPv4 /24 or IPv6 /48 prefix, `none` nothing. Any other value SHALL be refused at start.
The setting SHALL NOT change the address used by the throttle or recorded on a session or a remembered
sign-in.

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

#### Scenario: Remembered sign-in keeps the address
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `none` and alice signs in from `203.0.113.7` with "Remember me"
- **THEN** her remembered sign-in in My profile shows `203.0.113.7`, and its `remember.create` event contains no `203.0.113`
