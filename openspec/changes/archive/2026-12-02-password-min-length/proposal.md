## Why

The owner finds a 12-character minimum too long for this idp's users. The minimum becomes 6.

## What Changes

- A new password must be at least **6** characters (was 12); the maximum (1024) and "no composition rules"
  stay. Existing passwords are unaffected: the rule applies only when a password is set.
- The hint on the set/reset page and the refusal message follow (`MinPasswordLen`).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: *Password storage*, minimum length 12 → 6.

## Impact

`backend/internal/auth/password.go` (`MinPasswordLen`), its test, `backend/internal/web/templates/reset.html`.
Rejected: keeping 12 with a passphrase hint (owner's decision); a configurable minimum (a setting nobody
asked for). The login throttle (per account and per IP) is what bounds online guessing of short passwords.
