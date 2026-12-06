## Why

A sign-in event's detail showed raw codes: `amr` `pwd otp mfa`, `factors` `password totp`,
`passkeys` `key-uv`. They mean nothing to a reader (rework-sign-in §6).

## What Changes

- The admin app's audit detail shows a sign-in's factor kinds in words: `password` Password, `totp`
  Authenticator code, `recovery` Recovery code, `passkey` Passkey, `passkey_alone` Passkey with PIN,
  `mail` Code by mail, joined by " + " (`password totp` reads "Password + Authenticator code").
- Older events, which carry only `amr` and `passkeys`, are read the same way: `pwd` Password, `otp`
  Authenticator code, `hwk` after the password Passkey, `hwk` alone Passkey with PIN when its
  `passkeys` kind ends in `-uv` and "Passkey, touch only" otherwise, `mail` Code by mail; `mfa` adds
  nothing. A `passkeys` line reads "Passkey with PIN" or "Passkey, touch only".
- Statistics name steps, not methods, and are unchanged.

## Impact

`frontend/projects/admin/src/app/audit-list.ts` and its spec; admin-ui spec.
