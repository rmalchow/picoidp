---
title: "Example setups"
description: "Five complete directory layouts for common situations, each with its access entries, application settings, upsides and downsides."
order: 11
---

Each setup below lists the folder tree, the access entries, how the applications admit people, the
relevant settings, and an honest list of upsides and downsides. They build on the
[concepts](/docs/users/concepts/) and [permissions](/docs/users/permissions/); mix them as needed.

Notation for access entries: `principal · permission · target`, with "and below" for a recursive entry.

## 1. Small team: everyone in one folder

Twelve people, three applications, one or two people who look after it all.

![Folder tree of setup 1: the root folder holds the group admins (members ruben and lena), the clients wiki, grafana and nextcloud, and the folder team with 12 users (ruben, lena, alice, bob, …)](./example-setups-small-team.svg)

**Access entries**

| Entry | Purpose |
|---|---|
| `admins · admin · /` and below | created at first start; the two administrators manage everything |

Nobody else needs any entry: everyone else only signs in.

**Applications**

| Client | Who may sign in |
|---|---|
| wiki, grafana, nextcloud | folder `team` |

**Settings**: default policy "Require MFA: on", not overridable. Sign-up off.

**Upsides**

- Minimal to run: a new colleague is one user created in `team`, and they can sign in everywhere.
- Leaving is one action: disable the user, and every application and session is cut off at once.
- MFA everywhere with one switch, and the admin app is covered by the same switch.

**Downsides**

