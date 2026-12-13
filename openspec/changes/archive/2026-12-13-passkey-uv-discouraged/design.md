# Design: passkey-uv-discouraged

## Decision 1: `discouraged` where the answer's user verification makes no difference

At the second-factor step (`/login/mfa`, after the password) a passkey answer counts as the second
factor with or without user verification, unless the return target's effective requirement asks it
(`directory.Requirement.UV`: a client's `require_user_verification`, the admin app's
`admin_require_user_verification`, or the server's `second_factor_user_verification`). So where it
makes no difference, the idp now says so: `discouraged`.

Worked example, the owner's YubiKey with a PIN, Firefox:

| Return target | Before | After |
|---|---|---|
| `/profile/`, no UV asked | `preferred`: Firefox asks the PIN, then touch | `discouraged`: touch only |
| GitLab with "Require user verification" | `preferred`: PIN, then touch | unchanged |
| step-up for GitLab | `required` | unchanged |

What the session then holds: `password passkey` instead of `password passkey passkey_uv`. A later
visit to a target that asks user verification with that session goes through the step-up, which
asks `required`, as it already does for a session from a PIN-less key. That is the one cost:
someone who signs in to My profile and then opens a UV-requiring application is asked the PIN
there, once, instead of having given it up front. Accepted: the PIN is asked where it counts.

## Decision 2: `preferred`, not `required`, where the target asks it

Where the target asks user verification, the step keeps `preferred` (sign-in-requirement design.md
Decision 7): a security key without a PIN can then still answer by touch, the answer is accepted
without `passkey_uv`, and the sign-in leads to the enrolment step, which offers something that
counts. With `required`, that key could not answer at all, and the person would be left with
"no passkey answered". Rejected for that reason.

## Rejected

- **A setting.** Every passkey user benefits; nobody gains from being asked a PIN that does not
  count. Prefer simple over configurable.
- **`discouraged` everywhere, including where the target asks it.** The answer would then never
  carry user verification there, and every such sign-in would go through enrolment or a step-up.
- **Remembering whether a key has a PIN and asking accordingly.** The stored "ever answered with
  user verification" flag is shown only, never judged (Passkeys requirement), and the browser,
  not the idp, decides how to ask.
