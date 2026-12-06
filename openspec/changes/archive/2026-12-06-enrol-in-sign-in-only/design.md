## Context

Only decision 2 (the authenticator set-up keeps its QR code after a wrong code) touches state a
reviewer would ask about. This note covers it.

How the set-up works today, with real names:

1. `GET /login/enrol/totp` calls `auth.BeginEnrolTOTP(flow)`. It checks that the sign-in flow (the
   sealed cookie `__Host-idp_signin` carrying the sign-in from the name to the session) waits at its
   enrolment step and offers an authenticator app, draws a 160-bit seed, and seals
   `totpState{Seed, Flow: <the flow's id>}` under purpose `totp-enrol` with a lifetime of
   `stateTTL` = 5 minutes. *Sealed* means encrypted and authenticated under the server's key: the
   browser can carry it but neither read nor change it. The page shows the QR code and the key and
   posts the sealed blob back as the hidden field `state`. Nothing is stored.
2. `POST /login/enrol/totp` calls `auth.EnrolTOTP(flow, state, code)`. It opens `state` (fails after
   5 minutes or for another flow: `ErrInvalidState`), checks the code against the seed (wrong:
   `ErrWrongCode`), and only then, in one transaction, stores the encrypted seed on the user, ends
   the user's other sessions and completes the sign-in.

The bug: on `ErrWrongCode` the web handler called the GET path again, so step 1 drew a new seed.

## Decisions

### Re-render from the posted state, without re-sealing it

A new `auth.RetryEnrolTOTP(flow, state)` checks the flow exactly as `BeginEnrolTOTP` does, opens
`state` with the same checks as `EnrolTOTP` (purpose, expiry, bound to this flow, seed length) and
rebuilds the QR code and key from the seed. It returns **the posted `state` string unchanged**: the
5-minute lifetime counts from the first `GET`, and retrying does not extend it. The web handler uses
it on `ErrWrongCode`; if the state expired in between (or on `ErrInvalidState` from the post itself)
it falls back to a new set-up with the message that says the QR code is new.

Worked example: Bea opens the page at 10:00:00 (state expires 10:05:00), scans, types `123465`
instead of `123456` at 10:00:40: same QR code, "That code was not accepted. The QR code is the same:
…". She types the right code at 10:01:10: accepted. Had she come back at 10:06: new QR code and
"This set-up has expired, so here is a new QR code. Delete the entry you added in your app, then
scan this one."

Rejected:
- *Re-seal the same seed with a fresh lifetime on each retry.* Each wrong code would extend the
  set-up for another 5 minutes, indefinitely; nothing needs that.
- *Keep the seed server-side (a table or memory) keyed by the flow.* A new table or cache for
  something the sealed state already carries.
- *Lengthen `stateTTL`.* Not needed for the reported problem; it is shared with the passkey states.

### Why re-showing the seed weakens nothing

- The seed is shown only to whoever presents both the flow cookie of that very flow (already past
  the password and every held factor) and the sealed state: the same party who was shown it on the
  first `GET`. A state stolen without the flow is refused (`ts.Flow != st.F`).
- Wrong codes are not throttled here, and need not be: the person typing already knows the seed, so
  guessing codes gains nothing.
- **No replay after success.** Storing the secret changes the user's *credential stamp* (a hash over
  password hash, address, TOTP secret's creation time and passkeys, carried in the flow and checked
  at every step), so the flow, and with it every state bound to it, is dead afterwards
  (`ErrPendingInvalid`), and the flow cookie is cleared. Two concurrent posts of a correct code are
  serialised by the same stamp check inside the transaction, as before.
- The secret is still written to `totp_secrets` only in `EnrolTOTP`'s transaction after a correct
  code ("A secret SHALL take effect only once a correct code for it has been entered").

## Testing limits

The keyring that seals the state (`kek.Keyring`) runs on the real clock, so no test moves a state
past its 5 minutes. The tests instead prove that a retry returns the posted state byte for byte
(nothing re-sealed, so its expiry is the first one), that a state of another flow or no state at
all is `ErrInvalidState` (which the page answers with a new QR code, tested with an invalid state),
and that a state is dead once the secret is stored.

## Risks / Trade-offs

- A user who needs longer than 5 minutes between scanning and a correct code must rescan; the
  message now tells them to.