- No differentiation: everyone can use every application. As soon as one application is for some
  people only, you need a group (move to setup 2's pattern for that application).
- With MFA required from day one, every new user must set up an authenticator app or passkey before
  their first application works. My profile is exempt, so they can, but tell them.
- Two people hold `admin` over everything. That is fine at this size; it does not scale to "the
  team lead of X manages X".

## 2. Company with departments and delegated administrators

The layout of the development data: departments as folders under `staff`, each with an
"everyone in X" group; department administrators manage their own people; a helpdesk resets
passwords for all staff; HR handles joiners and leavers.

![Folder tree of setup 2: the root folder holds the group admins, the clients wiki and crm, and the folder staff with the groups oncall and wiki-editors and the folders engineering (users, groups engineering and eng-admins), sales (users, group sales), support (users, group support), hr (users uma and victor, group hr) and finance (users walter and xena, group finance)](./example-setups-departments.svg)

**Access entries**

| Entry | Purpose |
|---|---|
| `admins · admin · /` and below | full administrators |
| `eng-admins · write · staff/engineering` and below | engineering admins edit their people (disable, expiry, names) |
| `eng-admins · credentials · staff/engineering` and below | … and help them with passwords and lost phones |
| `support · credentials · staff` and below | helpdesk: password resets and removing second factors for all staff |
| `uma · write · staff` and below | HR: edit, disable and set expiry for all staff |
| `ivan · members · engineering` and `ivan · members · eng-admins` | a team lead manages two groups' membership |
| `engineering · read · staff/engineering` and below (likewise per department) | everyone can look up their colleagues in the admin app |
| `walter · read · /` and below | an auditor sees everything, changes nothing |

**Applications**

| Client | Who may sign in | Groups claim |
|---|---|---|
| wiki | folder `staff`, group `wiki-editors` | sent (name); the wiki sees `wiki-editors` for editors |
| crm | groups `sales`, `finance` | sent (name); the CRM maps `sales` and `finance` to roles |

**Upsides**

- Delegation follows the org chart: `eng-admins` sees only engineering, the helpdesk can unblock
  anyone in `staff` but cannot change their attributes or grant themselves more.
- New hires inherit everything by being created in the right folder: the department's read access,
  the wiki (through `staff`), and the helpdesk's reach.
- Group claims let applications assign roles without an application-side user list.
- Moving someone between departments is one move; their access follows within seconds.

**Downsides**

- **Creating users** still needs `create`, which nobody but `admins` holds here. If department admins
  should hire, give `eng-admins` `create` on `staff/engineering` and below; to let them move people
  between departments, they need `admin` on the user and `create` on the destination, which quickly
  becomes "admin on all of staff".
- The "everyone in X" groups (`engineering`, `sales`, …) are maintained by hand, separately from the
  folders. A user in `staff/sales` who is not in the group `sales` is not in the CRM. Where you can,
  admit the **folder** instead (`crm` admits `staff/sales`), and keep groups for cross-cutting sets.
  But note that only groups appear in the groups claim.
- `uma · write · staff` lets HR change any staff member's email address, which is also where password
  reset links go. That is a lot of trust; it is inherent in `write`.
- Group `wiki-editors` sits in `staff`. Its members count as the folder `staff` for access entries.
  Nothing here grants to the folder `staff`, but the day someone does, contractors in `wiki-editors`
  receive it too (see setup 3).

## 3. Contractors with expiring access

External people who need one or two applications for a limited time, without seeing internal data.

![Folder tree of setup 3: the root folder holds the client wiki, the folder staff as in setup 2 (its group wiki-editors has zoe as a member until 2027-02-28), and the folder contractors with the users yusuf (expires 2027-03-31), zoe (expires 2027-06-30) and quentin (no expiry)](./example-setups-contractors.svg)

There are two independent clocks, and both are useful:

| Clock | Set on | Effect at the end of that day (your browser's time zone) |
|---|---|---|
| **User expiry** | the user's Attributes, "Expires" | the account stops working everywhere: sessions and application sign-ins end, sign-in is refused |
| **Membership expiry** | the membership, when adding to a group | the user drops out of that group only, and with it out of what the group gives |

`zoe` is in `wiki-editors` until 2027-02-28 for the wiki migration, and her account ends 2027-06-30.
From 2027-03-01 she can no longer sign in to the wiki (unless something else admits her), but her
account still works for whatever else she is admitted to.

**Access entries**: none for the contractors themselves. Optionally
`contractors-admins · admin · contractors` and below for whoever manages the contractor relationships.

**Applications**: grant contractors access through groups with expiring memberships, not through
folders. `wiki` admits folder `staff` and group `wiki-editors`; it does **not** admit `contractors`.

**Upsides**

- Nothing to remember on the end date: access ends by itself, and the membership is cleaned up and
  recorded ("Membership expired", actor: the system).
- Renewing is adding the same user to the same group again with a new date.
- An expired user keeps their history; re-activating is clearing or extending the expiry (the user
  then signs in again; old sessions stay ended).
- Contractors do not sit under `staff`, so nothing granted to or admitting the folder `staff` reaches
  them directly.

**Downsides**

- **The folder trap:** a contractor in a group that sits under `staff` counts as the folder `staff` for
  access entries (not for application admission). If you ever grant to the folder `staff`, members of
  `staff/wiki-editors` such as zoe receive it. Keep groups that contain outsiders in a folder you never
  use as a principal, for example a `/shared-groups` folder.
- Expiry is a date, ending at 23:59:59 in the time zone of the administrator's browser. For a
  contractor in another time zone it ends at a different local time than "end of day".
- An expired user still occupies their username and email; that is usually what you want.
- Long-lived application sign-ins (`offline_access`) end with the account's expiry, but not with a
  membership's expiry until the application next refreshes, which with the default 5-minute access
  token is soon.

## 4. Public-facing application with self sign-up and approval

A customer portal where anyone may register, but an employee approves each account; staff use the
same idp for internal applications that customers must never reach.

![Folder tree of setup 4: the root folder holds the group admins, the confidential client portal (launch URL https://portal.acmealias.org/), the internal clients wiki and crm, the folder staff, and the folder customers with the folder pending, the sign-up folder for portal; approved customers can stay in pending or be moved to customers/active](./example-setups-customers.svg)

**Access entries**

| Entry | Purpose |
|---|---|
| `portal-team · write · customers` and below | the portal team approves, disables and edits customers, and is emailed about new sign-ups |
| `portal-team · credentials · customers` and below | … and helps customers with passwords |
| `portal-team · write · portal` | the portal team edits the portal client: its settings, theme and Sign-in tab |
| `portal-team · create · customers/pending` (not recursive) | lets the portal team pick this folder as sign-up folder on `portal`'s Sign-in tab |

`portal-team` is a group sitting in `staff`.

**Applications and policy**

| Client | Who may sign in | Sign-in tab |
|---|---|---|
| portal | folder `customers`, group `portal-team` | Allow sign-up **on**, Require approval **on**, Sign-up folder `customers/pending` |
| wiki, crm | `staff`, groups as in setup 2 | — |

The default policy lets clients override Allow sign-up, Require approval and Sign-up folder, and has
Allow sign-up **off**. So only someone arriving from the portal sees "Create one"; the sign-in page
for the wiki and My profile does not.

Give the portal its own theme so customers see the portal's brand.

**Upsides**

- Customers serve themselves; the portal team only approves.
- Customers sit outside `staff`, so no internal application and no entry for `staff` reaches them.
- The emailed link plus password confirmation means only someone who controls the mailbox and knows
  the password can create the account, and nothing is stored before that.
- Approvers are notified by email automatically (at most once an hour each).

**Downsides**

- **Everything admitting the root folder admits customers.** Audit your clients' lists: one client
  that lists `/` exposes it to every self-registered user. The same goes for access entries granted
  to the root folder.
- Approval is by hand, one user at a time. There is no bulk approve and no automatic approval by email
  domain.
- Rejecting deletes the account, which frees the email for another try. Disable instead to keep a
  persistent "no".
- Without approval (Require approval off), anyone with a working email address gets in at once.
  Combine that only with an application that is fine with that.
- Customers' email addresses are verified by the sign-up link, so they arrive with `email_verified:
  true`. Users an administrator typed in are `false` until their first sign-in or password reset
  confirms the address; a portal that requires a verified address refuses them until then.

## 5. Internal application requiring passkeys

A finance or production-access tool where a stolen password, or even a phished authenticator code,
must not be enough.

![Folder tree of setup 5: the root folder holds the client finance-tool and the folder staff, with the folder finance holding the users walter and xena and the group finance](./example-setups-finance-tool.svg)

**Applications and policy**

| Client | Who may sign in | Sign-in tab |
|---|---|---|
| finance-tool | group `finance` | Require passkey **on** (own value) |

Default policy: Require MFA on, clients may override Require passkey. Optionally shorten
finance-tool's **access token** and **online session** lifetimes, and do not give it `refresh_token`,
so that every access goes back to the idp.

**Before switching it on**: make sure walter and xena have registered passkeys in My profile ›
Security. Open the group `finance`: each member shows "TOTP" and "Passkey" (or "Passkey ×2"), so a
member without a "Passkey" mark is the one to talk to. The mark means a passkey is registered; where
the passkey table does not accept its kind (say, a key without PIN set to "Not accepted"), it may
still not count, so ask anyone in doubt to try a sign-in.

**Upsides**

- Passkeys cannot be phished: they only answer the real idp's address.
- Existing sign-ins to finance-tool made with password and app code are refused at the next refresh
  once the policy is on; nobody keeps a weaker sign-in.
- Other applications keep their own, lighter rules; users only meet the passkey requirement where it
  matters.
- "Lost your passkey?" leads to My profile with other factors, so a user can register a new passkey
  without an administrator, as long as they still have their authenticator app or recovery codes.

**Downsides**

- A user without a passkey is stopped with a page linking to My profile. Plan the rollout.
- If someone loses all their passkeys and has no other factor, an administrator with `credentials`
  must remove their second factors; they then register a new passkey.
- Which passkeys count is the passkey table of the policy. With the built-ins, a key **without** a
  PIN works as a second step after the password, which satisfies "Require passkey", but not for
  passwordless sign-in. If finance-tool should accept only security keys, make the passkey kinds
  overridable on the default and set both synced kinds to "Not accepted" on finance-tool.
- Requiring a passkey on the **default** would also apply to the admin app at once; keep it per client
  unless that is what you want.

## Choosing between folders and groups

| Use a **folder** when… | Use a **group** when… |
|---|---|
| the set of people is "everyone who belongs here" (a department, customers) | the set cuts across folders (on-call, wiki editors, a project) |
| you want delegation: "the admins of X manage X" | you want the application to receive the set in the groups claim |
| membership should follow the person's location automatically | membership should expire (contractors, rotations) |
| | the people sit in folders you do not control |

A user sits in exactly one folder but can be in any number of groups.
