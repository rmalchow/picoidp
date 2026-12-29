## ADDED Requirements

### Requirement: Sign-ins of a user
The Credentials tab of a user SHALL show a "Sign-ins" group to an administrator with `credentials` on the user,
and to no other administrator. It SHALL list the user's sign-ins as the API lists them: the application, the
kind (device or browser), when it was allowed, its last use and its end. Each sign-in SHALL have an action
that ends it. Ending a browser application's sign-in SHALL say in its question that the browser stays
signed in. "End all device sign-ins" SHALL be shown when the user has one or more device sign-ins; before it
asks, it SHALL name their number and the count per application. The group SHALL say that there are no
sign-ins when there are none.

#### Scenario: Question names the counts
- **WHEN** the administrator opens the Credentials tab of ana, who holds two device sign-ins of picogit and one of kubectl
- **THEN** "End all device sign-ins…" asks whether to end the device sign-ins of ana, naming picogit with 2 and kubectl with 1, and says that the browser sessions and the other sign-ins stay

#### Scenario: Browser sign-in
- **WHEN** the administrator chooses to end ana's sign-in of wiki, a browser sign-in
- **THEN** the question says that the browser stays signed in and that the application can sign the person in again without a question

#### Scenario: Without the permission
- **WHEN** an administrator without `credentials` on ana opens her page
- **THEN** the group is not shown
