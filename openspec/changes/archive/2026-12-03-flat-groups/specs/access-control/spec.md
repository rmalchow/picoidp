## MODIFIED Requirements

### Requirement: Principals
When the permissions of a user are decided, the user SHALL count as itself, as every group it is a
member of, and as every folder on the path of itself and of each of those groups.
Expired memberships SHALL NOT count. Changes to memberships or to the tree SHALL affect decisions within
5 seconds; changes to ACL entries SHALL affect them at once.

#### Scenario: Folder principal
- **WHEN** the folder `staff` holds a recursive `read` on `apps`, and `alice` sits in `staff/engineering`
- **THEN** `alice` holds `read` on the folder `apps/tools` below `apps`

#### Scenario: Through a group
- **WHEN** the group `admins` holds `admin` on the root recursively, and `alice` is a member of `admins`
- **THEN** `alice` holds `admin` on every object

#### Scenario: Through a group's folder
- **WHEN** the folder `staff` holds a recursive `read` on `apps`, and `zoe`, who sits in `contractors`, is a member of the group `wiki-editors` in `staff`
- **THEN** `zoe` holds `read` on `apps`
