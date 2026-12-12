## Context

### What exists

- **Memberships** (`directory` spec, `internal/directory/memberships.go`). A row of `memberships` puts one
  user (`member_user_id`) into one group (`group_id`), at most once per pair, with an optional `expires_at`,
  a free-text `note`, `created_at` (when the row was inserted, i.e. when the user was first added) and
  `updated_at` (set at insert and again by every *renewal*: `AddMember` on a pair that already has a row
  replaces its expiry and note and stamps `updated_at`; nothing else writes the row). A membership past its
  expiry counts as absent at once; the purge job (`purge.go`) deletes it at start and daily, auditing
  `membership.expire`.
- **Adding a member over the admin API** (`POST /api/groups/{id}/members`, `admin_members.go`) needs, per the
  admin-api permission table, `members` on the group **and** `read` on the member. The admin app's inline
  **Renew** (`relations.ts`) is the same call on an existing pair, offered only when the member is readable:
  a row opens below the entry with a date field (`<input type="date">`, the membership then ends at
  23:59:59 local time of that day, `fromDateInput`) and a note.
- **Sign-up approval** (`signup` spec, `internal/auth/signup.go`). A user created awaiting approval
  (`approved_at` null) is mailed about to every active user holding `write` on them (`mailApprovers`, who
  is asked through the hook `Approvers`, set in `main.go` to `access.Holders(write)`), at most once an hour
  per approver (`approvalMails.take`). `POST /api/users/{id}/approve` approves (`write` on the user) and
  mails the user (`SendApproved`). Rejecting is deleting the user.
- **Who holds what** (`access`): `Allowed(user, p, recursive)` renders "the user holds p on row o" as an SQL
  condition over `directory_objects o`; `Holders(p, object)` is the reverse, the active users holding p on an
  object. Both follow every path the permission check allows (the user, their groups, the folders above
  either).

### What the owner decided (binding)

1. The approver of an extension picks the new expiry; the field is prefilled with the current expiry plus the
   membership's original term.
2. A user may apply to every group they hold `read` on and are not a member of. No per-group setting.
3. Approvers are mailed about a new request at most once an hour each, as sign-up approvers are; the requester
   is mailed when approved or declined; no mail echoes what the requester typed into its subject.
4. Membership and extension requests are decided with `members` on the group; sign-ups stay with `write` on
   the user.
5. Naming: My profile's two lists are **Your groups** and **Available groups**.

## Goals / Non-Goals

**Goals:** a user asks to join or to be extended without leaving My profile; whoever may make the change
finds every pending decision of theirs on one page and is told by mail; the requester learns the outcome.

**Non-Goals:** per-group "open for applications" switches, approval chains or quorums, a history of decided
requests beyond the audit trail, requests to *leave* a group, requests by an administrator on someone's
behalf, an approver's message to the requester.

## Decisions

### 1. One table, one open request per user and group

```
membership_requests
  id          uuid  PK
  group_id    → user_groups(id)  ON DELETE CASCADE
  user_id     → users(id)        ON DELETE CASCADE
  kind        'join' | 'extend'
  reason      text, 0–200 characters
  created_at  time
  UNIQUE (group_id, user_id)
  INDEX (created_at, id)          -- the approver's listing, newest first
```

The unique pair is the "one open request" rule: a second request for the same pair is a conflict (409
`requested`) whatever its kind, so alice cannot have both a `join` and an `extend` open for `wiki-editors`.
There is no `status` column: a decided, withdrawn or moot request is **deleted**, as the directory deletes
rather than marks everything else ("Deleted objects SHALL be removed, not marked"). Its history is the audit
trail.

Rejected: a `status` column keeping decided rows. Nothing reads them that the audit trail does not already
answer ("who approved alice into wiki-editors, when?" is the `membership.request.approve` event), and it
would need its own purge.

### 2. When a request ends

| Event | `join` request | `extend` request |
|---|---|---|
| approved, declined, withdrawn | deleted | deleted |
| user or group deleted | deleted (foreign key cascade, no event of its own, like the memberships) | same |
| the pair's membership added or renewed by anyone (`AddMember`) | deleted: the user is in | deleted: the expiry was just set by someone who may |
| the pair's membership removed or purged | stays: still a valid wish | deleted: nothing left to extend |

