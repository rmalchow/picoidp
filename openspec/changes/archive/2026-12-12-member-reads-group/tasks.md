## 1. Backend

- [x] 1.1 Principal set keeps the current memberships' groups with their paths (`principals.go`); `readGrants` adds a non-recursive `read` per group, so the per-object check, `Effective` and every listing condition carry it
- [x] 1.2 `Roots` skips the member read; `ReadsAsMember`; `Holders` comment
- [x] 1.3 `GET /api/objects/{id}/effective`: `read_as_member`, `read_from_below` only without it
- [x] 1.4 Store tests on all three databases (`access/member_test.go`): group and folders above read, siblings and members not, expired membership, removal after the cache, listing agrees, roots, entries, granting rule; API test (`TestMemberReadsGroupAPI`)
- [x] 1.5 Timing of a plain member's group list on a copy of the dev data (design.md Decision 2)

## 2. Admin app

- [x] 2.1 "Check a user" says "read as a member of …"; `Effective.read_as_member`; unit test

## 3. Specs, docs

- [x] 3.1 Spec deltas: access-control, admin-api, admin-ui, profile
- [x] 3.2 `docs/users/permissions.md`, `docs/users/caveats-and-faq.md`, CHANGELOG

## 4. Verify

- [x] 4.1 `development/dev check`, `development/dev test`, `development/dev ui-check`
