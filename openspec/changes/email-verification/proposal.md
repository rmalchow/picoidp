## Why

The owner decided on 2026-12-05, after the security review in `findings/security.html`, that every
user's email address carries a **verified** flag, that the flag gates sign-in and the self-service
password reset, and that the ID token's `email_verified` claim reports it honestly. This is the
follow-up that the archived change `email-admin-only` announced as the actual fix for finding **S1**.

S1, in one paragraph. Two pieces of PicoIDP combine into an account takeover:

- The **self-service password reset**: anyone may type a username or an address into
  `/password/forgot` (authentication spec, "Password reset"), and the idp mails a link to
  `/password/reset` to the address stored for that user *now*. Whoever reads that mailbox sets a new
  password.
- The **email is an ordinary attribute**. Since `email-admin-only` only the admin API changes it
  (`PATCH /api/objects/{id}`), and that needs `write` on the user — `write` being the ACL permission
  (an **ACL entry** is a row granting a principal — a user, a group or a folder — one permission on an
  object) that covers a user's attributes. Sending a reset and removing second factors are a separate
  permission, `credentials`.

So dora, a helpdesk delegate given `write` on `staff` "to fix typos in names", can set alice's address
to `dora@evil.example`, type `alice` into `/password/forgot` on the public sign-in page, and take the
account. `write` was meant to be weaker than `credentials`; S1 makes it as strong.

A second, smaller finding sits in the same spot: **S3**, "`email_verified: true` is asserted for
addresses nobody verified". `backend/internal/oidc/claims.go` writes the constant `true`; applications
that link accounts by email (a wiki that merges "the account of `alice@example.org`" with an existing
local one) trust it. `deployment/README.md` and `docs/admin/security.md` record it as an accepted risk.

**Verified** here means one specific thing: someone proved they can read mail at the address now
stored for the user — by using a link or code that was sent there. It says nothing about who owns the
address; it says the address works and reached a person at least once since it was last set.

## What Changes

- **Data**: a new column `users.email_verified` (boolean, not null, default false), added by goose
  migration `00018_email_verification.sql` in all three dialects. Existing users start unverified. A
  new table `email_verifications` holds the one pending code-and-link pair per user (code and token
  only as hashes, 30 minutes).
- **When it turns true** (and an audit event `user.email.verified` with `via` is recorded in the same
  transaction):
  - `signup`: an account created from a sign-up link — the link was mailed to the address, so the
    new user is verified from the start;
  - `reset`: a password set through a `/password/reset` link — whichever way it was sent (public
    forgot, administrator's reset, the bootstrap's set-password mail), it reached the address;
  - `code` / `link`: the new email verification step below.
- **When it turns false**: whenever the address changes (today only an administrator can change it).
  The same change voids a pending verification, as it already voids a pending reset link.
- **Sign-in gate**: a user whose address is not verified finishes every sign-in method (password,
  password plus second factor, passkey alone) without a session; instead the browser gets an encrypted
  pending cookie `__Host-idp_verify` (30 minutes, no server-side session) and lands on the new page
  `/login/email`: "We sent a message to `b***@example.org`." It accepts the six-digit code from that
  message, or the user follows the message's link; either verifies the address. The code completes the
  sign-in; the link completes it when opened in the same browser, and otherwise says "address verified,
  sign in". Resend at most once a minute; code guesses throttled like second-factor codes; wrong code
  401. No JavaScript.
- **Self-service reset only to verified addresses**: `/password/forgot` sends nothing for an
  unverified address and answers exactly as for any other request. Administrator-initiated resets and
  the bootstrap mail are sent regardless; the administrator's reset keeps requiring `credentials`
  (already so in code and spec; now stated with a scenario that `write` alone is refused).
- **OIDC**: `email_verified` in ID tokens and userinfo is the column, not `true`.
- **Admin API / admin app**: user objects carry `email_verified`, read-only (a patch naming it is a
  400). The admin app shows an "Unverified" pill beside the user's name and email on the user page, and
  in the Users list and a group's Members list beside the factor pills. **No** control to mark an
  address verified.
- **Profile app**: shows "Verified" or "Not verified" beside the address, read-only.
- **Mail**: a new embedded plain-text template `verify-email.txt`.
- **Docs**: the accepted-risk notes about `email_verified: true` go; sign-in, reset, mail, audit and
  admin-app pages describe the new step.

**BREAKING** for existing installations: after the upgrade every existing user is unverified. Their
next sign-in asks them to confirm their address once, and until they have, `/password/forgot` sends
them nothing — a user who forgot their password before confirming needs an administrator's reset
(which also verifies). Applications now see `email_verified: false` for those users until then.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: "Sign-in", "Second-factor step", "Passkey sign-in" (completing a sign-in passes
  the gate); "Password reset" (verified-only self-service, reset verifies); "Sign-in throttle" (email
  code count); "Cross-site request forgery" (new forms); new "Email verification step", "Email
  verification message", "Email verification link", "Email verification audited".
- `directory`: "Users" — the verified flag, unverified on creation by an administrator or the
  bootstrap and on every email change.
- `signup`: "Account creation" — created verified, audited.
- `oidc`: "Claims by scope" — `email_verified` from the flag.
- `admin-api`: "Browsing", "Memberships over the API" (flag returned), "Directory writes" (not
  settable), "User credentials over the API" (`credentials` required, sent regardless of the flag).
- `admin-ui`: "Attribute display", "Object lists", "Members and memberships" — the Unverified mark.
- `profile`: "Own profile" (flag returned), "Email in the profile app" (flag shown).

## Impact

- Migrations: `backend/migrations/{sqlite,postgres,mysql}/00018_email_verification.sql`.
- `backend/internal/directory/model.go` (`User.EmailVerified`), `users.go` (`UpdateUser` clears it,
  `CreateUser` and `SignUpUser`), `bootstrap.go` untouched (creates through `CreateUser`).
- `backend/internal/auth/`: new `verify.go` (pending verification, code and link, resend), `service.go`
  (`Login` and `completeLogin` callers pass through the gate; `New` extends the `EmailChanged` hook),
  `pending.go` (`SecondFactor`), `passkeys.go` (`PasskeyLogin` takes the return target),
  `resets.go` (`RequestReset` checks the flag; `ResetPassword` verifies), `signup.go`, `purge.go`,
  `model.go` (`emailVerification`), throttle key `mfa:email:<user>`.
- `backend/internal/web/`: `pages.go`, `mfa.go`, new `verify.go` and templates `email.html`,
  `email-verify.html`; `web.go` (routes, cookie helpers, page list); `admin.go` (`objectsJSON`,
  `refsJSON`); `me.go` (`profileOf`).
- `backend/internal/oidc/claims.go`.
- `backend/internal/mail/` (template constant, `templates/verify-email.txt`).
- `frontend/projects/admin/src/app/`: `admin-api.ts`, `rules.ts`, `object-pane.ts`, `user-attrs.ts`,
  `object-list.ts`, `relations.ts` and specs; `frontend/projects/profile/src/app/profile.ts` and spec.
- Docs: `deployment/README.md`, `docs/admin/security.md`, `docs/admin/mail.md`,
  `docs/users/signing-in.md`, `caveats-and-faq.md`, `example-setups.md`, `applications.md`,
  `audit-log.md`, `admin-app.md`, `self-sign-up.md`.
- One new table, one new column, four new routes (`GET`/`POST /login/email`,
  `GET`/`POST /login/email/verify`), one new cookie, one new mail template. No new setting, permission
  or dependency.
