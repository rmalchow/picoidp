## ADDED Requirements

### Requirement: Device result page
The page answering a device confirmation with Allow or Deny SHALL be a notice page without a way-on button. An allowed device SHALL be answered with a check mark and its message; a denied one
with the information mark and its message. The expired and unmeetable pages keep their way on.

#### Scenario: Allowed
- **WHEN** alice chooses Allow on the confirmation page for `kubectl`
- **THEN** the page shows a check mark and the message that the device is signed in, and has no way-on button

#### Scenario: Denied
- **WHEN** alice chooses Deny on the confirmation page for `kubectl`
- **THEN** the page shows the message that the device was not signed in, and has no way-on button
