---
title: Mail
description: Configure SMTP, know which emails the idp sends and when, keep them deliverable, and understand the caps that limit sign-up abuse.
order: 6
---

## Setting up SMTP

Mail is **required**: `IDP_SMTP_URL` must be set, and several flows have no other channel (the
first administrator's first sign-in, sign-in codes, forgotten passwords, sign-up links). Three forms:

| URL | Transport | Default port |
|---|---|---|
| `smtps://user:password@mail.example.org` | implicit TLS | 465 |
| `smtp://user:password@mail.example.org:587` | STARTTLS, **required** (refused if the server does not offer it) | 587 |
| `smtp://relay.internal:25?tls=none` | plain text, no credentials allowed | 587 unless given |

- Certificates are verified against the host name in the URL (the image ships `ca-certificates`).
- `tls=none` is the only query parameter, and only with `smtp://`. Combined with credentials it is
  refused at start, so a password never crosses the network in clear text. Use it only for a relay
  on a trusted network (a local Postfix, a mail catcher in development).
- Characters in the user name or password that are special in URLs (`@ : / ? #` and `%`) must be
  percent-encoded: a password `p@ss/w:rd` is written `p%40ss%2Fw%3Ard`.
- `IDP_MAIL_FROM` sets the sender, default `noreply@<host of IDP_BASE_URL>`. With a display name:
  `IDP_MAIL_FROM="ACME sign-in <noreply@example.org>"`.

The idp does **not** test the connection at start; it logs only
`mail server=mail.example.org:465 tls=implicit`. The first real email shows whether it works. Test
right after deployment: the first administrator's welcome mail and first sign-in code are the first
real emails; later, "Forgot your password?" for your own account (your address is verified by then).

## What the idp sends

All messages are plain text from templates embedded in the binary (they cannot be customised
without rebuilding), one set per language: English and German. Every message names the issuer
(`IDP_BASE_URL`). The table shows the English subjects.

**Which language a mail takes:** the recipient's own language when they have one (set when they sign
in after picking a language on the sign-in pages, or when they sign up); otherwise the language of the
page that caused the mail, when the recipient caused it themselves (a code they asked for, the
sign-up mail, a password set while signing in); otherwise `IDP_DEFAULT_LANGUAGE`. An approver is mailed in their
own language, never the requester's. Dates are written in the mail's language, always in UTC
("31 January 2027, 12:00 UTC", "31. Januar 2027, 12:00 UTC").

| Template | Subject | Sent when | To |
|---|---|---|---|
| `code` | Your sign-in code for `<issuer>` | A sign-in asks for a code: an account without a password, "Forgot your password?" (verified addresses only), or a user whose address is not verified after their password; or **Send a new code** on that page. Carries a code such as `kp7m-x2ae`, no link (audited as `signin.code.send`) | the user |
| `welcome` | Welcome to `<issuer>`: your account is ready | The bootstrap creates the first administrator, an administrator creates a user (when the caller holds `credentials`), or an administrator uses **Send sign-in**; says where to sign in, carries no secret | the user |
| `signin-changed` | Your sign-in settings on `<issuer>` were changed | A password was set: through a mailed code, or changed in My profile | the user |
| `email-changed` | The email address for your account on `<issuer>` was changed | An administrator changed the user's email | the old address |
| `remember-ended` | A browser on `<issuer>` no longer remembers you | A remembered browser ("Remember me") proved it holds its key but looked like another computer or came from none of the user's known networks; names the browser and system of its last good use ("Firefox on Linux"), when it was remembered and when it tried, never the computer's properties or the address (audited as `remember.mismatch`) | the user |
| `signup-verify` | Please confirm your email address for `<issuer>` | Someone submits the sign-up form | the address entered |
| `signup-approval` | A new account on `<issuer>` is waiting for your approval | A signed-up account awaits approval | every active user holding `write` on the new user |
| `signup-approved` | Good news: your account on `<issuer>` has been approved | An administrator approves an account | the approved user, if active |
| `membership-request` | A group request on `<issuer>` is waiting for your approval | A user asks in My profile to join a group or to extend a membership; names the user and the group, never the reason they typed | every active user holding `members` on the group and `read` on the user, except the requester |
| `membership-decided` | Your group request on `<issuer>` was approved (or declined) | An approver approves or declines the request; names the group and, approved, the new end date | the requester, if active |

