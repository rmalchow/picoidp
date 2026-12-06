## Context

Carries the email part of requirement 18 of the sign-in rework proposal and its threat-model row
"`write` on dave (dora): cannot change his email". The rest of requirement 18 (deleting a password,
removing factors, sending a sign-in) arrives with admin-credential-actions.

## Decisions

### 1. `write` and `credentials`, not `credentials` alone

The email is still an attribute, edited in the same form and the same `PATCH` as the display name; it
only becomes more dangerous. Requiring both keeps "change attributes needs `write`" true and adds the
second permission for this one field. A helpdesk group holding only `credentials` (the documented
"support" example) therefore still cannot change addresses, which is what a reader of the permission
table expects: `credentials` alone never edits attributes.

Rejected: `credentials` alone for the email field. It would make the attribute form editable for a
holder of `credentials` without `write`, but only for one field, and the app's "Edit" button would
need a special case.

### 2. Oneself needs only `write`

alice, holding `write` on herself, may change her own email through the admin API today
(access-control "Own email through the admin API"). The threat is redirecting **someone else's** mail;
redirecting one's own gains nothing. Asking her for `credentials` on herself would break that case for
no gain.

### 3. The notice goes to the old address only, without the new one

The old address is the one whose owner may not know of the change; the new owner just set it. Naming
the new address would hand it to whoever reads the old mailbox, which may be a typo being corrected or
a mailbox the user left. The notice says only that it changed and to tell an administrator if that is
unexpected. It is sent for every successful change, also one's own: one mail is cheaper than a rule
about when not to send it.

### 4. Sent by the web handler after the commit

`patchObject` already has the user as loaded before the change (it computes the patch from it). It
calls `auth.SendEmailChanged(u)` after `UpdateUser` returned without error, so a refused or failed
change sends nothing; the mail runs in the background like every other mail (authentication "Email
delivery": sending never delays the answer).
