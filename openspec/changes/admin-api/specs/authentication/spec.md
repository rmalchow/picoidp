## MODIFIED Requirements

### Requirement: Email delivery
Email SHALL be sent over SMTP to the server named by the required `IDP_SMTP_URL`: `smtps://` for implicit
TLS, `smtp://` for STARTTLS, which SHALL be required unless the URL carries `?tls=none`; `tls=none`
together with credentials SHALL be refused at start. The sender SHALL be `IDP_MAIL_FROM`, by default
`noreply@` followed by the host name of `IDP_BASE_URL` without port. Messages SHALL be plain text from templates embedded
in the binary. Sending SHALL NOT delay the response to the request that caused it. Messages and errors
SHALL be logged without tokens, links carrying them, or SMTP credentials.

#### Scenario: Plain text with credentials
- **WHEN** `IDP_SMTP_URL` is `smtp://idp:s3cret@mail.example.org:587?tls=none`
- **THEN** the binary refuses to start, naming `IDP_SMTP_URL` and not `s3cret`

#### Scenario: Server down
- **WHEN** a reset email cannot be delivered
- **THEN** the forgot-password page answers as usual and the error is logged without the link
