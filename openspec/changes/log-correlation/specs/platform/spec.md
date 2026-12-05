## MODIFIED Requirements

### Requirement: Request logging
The binary SHALL log one line per request with method, path, status, duration, a request id and the
client address in its recorded form, and SHALL NOT log query strings. It SHALL return the request id in
`X-Request-Id`, adopting an incoming `X-Request-Id` only when it consists of 1 to 64 characters from
`A-Z a-z 0-9 . _ -`, and generating one otherwise. Every line logged while serving a request SHALL carry
that request's id, and the page shown for an internal error SHALL show it. A request whose connection
closed before any response was written SHALL be logged with status 499.

#### Scenario: Query string with a code
- **WHEN** `GET /callback?code=abc123` is served
- **THEN** the access log line contains `/callback` and does not contain `abc123`

#### Scenario: Malformed incoming request id
- **WHEN** a request carries `X-Request-Id: evil\nlevel=ERROR`
- **THEN** the response carries a newly generated request id and the log does not contain the incoming value

#### Scenario: Client address logged
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is unset and `POST /login` arrives from `203.0.113.7`
- **THEN** its access log line names `203.0.113.7` as the client

#### Scenario: Error line carries the request id
- **WHEN** `POST /login/mfa` fails with an internal error
- **THEN** its `request failed` line carries the same request id as its access line, and the page shown names that id

#### Scenario: Abandoned request
- **WHEN** the browser closes the connection while `POST /login` is being served, and the handler returns without writing a response
- **THEN** the access log line for it has status 499

#### Scenario: Answer before the client leaves
- **WHEN** `GET /.well-known/openid-configuration` is answered with a body and the client closes the connection afterwards
- **THEN** the access log line for it has status 200
