## Context

Words used below, as this repo uses them:

- **Permission**: one of `read`, `write`, `members`, `create`, `delete`, `credentials`, `acl`, `admin`,
  held on an object through **ACL entries** (rows of `acl_entries`: principal, permission, target,
  recursive or not). `admin` implies all seven others (`backend/internal/access/permission.go`, map
  `implies`). Two kinds of `read` exist without an entry: **upward read** (whoever holds anything on an
  object reads the folders above it) and, since 8dc1600, **membership read** (a current member reads its
  group). Neither ever gives more than `read`.
- **Target** of an audit event: the object the event concerns (`audit_events.target_id`); the
  **related** object (`related_id`) is the other side, e.g. the user in a `membership.add` whose target is
  the group. An object's trail is every event with `target_id = X OR related_id = X`.
- **Instance administrator**: whoever holds `admin` recursively on the root folder
  (`CanRecursively(…, Admin, RootID)` in the handler). Every folder, user, group and client lies below
  the root, so an instance administrator holds `admin` on every object there is.

How it worked before this change (`backend/internal/web/admin_objects.go`):

```
GET /api/audit?object=X   gate: Can(caller, read, X)
                          filter per event (visibleEvents): acl.* → acl on target; else read on target
GET /api/audit            gate: instance administrator; no filter (every event, also those without target)
client_addr               only for an instance administrator
```

## Who sees what, before and after

Dev-data shapes: `staff/engineering` holds users `alice`, `bob`, … and groups; `wiki-editors` is a group.

| Caller | Holds | Before: `wiki-editors`' Audit tab | After |
|---|---|---|---|
| carol | `write` on `wiki-editors` | shown, every event on it (adds, removals, notes) | not offered; API 403 |
| ivan | `members` on `wiki-editors` | shown | not offered; API 403 |
| alice | member of `wiki-editors`, no entry | shown (member read, since 8dc1600) | not offered; API 403 |
| walter | `read` on `/`, recursive (the "auditor" recipe) | shown | not offered; API 403. The whole log was never his |
| bob | `admin` on `staff`, recursive | shown if `wiki-editors` lies below `staff` | the same: every event of everything below `staff` |
| admin | `admin` on `/`, recursive | everything, client addresses too | unchanged |

Worked example, bob with `admin` recursively on `staff`, opening alice (in `staff/engineering`):

| Event in alice's trail | Target | Before (bob) | After (bob) |
|---|---|---|---|
| `user.create` alice | alice | shown | shown |
| `user.update` alice (`enabled true → false`) | alice | shown | shown |
| `membership.add` alice → `wiki-editors` (root folder) | `wiki-editors` | shown if bob reads it | shown only if bob holds `admin` on `wiki-editors` |
| `acl.grant` alice `read` on `finance` | `finance` | hidden (no `acl` on `finance`) | hidden (no `admin` on `finance`) |
| `signin.failure` naming alice | alice | shown, without address | shown, without address |

## Goals / Non-Goals

**Goals:** an object's history only for its administrators; one rule for every event kind; the app
offers the Audit section only where the API would answer.

**Non-Goals:** a narrower whole-directory log for delegated administrators (see Decision 3); any new
permission, setting or endpoint; changing how events name their targets, actors and related objects.

## Decisions

### Decision 1: `admin` on the object, and `admin` on each event's target

The gate of `GET /api/audit?object=X` becomes `Can(caller, admin, X)`, and `visibleEvents` keeps an
event only when the caller's effective permissions on its target's path include `admin`. Both reuse the
existing machinery unchanged (`access.Can` and `access.Effective`, the same paths and grants the other
checks use); only the permission name changes. Membership read and upward read are `read` grants, so
they can never satisfy `admin`: no special case is needed to keep them out.

The per-event rule follows the gate for the same reason it did before: an object's trail also lists
events *related* to it but targeting something else (alice's `membership.add` targets the group). An
administrator of alice is not thereby an administrator of the group, so that event stays hidden unless
they administer the group too. The separate `acl`-for-ACL-events branch disappears because `admin`
implies `acl`.

The SQL query (`directory.Service.Audit`) does not change: it was and stays the trail of one object
(`target_id = ? OR related_id = ?`, indexed) or of everything, newest first, filtered page by page in Go.
No EXPLAIN comparison was needed for that reason.

*Rejected: a new `audit` permission* ("audit log is a separate permission, not included in READ").
It would let an auditor read history without administering, but it is a ninth permission in every
grant dialog, every effective-permission answer and every implication rule, for a need nobody has
stated yet. The owner chose `admin` for compactness; an `audit` permission can still be added later
without undoing this.

*Rejected: keep `read` but hide membership events from members.* It patches the one leak that prompted
the change and leaves the rest (`write` holders seeing everyone else's changes and notes), and it would
make the rule depend on the event kind again.

### Decision 2: the whole-directory log and events without a target stay as they are

`GET /api/audit` without an object already requires an instance administrator, who holds `admin` on
every object; applying "each event only with `admin` on its target" to it would hide nothing, so the
handler keeps showing it unfiltered. Events without a target (a `signin.failure` or `signin.throttle` for
a name that matched no user, a password reset requested for an unknown name) appear only in this
whole-directory log, exactly as before: they belong to no object, so no object's trail lists them, and
the only people who see them are instance administrators. The spec now says so explicitly ("those
without a target included").

### Decision 3: the sidebar's Audit log keeps its current gate

The sidebar offers **Audit log** (`/admin/audit`, the whole-directory log) when a root of the caller is
the root folder with `admin` among its permissions (`holdsWholeDirectory` in `rules.ts`), and the route
guard sends anyone else to the Overview. That already matches the API. *Rejected: offering it to
whoever holds `admin` anywhere*, as a log filtered to their objects: the API has no such listing (an
unfiltered scan of the whole trail, discarding most rows page by page, would be slow on the dev data's
size and could return empty pages), and it would be a new behaviour, not this change's.

### Decision 4: the app gates the Audit tab on the object's reported permissions

Every object the API returns carries the caller's effective permissions on it (`permissions`, the
closure, so `admin` is listed by name). `tabsOf(obj)` in `rules.ts` pushes `audit` only when
`can(obj, 'admin')`; the existing effect in `object-pane.ts` then sends `/admin/objects/{id}/audit` on any
other object to Attributes, as for any section not offered. The app derives nothing itself.

### What else was checked

- **Overview "Recent activity"** (`overview.ts`): the whole-directory log's latest eight events, shown
  only with `holdsWholeDirectory`: unchanged.
- **Sign-in statistics** (`GET /api/statistics`, the Overview card and Statistics page): counts, not
  events, and only for instance administrators: unchanged.
- **My profile**: no audit view. Its "Sign-ins" are the user's sessions, not audit events: unchanged.
- **`directory.UserCreated`** reads `audit_events` to refuse a replayed sign-up link; it shows nothing to
  anyone: unchanged.

## Risks / Trade-offs

- [A delegated administrator holding `write`/`credentials` (the helpdesk recipe) loses the history of
  the users they look after] → intended; they get it back with `admin` on the folder. CHANGELOG names it.
- [The "auditor" recipe (`read` on the root, recursive) no longer shows any history] → docs say so; an
  auditor who must read history needs `admin`, or a future `audit` permission (Decision 1).
