## Context

Drafted in the picogit project, the first client that needs it, by reading picoidp's code at the state of
2026-12-29 (read only), and taken over by picoidp, which implements it here. File and line references are to
the state before this change; they are checked against the code as implemented.

Terms used below, in picoidp's own meaning:

- **Session**: a row in `sessions`, one per application and browser. ana's browser holds one for My
  profile, one for picogit, and so on. It ends by sign-out, after 8 idle hours, or at its maximum age.
- **Grant** (shown to people as a "sign-in"): a row in `grants`, one sign-in of one person to one client.
  It holds the hash of the current refresh token, and `session_id`, the session it was made in.
- **Offline grant**: a grant whose scope contains `offline_access` (`grant.offline()`,
  `backend/internal/oidc/oidc.go:156`). An *online* grant is checked against its session at every use
  (`grantAlive`, `grants.go:91`); an offline one is not, so it survives the session ending by idleness or
  age. It does **not** survive an explicit end of the session: `EndSession` deletes both kinds.
- **Device grant**: a grant made by `approveDevice` (`device.go:457`) when a person allows a device
  authorization. Its `session_id` is the browser's session for that client in which the person pressed
  Allow (`judgeDevice`, `device.go:349`).

## Decision 1: an explicit end of a session keeps the device grants made in it that are offline

`EndSession` (`grants.go:123`) is, by its own comment, "every explicit end of a session". Its callers:

| Caller | What the person did |
|---|---|
| `web/web.go:453` `signOut`, from `web/pages.go:434` | signed out on picoidp's sign-out page |
| `web/oidc.go:278`, `:326` | RP-initiated logout (`/oauth2/logout`), for one client or for every session of the browser |
| `web/me.go:483` | ended one entry of "Sign-ins" in My profile |
| `web/resume.go:249` `forgetBrowser` (from `resume.go:233`, `me.go:535`) | forgot the remembered browser |
| `oidc/admin.go:174` `AdminSignOut` | signed out of the admin app |

After the change the delete in `EndSession` leaves out grants that are both `device` and offline. The
session row is deleted as before. All five callers get the new behaviour through the one function; none is
treated separately, so that "every explicit end of a session" stays one rule.

Worked example, ana with one browser and one laptop:

| Row in `grants` | made by | scope | ana signs out of picogit in the browser |
|---|---|---|---|
| picogit console | code flow | `openid profile groups` | deleted (unchanged) |
| picogit, git on the laptop | device flow | `openid profile groups offline_access` | **kept** (was deleted) |
| a TV app | device flow | `openid` | deleted (unchanged: online, it could not be used without the session anyway) |
| wiki, "stay signed in" | code flow | `openid offline_access` | not of this session; and if it were: deleted (unchanged) |

Nothing else reads the session of an offline grant: `grantAlive` skips `SessionValid` for it
(`grants.go:91`), `grantExists` likewise (`grants.go:68`); it finds its candidates by `session_id`, which
needs the column's value, not the session's row. The `sid` claim of later tokens keeps naming the ended
session; that is already so today for an offline grant whose session ended by idleness.

## Decision 2: what still ends such a grant, checked one by one

This is the check that matters: a path that reaches the grant **only through the session** would be lost.

