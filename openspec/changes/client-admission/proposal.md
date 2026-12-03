## Why

Today every OIDC client of the idp is either **open** or **restricted**. That is one boolean column,
`clients.restricted`, created in `backend/migrations/<dialect>/00007_oidc.sql`:

- **Open** (`restricted = 0`): every *active* user may sign in to the client. "Active" is the
  directory's word for a user who is enabled and whose `expires_at` has not passed.
- **Restricted** (`restricted = 1`): only members of the client's **admitted groups** may sign in.
  The admitted groups are rows of the table `client_groups (client_id, group_id)`. Membership counts
  directly or **transitively** (alice is in `engineering-leads`, which is itself a member of
  `wiki-editors`, so alice counts as a member of `wiki-editors`), and memberships whose expiry time has
  passed do not count.

The check that decides this is called the **client gate** (oidc spec, requirement "Client gate"; code
`oidc.Admitted` in `backend/internal/oidc/gate.go`). It runs at every authorization, code exchange,
refresh, userinfo request and introspection, so taking somebody's access away also ends their existing
sign-ins at the next refresh.

Two things are wrong with this model:

1. **"Open" is a silent default that grants everybody.** A client created in the admin app with the
   checkbox "Only members of the admitted groups may sign in" left unticked admits every active user,
   including users created later in unrelated parts of the tree. Nothing on the client says *who* may
   sign in; you have to know what the absence of the flag means.
2. **Groups are the only way to say who.** The directory already organises people by **folders**
   (`staff/sales`, `staff/engineering`), and ACL entries (access-control spec) already accept users,
   groups and folders as **principals**: "principal" is the access-control word for *the thing an entry
   is granted to*. Admitting "everyone in `staff/engineering`" to the wiki today means creating a group
   `engineering-all`, adding every engineer to it, and remembering to add the next hire and to remove
   people who move to sales. The folder already says who is in engineering; the group duplicates it and
   drifts.

**Owner decision (fixed for this change):** an OIDC client is *always* restricted to the principals
explicitly listed on it. The open/restricted flag goes away. A principal on a client may be:

- a **user**, admitted directly;
- a **group**, admitting its members, transitively through nested groups, memberships not expired,
  exactly as admitted groups work today;
- a **folder**, admitting every active user that sits in that folder or in any folder below it. This
  is **dynamic**: nothing is copied when the folder is admitted. If alice is moved from `staff/sales`
  into `staff/engineering`, she is admitted to a client listing `staff/engineering` from that moment on;
  if she is moved out again, she is not, and her refresh tokens for that client stop working.

## What Changes

- **New table `client_principals`** replaces `client_groups`: one row per (client, principal) with the
  principal's kind (`user`, `group`, `folder`). Migration `00009_client_principals.sql`, added for
  `sqlite`, `postgres` and `mysql` alike, creates it, moves the data and drops `client_groups` and the
  column `clients.restricted`.
- **Nothing changes for anybody at the moment of the upgrade.** Every currently open client (other than
  the built-in `idp-admin` row) gets one principal: the **root folder** `/` (id
  `00000000-0000-0000-0000-000000000001`), which by the folder rule admits every active user, now and in
  future, which is exactly what "open" meant. Every existing admitted group of every client, restricted or
  open, becomes a group principal, so admission and the `groups` claim stay what they were.
- **The client gate** (`oidc.Admitted`) admits an active user when the client lists the user itself, one
  of the user's groups (direct or transitive, unexpired), or a folder on the path from the root down to
  the user's folder. A client with an empty list admits nobody. It reads the directory as it stands at
  the moment of the check, so moves, membership changes and list changes count at once. The built-in
  `idp-admin` client keeps its own rule: it admits every active user and has no list.
- **The `groups` claim** in mode `client` lists the user's groups that the client lists as principals
  (today: "its admitted groups"), unchanged in effect.
