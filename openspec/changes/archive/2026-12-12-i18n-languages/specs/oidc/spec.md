## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, the device authorization endpoint included, and exactly the
features the provider supports: response type `code`, response mode `query`, the grant types
`authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`,
the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `select_account`, `consent`), the offered languages as
`ui_locales_supported`, the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`

#### Scenario: Device authorization endpoint
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org` and the discovery document is requested
- **THEN** `device_authorization_endpoint` is `https://www.idp.acmealias.org/oauth2/device_authorization`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

#### Scenario: Prompt values
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login`, `select_account` and `consent`

#### Scenario: Supported languages
- **WHEN** the discovery document is requested
- **THEN** `ui_locales_supported` is exactly the offered languages: `en`, `de`, `es`, `fr`, `ja`, `ko` and `zh-Hans`

### Requirement: Requested language
`/oauth2/authorize` and `/oauth2/logout` SHALL take an optional `ui_locales`, a space-separated list of
language tags in order of preference, as the application's hint for the language of the pages they lead
to. Its tags SHALL be taken one by one in the order given; malformed tags SHALL be skipped, and the first tag
that matches an offered language SHALL decide that language as the page language rules
state; a `ui_locales` that matches none, or is malformed, SHALL be ignored and SHALL NOT make the request
fail. The return target with which an authorization request reaches the sign-in SHALL carry, as
`ui_locales`, only the offered language matched, and no `ui_locales` when none matched. The sign-out
confirmation of `/oauth2/logout` SHALL keep the matched language through its form.

#### Scenario: Hint kept through the sign-in
- **WHEN** wiki's request carries `ui_locales=de-AT pt` and the browser holds no session for wiki
- **THEN** the browser is sent to `/login` with a return target carrying `ui_locales=de` and no other `ui_locales`, and the sign-in pages of that request are German unless a language is picked

#### Scenario: Order of the hint kept
- **WHEN** wiki's request carries `ui_locales=gsw en`
- **THEN** its pages are German, Swiss German matching German before English is considered

#### Scenario: Unmatched hint
- **WHEN** wiki's request carries `ui_locales=pt`, or `ui_locales=zh-TW`, or `ui_locales` of 2,000 characters naming no offered language
- **THEN** the request proceeds as without it, and its return target carries no `ui_locales`

#### Scenario: Sign-out in the hint's language
- **WHEN** Harbor sends a signed-in browser to `/oauth2/logout` with `client_id=harbor` and `ui_locales=de`, and the browser sends `Accept-Language: en`
- **THEN** the question "Sign out of Harbor?" is asked in German

