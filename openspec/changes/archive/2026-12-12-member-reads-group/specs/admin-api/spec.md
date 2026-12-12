## MODIFIED Requirements

### Requirement: ACLs over the API
`GET /api/objects/{id}/acl` SHALL list the entries applying to the object, each naming its principal, its
permission, whether it is recursive and the object it targets. `GET /api/principals/{id}/acl` SHALL list
the entries naming a user, group or folder as principal whose target the caller holds `acl` on, by target
path, each naming its target; with `scope=all` it SHALL also list, under the same condition, the entries
naming any group or folder the object stands for — for a user its principals under access-control other
than itself, for a group or folder the folders above it — each naming
that principal as the one it is held through. `POST /api/objects/{id}/acl` SHALL grant and
`DELETE /api/objects/{id}/acl/{entry}` SHALL revoke an entry targeting that object, under the granting
rule. `GET /api/objects/{id}/effective` SHALL return the permissions a user, by default the caller, holds
on the object, the applying entries of that user's principals, whether the user holds `read` there as a
current member of that group, and whether the user holds `read` there without any of those entries or a
membership giving it.

#### Scenario: Inherited entry listed
- **WHEN** the ACL of `alice` is listed while the group `admins` holds a recursive `admin` on the root folder
- **THEN** the list contains that entry, marked as inherited and naming the root folder as its target

#### Scenario: Why carol may
- **WHEN** an administrator asks for carol's permissions on `alice` while carol holds a recursive `credentials` on `staff/engineering`
- **THEN** the answer is `credentials` and `read`, with that one entry

#### Scenario: Why bob may read staff
- **WHEN** an administrator asks for bob's permissions on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** the answer is `read`, with no entry, and says that `read` is held without an entry giving it

#### Scenario: Why alice may read her group
- **WHEN** an administrator asks for alice's permissions on `eng-admins` while alice, holding no entry, is its member
- **THEN** the answer is `read`, with no entry, and says that `read` is held as a member and not from below

#### Scenario: Revoking through the wrong object
- **WHEN** an entry targeting `staff` is deleted through `/api/objects/{alice}/acl/{entry}`
- **THEN** the response is 404 and the entry remains

#### Scenario: Entries of a principal outside the delegation
- **WHEN** carol, holding `acl` recursively on `staff` only, requests `GET /api/principals/{eng-admins}/acl` while `eng-admins` holds `read` on `staff` and `admin` on the root folder
- **THEN** the list contains the entry on `staff`, carrying carol's permissions on `staff`, and not the entry on the root folder

#### Scenario: Held through a group
- **WHEN** an administrator requests `GET /api/principals/{bob}/acl?scope=all` while bob is a direct member of `eng-admins`, which holds `write` and `credentials` recursively on `staff/engineering`, and no entry names bob
- **THEN** the list contains both entries, each held through `eng-admins`, and the same request without `scope` returns an empty list

#### Scenario: Held through a group's folder
- **WHEN** an administrator requests `GET /api/principals/{zoe}/acl?scope=all` while zoe lies in `contractors` and is a member of `wiki-editors` in `staff`, and the folder `staff` holds `read` on the group `oncall`
- **THEN** the list contains that entry, held through `staff`

#### Scenario: Client is no principal
- **WHEN** `GET /api/principals/{wiki}/acl` is requested for the client `wiki`
- **THEN** the response is 404