Worked example: alice asks to extend `wiki-editors` (until 2027-01-31). Before anyone opens Pending
approvals, bob renews her from the group's member list until 2027-06-30. The renewal's transaction deletes
her request; her Groups section shows "until 2027-06-30" and no "Extension requested"; bob's Pending
approvals no longer lists it. Nobody is mailed a decision, because nobody decided the request: bob made a
membership change, audited as `membership.update` as always.

The deletions in the last two rows are part of the membership write's transaction and record no event of
their own: the membership event is the record.

An `extend` request whose membership has *expired* but is not yet purged (at most a day) is still listed and
can still be approved: approving renews the same row, exactly as the admin's Renew would.

### 3. Who may ask

- `join`: the group must be readable by the user (`access.Can(read)`), and the user must not be a current
  member (an expired-but-unpurged row does not count: a renewal is then the right outcome). Otherwise 404
  when the group is unreadable or does not exist (no probing for group ids), 409 `member` when already in.
- `extend`: the user must be a current member with an expiry. Reading the group is **not** required: alice
  sees her own groups in "Your groups" whether or not she holds `read` on them (her membership is about
  her). 409 `not_member` / `no_expiry` otherwise.
- The reason: optional, at most 200 characters, one line (no control or format characters), refused with 422
  naming `reason`.

Spam: one open request per pair, and approvers are mailed at most hourly (Decision 7). A user who requests,
withdraws and requests again a hundred times writes two hundred audit events and mails each approver at most
once. Rejected: a per-user request throttle. The user is signed in and every event names them; the cheap
abuse (mail) is already capped, and a throttle is one more in-memory limiter to explain.

### 4. Who decides: `members` on the group **and** `read` on the user

The owner's decision names `members` on the group, "the permission the admin API already requires to add
members". The permission table's row "Add a member" says `members` on the group **and `read` on the member**,
and Renew is offered only on readable members. Approving a request *is* adding or renewing a member, so it
takes the same pair. Without `read`, the approver could not even see who is asking (a relation listing names
an unreadable user by id only, never by name).

Worked example: `dora` holds `members` on `eng-admins` and `read` recursively on `staff/engineering`. alice
(in `staff/engineering`) asks to join `eng-admins`: dora sees and may decide it. uma (in `staff/hr`, which
dora cannot read) asks too: dora is neither mailed nor shown uma's request; whoever holds `members` on
`eng-admins` and reads `staff/hr` (the `admins` group, through `admin` on the root) is.

Decline takes the same pair as approve: one rule for "decide", and the listing shows exactly what the caller
may decide. Sign-ups keep `write` on the user (`POST /api/users/{id}/approve`, unchanged).

### 5. The prefilled expiry: current expiry plus the last term

The owner: "current expiry plus the membership's original term (expiry minus when the membership was
added)". What is stored: `created_at` (first added) and `updated_at` (when the current expiry was set: the
insert or the latest renewal). The term is taken from **`updated_at`**, "when the current expiry was set",
which equals `created_at` for a membership never renewed:

| Membership | `created_at` | `updated_at` | `expires_at` | term | prefilled |
|---|---|---|---|---|---|
| alice in `wiki-editors`, never renewed | 2026-12-01 | 2026-12-01 | 2027-01-01 | 31 days | 2027-02-01 |
| zoe in `oncall`, added for a month in January, renewed on 2027-01-25 for 90 days | 2027-01-01 | 2027-01-25 | 2027-04-25 | 90 days | 2027-07-24 |

With `created_at`, zoe's term would be 114 days and grow with every renewal; the latest term is what the
group's owner chose last. The suggestion is computed by the server and returned on each `extend` row as
`suggested_expires_at`:

- base = the later of `expires_at` and now (an expired-but-unpurged membership is extended from today);
- term = `expires_at` − `updated_at`, at least one day (an administrator may have set an expiry in the past,
  making the term zero or negative);
- suggested = base + term.

The approver may change it, or clear it for no expiry (as Renew does). Rejected: storing the term in a new
column at every add (a schema change for a hint), and computing it in the browser (the admin app would
need `updated_at` on the row, which no listing exposes).

### 6. API shape

