---
title: Mail
description: Configure SMTP, know which emails the idp sends and when, keep them deliverable, and understand the caps that limit sign-up abuse.
order: 6
---

## Setting up SMTP

Mail is **required**: `IDP_SMTP_URL` must be set, and several flows have no other channel (the
first administrator's password, password resets, sign-up links). Three forms:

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
right after deployment with `/password/forgot` for your own account (once your address is verified:
the set-password link from the first start verifies it).

## What the idp sends

All messages are plain text from templates embedded in the binary (they cannot be customised
without rebuilding). Every message names the issuer (`IDP_BASE_URL`).

| Template | Subject | Sent when | To |
|---|---|---|---|
| `set-password` | Your account on `<issuer>` | The bootstrap creates the first administrator, or an administrator sends a password reset to a user who has no password yet | the user |
| `reset` | Reset your password | `/password/forgot` for an active user whose address is verified, or an administrator sends a password reset (audited as `user.password.reset.request`) | the user |
| `verify-email` | Confirm your address for `<issuer>` | A user whose address is not verified signs in, or asks for a new message on `/login/email`; carries a six-digit code and a link | the user |
| `signup-verify` | Confirm your address for `<issuer>` | Someone submits the sign-up form | the address entered |
| `signup-approval` | A new account awaits your approval | A signed-up account awaits approval | every active user holding `write` on the new user |
| `signup-approved` | Your account on `<issuer>` has been approved | An administrator approves an account | the approved user, if active |

Links in reset and set-password mails are valid for 30 minutes and usable once, as are the code and
link of a verification mail; sign-up links for 24 hours. Links and codes are never logged.

How sending behaves:

- **In the background.** Sending never delays the page that caused it, and a failure is never shown
  to the visitor (the forgot-password page answers the same either way, so it cannot be used to probe
  for accounts).
- **Mail is on the sign-in path.** A user whose address is not verified cannot finish signing in
  without the verification mail: an SMTP outage stops those sign-ins (verified users are not
  affected). After upgrading to email verification every existing user is unverified once.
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
  account is created only by "Create account" with the password chosen at sign-up), and a reset link
  is only consumed when a new password is submitted; a verification link asks for "Confirm address"
  before it verifies anything.
- Reset mails are limited to one per user per minute, whoever asks; a user who clicks "send" twice
  gets one mail and the newest link is the only valid one. Verification mails follow the same rule.

## Sign-up and mail abuse

Self sign-up mails whatever address the form is given, which makes it a potential spam relay. The
idp limits that:

| Limit | Value |
|---|---|
| Sign-up mails in total | **30 per minute** per process; beyond that the form answers as usual, sends nothing, stores nothing and logs `signup mail cap reached` (without any address) |
| Sign-up requests per email address | throttled after 5: a delay of 1 second, doubling, up to 1 minute |
| Sign-up requests per client address | throttled after 5: doubling, up to 15 minutes |
| Content echoed into the mail | **none**: the verification mail contains nothing typed into the form (no name, no username, no address); the link carries only a random token, so it cannot carry an attacker's text |
| Approval mails | each approver at most once an hour; later sign-ups within the hour do not mail them again |

The throttles and caps are kept in memory, per process: with several replicas each has its own, and
a restart resets them.

When the cap is reached, legitimate sign-ups in that minute silently get no mail; they can submit
the form again later. Watch for `signup mail cap reached` in the logs: it means someone is abusing
the form, or your sign-up traffic outgrew the cap.

When a signed-up account awaits approval and nobody holds `write` on it, the idp logs
`signup awaits approval, no approver` with the user id. Approval mails are not retried either: the
admin app's Users list has an "Awaiting approval" filter as the fallback.

## Mail in development

The development stack sends everything to Mailpit (`smtp://mailpit:1025?tls=none`), inbox at
`https://mail.<BASE_DOMAIN>`. The same trick helps for a first production start before the real relay
is ready: see [Installation](/docs/admin/installation/#first-start-and-the-first-administrator).
