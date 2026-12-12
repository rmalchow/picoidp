## Why

"Remember me" (the archived `remember-me` change) lets a browser back into applications without a password:
the browser holds an ECDSA key pair made with WebCrypto, the idp holds its public half in a row of
`remembered_sign_ins`, and a *resume* (the page `/login/resume`) proves possession of the key by signing a
one-time challenge. The key is "not extractable", but that only stops a *page* from exporting it. On disk
the browser keeps it in the profile's IndexedDB files, unencrypted. Infostealer malware copies whole browser
profiles (cookies, IndexedDB, everything) and replays them on another machine; such a copy resumes as the
user from anywhere, for as long as the remembered sign-in lives.

Today that is 7 days after the last use, which is short enough that users are asked for their password often
and long enough that a stolen profile is worth something. The owner wants the opposite on both counts: ask
less often (30 days), and make a copied profile fail.

A few properties of the *machine* are not in the profile: how many processor cores it has, its operating
system, its graphics card, its time zone. A copy running elsewhere almost always differs in at least one. And
the copy almost always runs from another network than the user's. Checking both at the resume, and ending the
remembered sign-in when either differs, closes the long-lived path; it is what makes 30 days acceptable.

## What Changes

- **30 days.** A remembered sign-in lasts 30 days after it was made or last resumed (`RememberTTL` 7 → 30
  days), still sliding, still without a maximum age, still ending at every credential change, at a failed
  signature and wherever it ended before. The cookie `__Host-idp_remember` lasts 30 days too.
- **Device value.** When "Remember me" is ticked and on the resume page, `remember.js` reads four properties
  (logical cores, platform, the graphics card's vendor and model from WebGL, the time zone), joins them in a
  fixed order (`16|Linux|AMD Radeon 780M|Europe/Berlin`) and posts only the SHA-256 of that, base64url, 43
  characters, as the hidden field `device`. In Brave, which randomises cores and WebGL, both are `-`. The
  script stores neither the values nor the hash.
- **Stored as a keyed hash.** `remembered_sign_ins.device_hash` (new, not null) holds HMAC-SHA-256 under a new
  key-encryption-key purpose `idp/remember-device` of the row's id and the device value. A sign-in with
  "Remember me" but without a well-formed device value completes, and remembers nothing.
- **Known networks.** A new table `known_networks` keeps, per user, a keyed hash of every IPv4 /24 or IPv6 /48
  the user completed a sign-in from (never the address), with its last use. A resume refreshes it; a network
  unused for 14 days, the least recently used beyond 20, and all but the one a credential change is made from
  are forgotten.
- **The check at the resume**, after the signature and only for a signature that verifies: the device value
  must match the row and the network must be known. Otherwise (a *mismatch*) the remembered sign-in ends, the
  audit log records `remember.mismatch` with only which check failed (`device`, `network`, `both`), the
  statistics count a resume outcome `mismatch`, the user gets one mail (new template `remember-ended`), and
  the browser lands on the password page with the user's name, as after a failed signature.
- **A fresh key at every "Remember me".** `remember.js` makes a new key pair each time the box is ticked,
  replacing the stored one, instead of reusing one key per browser forever.
- **Migration 00010** deletes every remembered sign-in (they have no device value to compare against), adds
  the column and creates the table, in all three dialects.
- **Admin app:** the statistics page's totals gain a "Mismatch" column.
- **Docs:** user docs (Remember me, FAQ, audit log), admin docs (security, mail templates, a privacy-notice
  checklist line), changelog.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `authentication`: Remember me (device value required), Browser key (a fresh key each time; the device
  value), Remembered sign-in (30 days; the keyed hash; ends at a mismatch), Resuming a remembered sign-in (the
  check, its order, the mail, never logged), Remembered sign-ins audited (`remember.mismatch`), Password set
  ends other sign-ins (known networks forgotten); new: Known networks.
- `statistics`: Sign-in events counted per hour (the resume outcome `mismatch`).

## Impact

- Backend: `internal/auth` (`remember.go`, `service.go` `completeLogin`, `signin.go` `endOthers`, the flow
  state, `purge` via `purgeRemembered`), `internal/kek` (one purpose), `internal/mail` (one template),
  `internal/stats` (one series), `internal/web` (the `device` field, `Current.Addr` for My profile's
  credential changes, templates, `static/remember.js`).
- Database: migration `00010_known_browser.sql` in `sqlite`, `postgres`, `mysql`. **Every remembered sign-in
  ends once at the upgrade**; users sign in again and tick the box.
- Frontend: `projects/admin` statistics totals (one outcome column).
- No new endpoint, no new setting, no new dependency.
