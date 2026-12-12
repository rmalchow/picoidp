## Why

Today a user can do nothing about their own group memberships. A *membership* is the row in `memberships`
that puts one user into one group, optionally until an *expiry* (`expires_at`); past it the membership
counts as absent everywhere and a daily purge deletes it. When alice's membership in `wiki-editors` runs out
on 2027-01-31, she cannot ask for more time; when she sees that a group `oncall` exists, she cannot ask to be
let in. Both happen by mail or chat outside the idp, and an administrator then adds or renews her by hand in
the admin app.

The owner asked for self-service in My profile and a matching queue in the admin app:

> user should have two group lists: a.) who they are members of (with the option to request an extension if
> the expiry is set. b.) groups they can SEE (read permission) but are NOT a member of - here, they should be
> able to apply for membership. on the admin side, we need "pending approvals" (signups, extension,
> memberships) for everyone listing the ones they have the necessary permissions to handle

Sign-ups awaiting approval (the `signup` capability, `require_approval`) are the third kind of pending
decision. They already exist, but an approver only finds them through the Users list's "Awaiting approval"
filter and through the hourly mail.

## What Changes

- **Membership requests** (new table `membership_requests`, migration 00011 in all three dialects). A
  *request* is one user asking about one group: `join` (to become a member) or `extend` (to have a membership
  with an expiry extended), with an optional reason of at most 200 characters the user types, and when it was
  made. At most one open request per user and group. A request ends, by being deleted, when it is approved,
  declined or withdrawn, when the user or the group is deleted, when the membership is added or renewed by
  anyone (the request is moot), and, for `extend`, when the membership is removed or purged. Audit events
  `membership.request`, `membership.request.withdraw`, `membership.request.approve`,
  `membership.request.decline`, each on the group with the user as related object, like membership events.
- **Who may apply:** `join` for any group the user holds `read` on, by any path the permission check allows,
  and is not a current member of; `extend` for a current membership that has an expiry. No new setting.
- **Who decides:** whoever holds `members` on the group and `read` on the user, exactly what adding a member
  needs today (admin-api's permission table, row "Add a member"). Approving a `join` adds the membership with
  an optional expiry and note the approver picks; approving an `extend` sets the expiry the approver picks,
  prefilled with the current expiry plus the membership's last term.
- **Self-service API** (My profile): `GET /api/me/groups` (your groups, with expiry and any open request),
  `GET /api/me/groups/available` (groups you can read and are not in, searchable and paged),
  `POST /api/me/groups/{id}/request` (`{kind, reason}`), `DELETE /api/me/groups/{id}/request` (withdraw).
- **My profile:** a fourth section **Groups** (`/profile/groups`, between My apps and Profile) with two lists,
  **Your groups** (expiry, "Request extension" where one is set, "Extension requested" with Withdraw) and
  **Available groups** (search, Apply with an optional reason, "Requested" with Withdraw, "Show more").
- **Admin API:** `GET /api/approvals` (whether the caller may approve anything, and how many sign-ups and
  requests wait for them), `GET /api/requests` (the requests the caller may decide, paged),
  `POST /api/requests/{id}/approve` (`{expires_at, note}`), `POST /api/requests/{id}/decline`. Sign-ups keep
  `POST /api/users/{id}/approve`; their listing is the existing search (`kind=user&awaiting=1&permission=write`).
- **Admin app:** a page **Pending approvals** (`/admin/approvals`), in the sidebar under Overview for every
  caller who may approve anything, with the number waiting; it lists the sign-ups (Approve, Reject where the
  caller may delete the user) and the group requests (Approve with an inline expiry, prefilled for an
  extension; Decline). The Overview shows a card with the number waiting when it is not zero.
- **Mails:** new templates `membership-request` (to every active user who may decide it, except the
  requester) and `membership-decided` (to the requester, when approved or declined). Approver mails of every
  kind, sign-up approvals included, share one limit: at most one an hour per approver. No mail carries the
  reason the requester typed. The sign-up approval mail's list link now opens Pending approvals.
- **Docs:** `docs/users` (My profile's Groups, the approvals page), `docs/admin/mail.md` (the two templates and
  the shared limit), CHANGELOG under Unreleased.

## Capabilities

### New Capabilities

None: requests are part of the directory, their API and pages part of the existing capabilities.

### Modified Capabilities

- `directory`: new requirement Membership requests.
- `profile`: the app offers four sections; new requirement Own groups.
- `admin-api`: the permission table gains the decision on a request; new requirement Membership requests over
  the API.
- `admin-ui`: the sidebar gains Pending approvals; the Overview its card; new requirement Pending approvals.
- `signup`: approver mails share the hourly limit with membership request mails.

## Impact

- Backend: `internal/directory` (requests.go, memberships.go, purge.go, search.go), `internal/auth`
  (requests' mails beside signup.go), `internal/mail` (two templates), `internal/web` (me_groups.go,
  admin_requests.go), `cmd/idp/main.go` (who decides), migrations 00011 ×3.
- Frontend: profile `groups.ts`, routes, tabs, `me-api.ts`; admin `approvals.ts`, sidebar, Overview,
  `admin-api.ts`, audit labels.
- One table, six endpoints, two mail templates, no setting.