| What happens | Where it ends the grant | Through the session? |
|---|---|---|
| the person is disabled, expires, or is otherwise inactive | `dir.UserInactive` hook, `oidc/oidc.go:84`: deletes every grant by `user_id`, in the change's transaction (called at `directory/users.go:305`). And at use: `grantAlive` → `Admitted`, `grants.go:87`, then `revoke`, `token.go:262` | no |
| the person is deleted | foreign key `grants_user_id_fk ... ON DELETE CASCADE` (`migrations/*/00014_baseline.sql`) | no |
| the client is deleted | foreign key `grants_client_id_fk ... ON DELETE CASCADE` | no |
| new password, password deleted, password reset (`writePassword`, `auth/signin.go:405`) | `endOthers` (`signin.go:435`) → `credentialChanged` → hook `oidc/oidc.go:92`: collects the person's grants by `user_id` and deletes every offline one | no |
| a factor added (`auth/enrol.go:493`), removed (`auth/recovery.go:152`), recovery codes issued anew (`recovery.go:88`), an administrator deletes the password or factors (`auth/admin.go:57`, `:112`, `:236`) | the same `endOthers` → hook | no |
| the person loses admission to the client (leaves the group, the client's list changes) | at the next refresh: `Admitted` in `grantAlive`, `grants.go:87`; the grant is deleted, `token.go:262` | no |
| the person withdraws consent in My profile | `RevokeConsent`, `oidc/consent.go:178`: deletes every grant by `user_id` and `client_id`. A refresh without covering consent is refused and the grant kept, `token.go:270` | no |
| the sign-in setting is no longer met by the factors the grant was made with | refresh refused, grant kept, `token.go:265`; passkey-alone switched off deletes such grants, `oidc/oidc.go:88` | no |
| an old refresh token is presented | `reused()`, `token.go:238` and `:281`: the grant is deleted | no |
| the client revokes (`/oauth2/revoke`) | `Revoke`, `token.go:398` | no |
| unused too long; too old | `expires_at`, checked at `token.go:231`, set by `refreshExpiry`, `grants.go:104`; rows removed by the purge, `oidc/keys.go:134` | no (see Decision 4 for the new lengths) |
| **the person ends exactly this sign-in** | today **only** `DELETE /api/me/sessions/{id}` → `EndSession` (`web/me.go:483`), which needs the session to exist; or withdrawing consent, which ends all of the person's sign-ins at that client and exists only for clients that ask consent (`consent.go:171`) | **yes: lost, replaced by Decision 3** |
| **an administrator ends exactly this sign-in** | **does not exist today.** No admin route lists or ends a person's sessions or grants; an administrator disables the person or removes a password or factor, which ends everything | not applicable; see Open points |
| **"Sign out everywhere"** | **picoidp has no such function.** The nearest things: `/oauth2/logout` without a client names *every session of this browser* (through `EndSession`), and a password change ends the person's other sessions and all offline grants (not through the session) | see below |

So exactly one way of ending is lost: the person's own, per sign-in. Everything a security event triggers
(disabled, deleted, password, factors, admission, consent, reuse) deletes by person or by grant and is
untouched.

**Sign out everywhere, answered explicitly.** Signing out of every session of a browser no longer ends
device sign-ins; that is the purpose of the change. What does end all of them at once: changing the
password (already the advice after a lost device), an administrator disabling the person, and, for a client
that asks consent, withdrawing the consent. No new "end all" button is proposed; the list of Decision 3
has an End for each.

## Decision 3: My profile lists device sign-ins and ends one

Once the session is gone, "Sign-ins" (`GET /api/me/sessions`, the list of sessions) shows nothing for the
laptop's git. Without a list the person could neither see nor end it. So:

- `GET /api/me/device-sign-ins`: the caller's grants that are `device`, offline, exchanged
  (`refresh_hash` set) and not expired: client id and name, `created_at` as "allowed", `updated_at` as
  "last used", `max_expires_at` as "valid until".
- `DELETE /api/me/device-sign-ins/{ref}`: deletes that grant when it is the caller's; anything else
  changes nothing and answers the same, as `endSession` does for sessions.
- The Security section shows them under "Device sign-ins" below "Sign-ins": "picogit · allowed 12 Jan ·
  last used 2 hours ago · valid until 12 Jan 2028 · End". No list and no heading when there is none.

**The id in the list is the grant's reference, not its id.** A grant's id "is never exposed outside the
refresh token" (`oidc.go:142`), because it is the first 16 bytes of that token. `grantRef` (`grants.go:44`)
already gives a keyed hash of it for access tokens; the list uses the same value, and the delete finds the
row among the caller's device grants by comparing references, as `grantExists` does.

**"Last used" needs no new write.** The first exchange and every refresh already update the row and set
`updated_at` (`token.go:190`, `:277`). It moves only when a client asks; nothing is written by a timer.
With picogit, which refreshes at most once an hour while git is in use, it is at most an hour behind the
real last use. The address of the last refresh is *not* recorded: for a confidential client such as
picogit it would be the server's address, the same for everybody.

*Not shown:* the machine's name. picoidp does not know it; picogit does and shows it in its own list. A
person with two laptops sees two rows "picogit" that differ by date. Accepted for now; a `device_name`
parameter on the device authorization request would be a separate change.

## Decision 4: such a grant lives 12 months and ends after 90 days without use; both are settings

Today (`oidc.go:29`): online 8 hours; offline 30 days after the last use (`offlineIdleTTL`), 90 days after
the first exchange at most (`offlineMaxTTL`). `refreshExpiry` (`grants.go:104`) computes both.

For a grant that is `device` and offline (the owner's decisions): **90 days after the last use, 365 days
after the first exchange at most.** The owner's reason for the longer life: the client checks about hourly
while in use, so "any user changes along the way are reflected almost immediately anyways".

**What 90 days mean for a process that runs once a quarter:** the longest quarter has 92 days, so such a
process can just lose its sign-in and has to be allowed again. The owner decided the 90 days knowing this
example; a deployment with such a process raises the setting.

**Two settings** (the owner: "token_max and token_idle should become configuration options defaulting to
the values discussed"). picoidp has two places for settings: the environment for what an operator fixes for
the deployment, and the `settings` table behind the admin app for what an administrator changes at run
time (appearance, sign-in policy). The nearest relatives of these two values, the lifetime of a browser
session, are in the environment (`IDP_SESSION_IDLE_TIMEOUT`, `IDP_SESSION_MAX_AGE`, `config.go:245` to
`:252`), so they go there:

| Setting | Default | Meaning |
|---|---|---|
| `IDP_DEVICE_TOKEN_IDLE` | `2160h` (90 days) | a device sign-in with `offline_access` ends this long after its last use |
| `IDP_DEVICE_TOKEN_MAX` | `8760h` (365 days) | and this long after the first exchange at the latest |

- **The names** follow the owner's words and are the same words picogit uses for its own limits
  (`PICOGIT_GIT_SIGNIN_TOKEN_MAX`, `PICOGIT_GIT_SIGNIN_TOKEN_IDLE`), so that an operator of both reads them
  alike. picoidp's session pair is named differently (`_MAX_AGE`, `_IDLE_TIMEOUT`); whoever builds this may
  prefer the house style, and should then tell picogit.
- **An application's own limits are separate; the lower one counts** (the owner). picogit ends its git
  sign-ins by limits of its own and revokes the grant here when it does; picoidp does nothing for that.
- **Least and largest:** each at least `1h` and at most `43800h` (five years), so that a slip of the hand
  is refused at start and not lived with. An idle value above the maximum is refused at start, as
  `config.go:252` refuses it for sessions.
- **A changed value applies to the sign-ins that exist**, counted from the stored times: a device grant is
  judged at use by `updated_at` + idle and `code_used_at` + maximum, not only by the `expires_at` that was
  written under the old value. So a shortened value works at the next request, which is the case that
  matters after an incident. A lengthened value reaches an existing sign-in at its next use, if that comes
  within the old time. "Valid until" in the lists is computed the same way.
- **The limits of browser applications stay constants** (30 and 90 days). The owner said it of device
  sign-ins, and the archived change `client-lifetimes` (2026-12-13) removed four lifetime fields per client
  because no deployment set them. These two are different in kind: one pair for the whole deployment, and a
  value an operator has a reason to set (the quarterly process).
- *Rejected: in the admin app's settings.* An administrator's click would change how long every device
  sign-in lives; that is an operator's decision, like the session's.

The 12 months count from the first exchange and are not extended by use: every device sign-in is allowed
anew by a person at least once a year.

## Decision 5: a column `grants.device`

`grants.session_id` has **no foreign key**, on purpose ("no FK: the session may end first", baseline
migration; the archived change `grants-end-with-session` rejected a cascade for the same reason). So no
constraint has to change, and no row is deleted by the database when a session goes. Only `EndSession`'s
own delete ties the two.

That delete needs to tell a device grant from a code grant. Today nothing in the row says so reliably (a
device grant happens to have an empty `redirect_uri`, which is an accident, not a statement). New column
`device`, a boolean, not null, default false, added by one `ALTER TABLE grants ADD COLUMN` on each of
PostgreSQL, MySQL/MariaDB and SQLite, written as the baseline migration writes its other booleans on that
dialect. All three add a column with a constant default without rewriting anything else.

`approveDevice` sets it. No index: `EndSession` finds the rows by `session_id` (indexed), the list by
`user_id` (indexed). "Offline" stays what it is, a word in `scope`, judged in Go; `EndSession` therefore
reads the session's grants (`id`, `scope`, `device`) and deletes the others by id, the way the
`CredentialChanged` hook already does (`oidc.go:93` to `:111`). A session has a handful of grants.

**Existing rows are not rewritten.** Device grants that exist at the upgrade have `device = false` and keep
today's rules until they end, at most 90 days later. A back-fill by `redirect_uri = ''` was considered and
left out: it rests on the accident named above, and picogit ends its existing git sign-ins anyway when its
side goes live.

## Decision 6: browser clients with `offline_access` are unchanged

The line is drawn at the device flow, not at `offline_access`, because of *whose* sign-in the grant is. A
code-flow grant belongs to the browser that made it: the wiki's "stay signed in" lives in that browser's
cookie jar, and when ana signs out of the wiki in that browser she means that sign-in. If it survived, a
shared computer would keep a working refresh token after the sign-out. A device grant belongs to another
machine; the browser never holds its tokens, and a sign-out there says nothing about the laptop.

## The risk

A lost or stolen laptop with a git sign-in keeps access for up to a year, until one of these happens: ana
ends it in My profile (Decision 3) or in picogit's token list; an administrator of picogit deletes the
token or deactivates her there; an administrator of picoidp disables her; she changes her password or a
factor. Signing out in a browser, which today ends it by accident when it is the same session, no longer
does, and an administrator of picoidp can end it, or all of ana's device sign-ins (the change
`admin-revokes-sign-ins`). Before the change the limit was 30 unused or 90 days; after it, 90 unused days or
12 months.

## Rejected

- **A longer session.** Making the approving session live as long as the grant keeps the tie and moves the
  problem: every explicit sign-out still ends the laptop's git, and browser sessions of 12 months are a
  much larger risk than the one accepted here.
- **Telling "blocked" from "signed out" in the refresh's answer**, so that the client could keep its own
  token after a sign-out. The grant would still be gone, so the client could never check again; it would
  have to trust its token unchecked, which is what the hourly check was made to end. And an error
  that says why a sign-in ended tells a thief with the refresh token the same.
- **A setting per client** ("device sign-ins end with the session": yes/no). Weighed honestly: it would
  let a careful deployment keep today's behaviour for one client, and it is cheap (a column, a switch in
  the client form). Against it: no client is known that wants the tie; the tie is not a security rule
  anybody chose but a side effect of where the row was hung; the setting would have to be explained in the
  form to every administrator for ever; and a client that wants the tie can have it today by not asking
  for `offline_access`. If a deployment asks, it can be added then without touching this change.
- **Ending them at "sign out of every session of this browser".** It would make the rule depend on how many
  sessions a logout names, and picogit's console signs out through that page.
- **Detaching the grant from the session altogether** (`session_id` empty). `grantExists` finds the grant
  by the token's `sid`, and the factors and `auth_time` of the approval are the session's; keeping the
  value costs nothing.

## Decisions taken by the owner

- **A device sign-in that nobody uses ends after 90 days without use;** 365 days from the first exchange at the
  latest. Both are settings (Decision 4).
- **The lifetimes are configuration options** named `IDP_DEVICE_TOKEN_IDLE` and `IDP_DEVICE_TOKEN_MAX`, with the
  defaults above. Browser clients do not get them (Decision 4).
- **Where both limits apply to one sign-in, the lower counts.** picogit's own limits for its git sign-ins and
  picoidp's two settings are separate: picoidp does not read picogit's settings, and picogit ends its own
  sign-ins by its limits and revokes the grant here (Decision 4).
- **An administrator can see and end a person's sign-ins, and all their device sign-ins at once.** That is the
  change `2026-12-29-admin-revokes-sign-ins`, which uses `grants.device` from this change.

## Open points, decided here

1. **No mail when a device sign-in is ended in My profile.** Ending a session sends none either, and the person
   chose the action themselves. An administrator's end mails the person (the other change).
2. **picoidp has no API keys that belong to a person.** The sign-ins of this change are the only long-lived
   credentials of a person in picoidp; a confidential client's secret belongs to the application.

## Tests

Each named after what it proves; all fail on today's code unless marked.

- Sign-out keeps it: ana allows a device authorization with `offline_access`, exchanges it, signs out of
  that session; the refresh succeeds. The same through `/oauth2/logout` naming every session, through
  `DELETE /api/me/sessions/{id}`, and through forgetting the browser.
- Sign-out still ends the others: in the same session a code-flow grant with `offline_access` and a device
  grant without it; both are gone after the sign-out (passes today; guards the line of Decision 6).
- After the sign-out, each of these still ends the device grant: disabling ana; a new password; removing a
  factor; removing her from the client's group (at the refresh); withdrawing consent; a replayed refresh
  token; `/oauth2/revoke` (these pass today with the session alive; here they run with the session gone).
- Userinfo and introspection accept the grant's access token after the sign-out.
- Lifetimes: a refresh on day 80 succeeds; with no use, the refresh on day 91 is refused; with a refresh
  every 80 days the one on day 366 is refused; a code-flow offline grant still has 30 and 90.
- Settings: an idle value above the maximum, a value below `1h` or above `43800h` stops the start; with
  the idle value shortened to 10 days and a restart, a grant last used 20 days ago is refused.
- The list: shows ana's device grant with "last used" equal to the time of the last refresh; does not show
  bob's, a pending one, an online one or a code-flow one; `DELETE` with bob's reference changes nothing
  and answers the same; after `DELETE` the refresh is refused with `invalid_grant`.
- Migration on the three dialects; an existing device grant keeps `device = false` and ends with its
  session.
