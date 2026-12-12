## Why

"Confirm it's you" says what it wants only in the field's label. The owner asked for the proof's icon, big, beside the
heading, as "Check your email" already shows its envelope: a phone for the authenticator app, an envelope for a mailed
code, a fingerprint for a passkey.

## What Changes

- `/login/mfa`: a mark (the tinted disc of `/login/code`) beside "Confirm it's you": phone when the page asks for the
  app's code, fingerprint when it asks only for a passkey, shield for a recovery code or when nothing is accepted
  (neither was named; the shield is the factor-neutral icon the templates already have).
- My profile's inline "Confirm it's you": the same disc beside the title, following the proof shown (phone, envelope,
  fingerprint); switching the proof switches the icon.
- The field's label names the app: "Code from your authenticator app" (was "Code from your app"), on the sign-in
  pages and in My profile; on `/login/mfa` the label loses its small phone, which the heading now carries.
- New icons: `icon-fingerprint` in the sign-in templates (lucide Fingerprint, the icon the apps already use for
  passkeys) and `smartphone` in the apps' kit. The buttons keep their icons.

## Capabilities

### Modified Capabilities

- `authentication`: Sign-in page wording gains the second-factor page's mark.
- `profile`: Removal after a recent proof gains the inline form's mark.

## Impact

Templates `layout.html`, `mfa.html` and five golden pages; `kit/src/icons.ts`, `profile/src/app/mfa.ts`. No API, data
or behaviour change.