**Self-service** (`/api/me/…`, My profile's session, as every self-service endpoint):

| Endpoint | Answer |
|---|---|
| `GET /api/me/groups` | the caller's current memberships, by group name: `[{id, name, description, expires_at, request}]`, unpaged |
| `GET /api/me/groups/available?q=&after=&limit=` | groups the caller reads and is not a current member of, by name, `{items, next, total}`; each `{id, name, description, request}` |
| `POST /api/me/groups/{id}/request` `{kind, reason}` | 201 with the request `{kind, reason, created_at}` |
| `DELETE /api/me/groups/{id}/request` | 204; 404 when there is none |

`request` is the open request for that group or `null`. "Your groups" is unpaged: a user's own memberships
are what administrators gave them, tens at most; "Available groups" may be every group of a large directory
and reuses the search (`directory.Find` with a new `NotMember` filter and the caller's read condition), so it
is paged by the listing cursor and searchable with `q` exactly as the admin search is.

**Admin** (`/api/…`, the admin session):

| Endpoint | Needs | Answer |
|---|---|---|
| `GET /api/approvals` | nothing | `{approver, signups, requests}`: whether the caller holds `write` on some user or `members` on some group, and the numbers waiting that the caller may decide |
| `GET /api/requests?after=&limit=` | per row | the requests the caller may decide, newest first, paged; each with `id, kind, reason, created_at`, `group` and `user` rendered as objects (readable by construction), and for `extend` the membership's `expires_at` and `suggested_expires_at` |
| `POST /api/requests/{id}/approve` `{expires_at, note}` | `members` on the group, `read` on the user | 204 |
| `POST /api/requests/{id}/decline` | same | 204 |

A request the caller cannot read the group or user of answers 404, as an object outside the delegation does;
readable but without `members` answers 403. A request decided meanwhile no longer exists: 404 — the admin app
says "already decided" and reloads.

`expires_at` on approve: absent or `null` is no expiry, for both kinds (as `POST …/members`). `note`: absent
keeps an `extend`'s current note and gives a `join` none; a value replaces it. The approval runs in one
transaction: the request row is deleted (exactly one row, else 404: two approvers at once produce one
membership change, one approval event and one 404), the membership added or renewed with its usual event,
and `membership.request.approve` recorded.

Sign-ups waiting are listed by the existing search, `GET /api/search?kind=user&awaiting=1&permission=write`,
already paged and filtered by the caller's rights. `GET /api/approvals` exists so that the sidebar and the
Overview need one request for the badge, not four (two "may approve" checks, two counts). Rejected: one merged
listing of sign-ups and requests (`GET /api/approvals?…` with mixed rows): the two kinds carry different
objects and actions, would need a cursor across two tables, and the sign-up half exists already.

### 7. Mails

Two new templates in `internal/mail/templates`, plain text like the others:

- `membership-request`, to the deciders: subject "A group request on `<issuer>` is waiting for your
  approval" (nothing the requester typed); body: the requester's display name and username, the group's name,
  for `extend` the current expiry, and a link to `/admin/approvals`. **The reason is not in the mail**: it is
  free text an authenticated user controls, sent to people who did not choose to receive it; the admin app
  shows it, escaped.
- `membership-decided`, to the requester when a request is approved or declined (not when withdrawn or made
  moot): subject "Your group request on `<issuer>` was approved" or "…was declined"; body: the group's name
  and, approved, the new expiry or that there is none, and a link to `/profile/groups`. Sent only when the
  requester is active, as `signup-approved`.

Who is mailed about a request: the active holders of `members` on the group (`access.Holders`) who also hold
`read` on the requester (Decision 4), minus the requester. The hook is `auth.Service.RequestApprovers`, set
in `main.go` beside `Approvers`; auth still does not import access. Nobody to mail is logged as a warning
with the group's and user's ids, as for sign-ups.

**One hourly limit for every approval mail.** `approvalMails.take(approver)` is shared: within an hour an
approver gets at most one mail of either kind. Each mail ends with the link to Pending approvals, which lists
everything waiting, so a second mail within the hour would add nothing. The sign-up approval mail's list link
changes from `/admin/users?awaiting=1` to `/admin/approvals` accordingly (its link to the user stays).
Rejected: a separate limit per kind — two mails an hour about "something is waiting", pointing to the same page.

The sending loop of `mailApprovers` (cap, look up the approver, send, log) is factored into one helper used by
both, so the cap and the logging rules (template and user id, never an address) stay in one place.

### 8. My profile: a fourth section "Groups"

Tabs: **My apps, Groups, Profile, Security**; path `/profile/groups`, icon `users`. Groups sit next to My apps
because both are about what the account gives access to; Profile and Security are about the account itself.

```
┌ Your groups ──────────────────────────────────────────────────┐
│ wiki-editors   Wiki authors            until 2027-01-31        │
│                                         [Request extension]    │
│ oncall         Pager rotation          until 2027-02-28        │
│                                  Extension requested [Withdraw]│
│ engineering    All engineers                                   │
└───────────────────────────────────────────────────────────────┘
┌ Available groups ────────────────────────── [ Search groups… ] ┐
│ eng-admins     Engineering admins                    [Apply]   │
│ finance        Finance team          Requested [Withdraw]      │
│                        [Show more]                             │
└───────────────────────────────────────────────────────────────┘
```

"Request extension" and "Apply" open an inline row below the group: "Reason (optional)", Send, Cancel; Escape
cancels. "Available groups" loads 25 at a time; "Show more" appends the next page; typing in the search field
reloads from the first page after a short pause. Empty states: "You are not a member of any group." and "No
groups are available to you." (or "No group matches." while searching).

Rejected: the admin app's numbered pager in My profile. The profile app has no pager, and a user scrolling a
list of groups to apply to wants search first; "Show more" is one button and no new kit component.

### 9. Admin app: Pending approvals

Sidebar: **Pending approvals** directly under Overview, with the number waiting as a pill when it is not zero,
shown when `GET /api/approvals` says `approver`. Route `/admin/approvals`. The numbers reload after every
decision on the page and on every navigation to the Overview or the page.

The page has two cards, each paged like every list in the app:

- **Sign-ups** — users awaiting approval the caller holds `write` on: chip (with "Awaiting approval"), email,
  when created; **Approve** (the existing `POST /api/users/{id}/approve`, its notice as the user page's:
  "Approved nina. They have been sent an email.") and, where the caller holds `delete` on the user,
  **Reject**, confirmed inline (deleting the user, which is what rejecting is). Shown only when the caller may
  approve sign-ups at all.
- **Group requests** — user chip, "asks to join" / "asks to extend" and the group chip, the reason (as text,
  never markup), when asked, and for an extension "until 2027-01-31". **Approve…** opens an edit row below
  the entry, as Renew does (one at a time, focused, Escape or Cancel closes it and returns the focus): an
  "Expires" date, empty for a join, prefilled with `suggested_expires_at` for an extension, and for a join a
  note; **Approve** sends it. **Decline** is confirmed inline.

The Overview shows, when something waits, a card "N pending approvals" with a link to the page. Rejected: a
fifth count tile — the tiles count directory objects the lists show; pending decisions are a to-do, worded
and placed as one.

### 10. Audit

| Action | Actor | Target / related | Detail |
|---|---|---|---|
| `membership.request` | the requester | group / user | `group`, `member`, `kind`, `reason` |
| `membership.request.withdraw` | the requester | group / user | `group`, `member`, `kind` |
| `membership.request.approve` | the approver | group / user | `group`, `member`, `kind`, `expires_at` |
| `membership.request.decline` | the approver | group / user | `group`, `member`, `kind` |

The approval is followed in the same transaction by the usual `membership.add` or `membership.update`. The
reason is recorded once, with the request; it is not a secret. The admin app's audit labels gain "Membership
request …" with the verbs withdrawn and declined.

## Risks / Trade-offs

- **Requests a decider cannot see.** A group whose only `members` holders cannot read the requester never
  sees that request. That is today's rule for adding members, surfaced earlier; the warning "no approver" is
  logged when nobody may decide.
- **Mail volume**: bounded per approver per hour; a requester gets at most one mail per decision.
- **Reason text** is shown in the admin app and recorded in the audit trail; Angular escapes it, and it
  never reaches a mail.

## Migration Plan

Migration 00011 creates `membership_requests` in all three dialects; nothing to backfill. Rolling back is
restoring the backup and running the previous image, as for every migration.
