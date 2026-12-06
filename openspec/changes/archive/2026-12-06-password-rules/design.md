## Decisions

### 1. "Name" is the username

The line says "Not your name or email". The name the user types to sign in is the username; the
display name ("Alice Smith") is free text an administrator or the user sets and may change at any time,
and comparing against it would refuse passwords for a reason the user cannot see on the form. So the
check compares the username, the email and the email's local part.

### 2. Equality, not containment

`alice-is-great` contains the username but is a far better password than `alice`. The rule forbids
only the exact value (after NFC and case folding); anything longer is the user's choice. A containment
rule would also refuse many good passphrases of users with short usernames.

### 3. The reset path checks after the token

`ResetPassword` needs the user to know the username and email, so it reads the token first. A request
with both an invalid token and a too-short password is now answered as an invalid link (it was a
password error). The answer for a valid token is unchanged.

### 4. The rule line is written in the templates, not passed in

The line "At least 8 characters. Not your name or email." appears in two server templates and one
Angular component. A Go constant fed to the templates and an API for the app would cost more than the
three copies; the spec's scenario names the exact text, so a drift is a spec deviation a reviewer sees.

### 5. Rejected: a common-password list

An embedded list of the most common passwords, or a query to the Have I Been Pwned range API, was
considered. The owner decided against any blocklist (proposal §10): an embedded list grows the binary
and is never complete; the range API adds an outbound dependency to an idp that otherwise needs only
SMTP. The length minimum and the name/email rule catch the worst choices.

### 6. No admin-api delta

The split lists admin-api for this change, but the admin API has no endpoint that sets a password
(the administrator only sends links). Nothing in admin-api changes.