- **Deleting** a user, group or folder removes it from every client's list, in the same transaction,
  audited as a change of each such client's principals (today this happens for groups only).
- **Admin API**: `PUT /api/clients/{id}/groups` (body `{"group_ids": […]}`, replacing the whole list) is
  replaced by one operation per principal, like group members and ACL entries:
  `POST /api/clients/{id}/principals` (body `{"principal_id": "…"}`, kind derived by the server, idempotent
  when already listed) needs `write` on the client and `read` on the principal;
  `DELETE /api/clients/{id}/principals/{principal}` needs `write` on the client only. Two administrators
  editing the same list can no longer overwrite each other's change. Creating a client does not accept
  principals; a new client admits nobody until some are added. A client's JSON loses `restricted` and `admitted_groups` and gains
  `principals`: references `{id, kind, name, path?}`, where `path` (readable principals only) is the list of
  readable folders above, as `{id, name}`, the reference shape `admin-ux` uses everywhere. Create and patch bodies carrying `restricted` are refused with
  400 like any unknown field.
- **Audit**: each add or remove is recorded as one `client.principals` event (today `client.groups`), the
  detail naming the added or removed principal with id, kind and name.
- **Admin app**: the existing client editor is adapted minimally so it keeps working until the
  `admin-ux` redesign replaces it: the "Only members of the admitted groups may sign in" checkbox goes,
  "Admitted groups" becomes "Who may sign in" listing users, groups and folders, and its picker accepts
  all three kinds (folders also from the tree).
- **`development/dev rp`** (the development relying party in `backend/cmd/rp`) registers `dev-rp` with the
  root folder as principal when it creates it, so it stays usable by every dev user.
- **Breaking for API callers**: the old endpoint and the `restricted` field are gone. The only known
  caller is the admin app shipped in the same binary.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: "Client gate" (principals instead of open/restricted and admitted groups; idp-admin's own rule;
  checks on the current directory), "Claims by scope" (`groups` limited to the client's group principals).
- `directory`: "Clients" (a list of principals instead of the flag and admitted groups), "Delete" (users,
  groups and folders leave every client's list).
- `profile`: "My applications" (scenarios restated with principals instead of open/restricted).
- `admin-api`: "Visibility", "Operation permissions", "Browsing", "Client administration" (the principals
  endpoint and representation).
- `admin-ui`: "Client editor" (principals of three kinds instead of admitted groups).

## Impact

- **Migrations**: `backend/migrations/{sqlite,postgres,mysql}/00009_client_principals.sql`.
- **Backend**: `internal/directory` (`clients.go`: `ClientGroup` → `ClientPrincipal`, `AddClientPrincipal`, `RemoveClientPrincipal`,
  `ClientPrincipals`, unadmit on delete in `users.go`, `groups.go`, `folders.go`; `Restricted` removed from
  `Client`, `ClientInput`, `ClientPatch`), `internal/oidc` (`gate.go`: `Admitted`, `Applications`;
  `claims.go`: `groupsClaim`), `internal/web` (`admin.go` client JSON, `admin_creds.go` endpoint,
  `admin_objects.go` wire struct), `cmd/rp`.
- **Frontend**: `frontend/projects/admin/src/app/{admin-api.ts,client-editor.ts,fields.ts}`.
- **Docs**: `docs/development.md` (dev-rp "open to every active user"), `deployment/README.md` ("admitted
  groups").
- **Upgrade**: automatic at start (goose). An older binary refuses the migrated database (the existing
  newer-schema check), so a rollback means restoring the backup, as for every migration.
- **Ordering**: this change lands before `admin-ux`, which redesigns the client editor on top of the
  `principals` field and endpoints defined here. `admin-ux`'s deltas to admin-api "Visibility" and
  "Operation permissions" and admin-ui "Client editor" are rebased by its author onto this change's
  archived text (design Decision 10).
- **Groups claim coupling**: a group listed only for the `groups` claim now also admits its members
  (design Decision 6, accepted trade-off).