Sign-in codes are valid for 10 minutes, usable once and only in the browser whose sign-in asked for
them; sign-up links for 24 hours. No mail but the sign-up one carries a link with a secret. Links and
codes are never logged, and a code is never in the subject.

How sending behaves:

- **In the background.** Sending never delays the page that caused it, and a failure is never shown
  to the visitor (the code page answers the same whether or not a mail went out, so it cannot be used
  to probe for accounts).
- **Mail is on the sign-in path.** A user whose address is not verified cannot finish signing in
  without the code mail, nor can a user without a password: an SMTP outage stops those sign-ins
  (verified users with a password are not affected). After upgrading to email verification every
  existing user is unverified once.
- **No retry, no queue.** A message that fails is logged as `mail not sent` with the template, the
  user id and the server's error (recipient address removed for sign-up mails), and dropped. Each
  delivery attempt has a 30-second limit.
- **On shutdown**, mails already being sent are waited for before the process exits.

## Deliverability

The idp is a low-volume transactional sender; most delivery problems are about the sender domain:

- Send through a relay that is authorised for the sender domain, and publish **SPF** and **DKIM**
  for it, with a **DMARC** policy. The idp does not sign mail itself.
- Choose an `IDP_MAIL_FROM` on a domain you control. The default `noreply@idp.example.com` uses the
  idp's own host name, which often has no MX, SPF or DKIM records: set `IDP_MAIL_FROM` explicitly if
  that is the case.
- Each message carries a `Message-ID` on the domain of `IDP_BASE_URL`.
- Mail gateways that "pre-click" links are harmless: opening a sign-up link creates nothing (the
  account is created only by "Create account" with the password chosen at sign-up), and no other mail
  carries a link with a secret.
- Code mails are capped, and over a cap nothing is sent (logged as `mail code not sent: send limit`):
  sign-in codes 1 a minute and 5 a day per user and client address, 20 a day per user, 10 an hour
  per client address; confirm codes (email verification after the password, the proof in My profile) and
  second-factor codes each 1 per 30 seconds and 30 a day per user. Only the newest code of a sign-in is valid.

## Sign-up and mail abuse

Self sign-up mails whatever address the form is given, which makes it a potential spam relay. The
idp limits that:

| Limit | Value |
|---|---|
| Sign-up mails in total | **30 per minute** per process; beyond that the form answers as usual, sends nothing, stores nothing and logs `signup mail cap reached` (without any address) |
| Sign-up requests per email address | throttled after 5: a delay of 1 second, doubling, up to 1 minute |
| Sign-up requests per client address | throttled after 5: doubling, up to 15 minutes |
| Content echoed into the mail | **none**: the verification mail contains nothing typed into the form (no name, no username, no address); the link carries only a random token, so it cannot carry an attacker's text |
| Approval mails | each approver at most once an hour, sign-ups and group requests together; later ones within the hour do not mail them again (the mail links to Pending approvals, which lists everything) |

The throttles and caps are kept in memory, per process: with several replicas each has its own, and
a restart resets them.

When the cap is reached, legitimate sign-ups in that minute silently get no mail; they can submit
the form again later. Watch for `signup mail cap reached` in the logs: it means someone is abusing
the form, or your sign-up traffic outgrew the cap.

When a signed-up account awaits approval and nobody holds `write` on it, the idp logs
`signup awaits approval, no approver` with the user id. Approval mails are not retried either: the
admin app's **Pending approvals** page lists everything waiting as the fallback. A group request
nobody may decide is logged as `membership request awaits a decision, no approver` with the group's
and user's ids.

## Mail in development

The development stack sends everything to Mailpit (`smtp://mailpit:1025?tls=none`), inbox at
`https://mail.<BASE_DOMAIN>`. The same trick helps for a first production start before the real relay
is ready: see [Installation](/docs/admin/installation/#first-start-and-the-first-administrator).
