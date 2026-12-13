# Proposal: don't ask a passkey's PIN at the second factor unless it counts

## Why

After the password, the second-factor step asks the passkey with user verification `preferred`.
*User verification* is the authenticator checking that its owner is present: a PIN, a fingerprint,
the device unlock. `preferred` means "do it if you can", and an authenticator that *can* (a security
key with a PIN set, say a YubiKey) then does it every time: Firefox asks for the key's PIN on every
sign-in, although the password was already given and the idp accepts the key without the PIN there
(any passkey counts as the second factor; only a target that asks user verification needs it).

The owner hit this with a PIN-protected key: a PIN prompt on every sign-in, for nothing.

## What changes

- The second-factor step asks user verification `discouraged` ("don't bother"): a key with a PIN is
  touched, no PIN asked; a phone or laptop passkey may still unlock as it likes.
- Where the return target's requirement asks user verification of a passkey (a client's "Require
  user verification", or the admin app's), the step keeps asking `preferred`, as today.
- Nothing else changes: the passkey sign-in without a password still requires it, a step-up for a
  target that asks it still requires it, registration still prefers it.

Small change, no new data or endpoint; the spec delta updates the Passkeys requirement.
