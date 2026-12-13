## Why

"Send sign-in" (`POST /api/users/{id}/sign-in-mail`) mails a user where to sign in. Anyone holding the
`credentials` permission on a user may press it, as often as they like. The security review (finding X-03,
variant B) noted that a delegate with that permission can therefore send a user any number of mails from
the idp's own sender. The mail's only text the delegate influences is the user's display name in the
greeting, so it is a poor phishing vehicle, but it is a mail bomb with the idp's name on it. Each call is
audited, so the delegate is named; the volume is the harm.

The review's variant A (an applicant's chosen name reaching approvers in the approval mail) stays as it
is: approvers are administrators, the mail's link points to the idp's own admin app, and the name is
what tells them who asks. Approval mails are already limited to one an hour per approver.

## What Changes

- "Send sign-in" refuses a second mail to the same user within a minute: 429 `too_soon` with
  `Retry-After: 60`; nothing is sent or recorded. The admin app shows the reason in each language.
- The in-memory limiter that already spaces approval mails (`approvalMails`) becomes one type, `mailGap`,
  used with its own gap for each kind of mail.

A minute is enough to stop a flood (at most 60 an hour, each audited) and invisible to an administrator
who presses the button once, or twice by accident.

## Impact

- `backend/internal/auth/signup.go`, `welcome.go`, `admin.go`, `service.go`, `requests.go`;
  `backend/internal/web/admin_creds.go`; test in `admin_test.go`.
- `i18n/*/kit.json`: `api.too_soon`.
- Spec `admin-api`, requirement "User credentials over the API".

The gap lives in memory, per process: a restart forgets it, and two replicas each keep their own. That
is the same trade-off approval mails already make; a table for it would not pass "a reason a reviewer
would accept".
