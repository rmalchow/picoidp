## Why

The **audit trail** is the table `audit_events`: one row per directory write or sign-in event, with the
time, the **actor** (who did it), the **action** (`membership.add`, `acl.grant`, `user.update`, …), the
**target** (the object it concerns), an optional **related object** (for `membership.add` on a group, the
user added) and a **detail** (the changed fields, a membership's note, …). The admin app shows it in two
places: an object's **Audit** tab (`GET /api/audit?object={id}`: the events targeting or related to that
object) and **Administration › Audit log** (`GET /api/audit` without an object: the whole directory).

Until now an object's Audit tab needed only `read` on the object, and each event in it needed `read` on
the event's target (`acl` for an ACL event). That was tolerable while `read` came only from ACL entries.
Since change `member-reads-group` (commit 8dc1600), **every member of a group holds `read` on that group**.
With the old rule every member would see the group's whole history: who was added and removed, when, by
whom, and the membership notes an administrator wrote ("contractor until March", "on probation"). That
is not what membership is for.

**Owner decision (fixed):** *"audit log is a separate permission, not included in READ" … "or we make it
admin only anyways"*. The owner chose the second: **the history of an object is for its administrators**.

## What Changes

- **admin-api, "Operation permissions"**: listing an object's audit events needs `admin` on the object
  (was `read`). Read, list members and so on keep `read`.
- **admin-api, "Audit listing"**: in an object's trail each event is shown only when the caller holds
  `admin` on the event's target, for every kind of event (an ACL event needed `acl` before; `admin`
  implies `acl`). The whole-directory trail is unchanged: it already needs `admin` recursively on the
  root folder, which is `admin` on every target, so it keeps showing every event, those without a target
  included. Client addresses stay with root administrators.
- **admin-ui, "Directory browser"**: an object offers its Audit section only when its permissions (as the
  API reports them on the object) include `admin`; a path to `…/audit` on another object leads to
  Attributes, as any section the object does not offer. **"Audit log in the app"** refers to that.
- Docs (`docs/users/audit-log.md`, `permissions.md`, `admin-app.md`, `caveats-and-faq.md`) and the
  CHANGELOG say who loses the history: holders of `read`, `write`, `members`, `create`, `delete`,
  `credentials` or `acl` without `admin`, and group members.

Unchanged: who sees the whole-directory log, the Overview's "Recent activity" and the sign-in statistics
(all `admin` recursively on the root); how targets, actors and related objects are named inside an event;
My profile (it has no audit view: its sign-in list is sessions).

No new permission, table, setting or endpoint.

## Capabilities

### New Capabilities

### Modified Capabilities
- `admin-api`: Operation permissions, Audit listing
- `admin-ui`: Directory browser, Audit log in the app

## Impact

- `backend/internal/web/admin_objects.go` (`audit`, `visibleEvents`): one permission name in each.
- `frontend/projects/admin/src/app/rules.ts` (`tabsOf`).
- Tests: `backend/internal/web/admin_test.go`, `admin_stats_test.go`; `rules.spec.ts`.
- A visible access change for delegated administrators without `admin`: their Audit tabs disappear.
