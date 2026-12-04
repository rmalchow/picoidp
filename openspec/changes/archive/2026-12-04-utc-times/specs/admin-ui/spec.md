## ADDED Requirements

### Requirement: Dates in the browser's time zone
The app SHALL show times and dates in the browser's time zone, times found in an audit event's detail
included. An expiry SHALL be picked as a day and sent as the instant that ends that day in the browser's
time zone (23:59:59 local), and SHALL be shown as the local day of its instant.

#### Scenario: Expiry picked
- **WHEN** an administrator in a browser set to Europe/Berlin picks 2027-01-31 as alice's expiry and saves
- **THEN** the request body is `{"expires_at": "2027-01-31T22:59:59.000Z"}`

#### Scenario: Expiry shown
- **WHEN** alice's expiry is `2027-01-31T22:59:59Z` and her page is opened in a browser set to Europe/Berlin
- **THEN** the expiry reads 2027-01-31

#### Scenario: Time in an audit detail
- **WHEN** the detail of a `user.update` event holding `{"changes": {"expires_at": [null, "2027-01-31T23:30:00Z"]}}` is opened in a browser set to Europe/Berlin
- **THEN** the new value reads 2027-02-01 00:30:00
