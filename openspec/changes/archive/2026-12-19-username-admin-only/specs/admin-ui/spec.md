## ADDED Requirements

### Requirement: Username changed by admins only
The admin app SHALL show an object's username as an input only to an actor holding `admin` on that object. For an actor
holding `write` but not `admin` it SHALL be text, and a save SHALL NOT send a changed username.

#### Scenario: Writer without admin
- **WHEN** `dora`, holding `write` but not `admin` on `dave`, opens `dave`'s Details to edit
- **THEN** `dave`'s username is text, and the other fields remain inputs

#### Scenario: Admin
- **WHEN** `carol`, holding `admin` on `dave`, opens `dave`'s Details to edit
- **THEN** `dave`'s username is an input
