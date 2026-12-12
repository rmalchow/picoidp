## 1. Directory

- [x] 1.1 Migration 00011 `membership_requests` in sqlite, postgres and mysql
- [x] 1.2 `requests.go`: model, `RequestMembership`, `WithdrawRequest`, `ApproveRequest`, `DeclineRequest`, listings, suggested expiry
- [x] 1.3 `AddMember` (tx helper) drops the pair's request; `RemoveMember` and the purge drop an `extend` request
- [x] 1.4 `ObjectQuery.NotMember`; existence check for "may approve"
- [x] 1.5 Store tests on all three dialects

## 2. Mails

- [x] 2.1 Templates `membership-request`, `membership-decided`; mail tests
- [x] 2.2 auth: shared approver mail loop, `MailRequestApprovers`, `SendRequestDecided`; `RequestApprovers` hook set in main
- [x] 2.3 Sign-up approval mail's list link → `/admin/approvals`

## 3. Web

- [x] 3.1 Self-service `GET /api/me/groups`, `GET /api/me/groups/available`, `POST`/`DELETE /api/me/groups/{id}/request`
- [x] 3.2 Admin `GET /api/approvals`, `GET /api/requests`, `POST /api/requests/{id}/approve|decline`
- [x] 3.3 Handler tests

## 4. Frontend

- [x] 4.1 Profile: Groups section, route and tab, `me-api.ts`; specs
- [x] 4.2 Admin: Pending approvals page, sidebar entry with count, Overview card, `admin-api.ts`, audit labels; specs

## 5. Docs and release

- [x] 5.1 docs/users, docs/admin/mail.md, CHANGELOG
- [x] 5.2 `development/dev test`, `check`, `ui-check`
