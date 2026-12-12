## Context

### What exists (the archived `remember-me` change)

When a user ticks **Remember me** on a sign-in page, the page script `backend/internal/web/static/remember.js`
makes an ECDSA P-256 key pair with WebCrypto (`extractable: false`) and keeps it in IndexedDB (database
`idp-remember`, store `keys`, key `browser`). The public half is posted as `remember_key` and stored in a row
of `remembered_sign_ins`; the cookie `__Host-idp_remember` holds that row's id, sealed under the key
encryption key (the server's master key, `IDP_KEY_ENCRYPTION_KEY`, from which `internal/kek` derives one
subkey per *purpose* string, e.g. `idp/remember-cookie`).

A *resume* is how a remembered browser gets into an application without a password: `/login` redirects to
`/login/resume`, which issues a 256-bit *challenge*; the script signs `challenge:row-id` with the private key
and posts it; the server verifies the signature against the stored public key and makes a session. A
signature that fails (or `nokey`) ends the row. A row lasts 7 days after it was made or last resumed, with no
maximum age.

### The gap

"Not extractable" stops a *page* from exporting the private key. It does not stop someone from copying the
browser profile directory: the key sits in the profile's IndexedDB files. Infostealer malware does exactly
that, and the copy resumes as the user on any machine.

### The owner's decisions this design implements

`docs/proposals/known-browser/` (archived with this change) shaped the work; its "Decided", "Known networks"
and "Review (Fable)" sections were settled by the owner on 2026-12-12 and are binding here:

1. One hash over all four properties, not one per property.
2. The time zone is in.
3. The user is mailed on a mismatch, not only audited.
4. Known networks are a mismatch signal too, per user, forgotten after 14 days unused.

Out of scope, decided: fewer mail codes on a known browser (a later proposal).

## Goals / Non-Goals

**Goals:** a remembered sign-in lasts 30 days unused; a copied profile resuming on another machine, or from a
network the user never signed in from, ends instead of signing in; the server stores nothing that can be
turned back into the machine's properties or the user's addresses.

**Non-goals:** guarding the copied *sessions* (the copy also holds `__Host-idp_session` and every
application's own cookies; those live until `IDP_SESSION_IDLE_TIMEOUT` / `IDP_SESSION_MAX_AGE` or the
application's own rules); a risk score; letting a *match* skip anything.

## Browser check (task 1.1, done 2026-12-12 on the owner's machine)

The proposal's property list was written from memory; the change's first task was to read the properties in
real browsers. The probe page (a throw-away HTML file served from `localhost`) read every candidate property
and posted it to a throw-away local server. Each browser was started twice with a fresh profile (a restart).
The machine: Fedora 44, AMD Ryzen with Radeon 780M (Phoenix), 16 logical cores, Europe/Berlin.

| Browser | cores | `userAgentData.platform` / `navigator.platform` | WebGL renderer (unmasked) | time zone |
|---|---|---|---|---|
| Chromium 158 headless, default (no GPU) | 16 | `Linux` / `Linux x86_64` | `ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device (Subzero) (0x0000C0DE)), SwiftShader driver)` | Europe/Berlin |
| Chromium 158 headless, GPU, ANGLE on GL | 16 | `Linux` / `Linux x86_64` | `ANGLE (AMD, AMD Radeon 780M Graphics (radeonsi phoenix ACO), OpenGL 4.6)` | Europe/Berlin |
| Chromium 158 headless, GPU, ANGLE on Vulkan | 16 | `Linux` / `Linux x86_64` | `ANGLE (AMD, Vulkan 1.4.354 (AMD Radeon 780M Graphics (RADV PHOENIX) (0x000015BF)), radv)` | Europe/Berlin |
| Google Chrome 158 headless, default / GPU on GL | 16 | `Linux` / `Linux x86_64` | as Chromium: SwiftShader / `ANGLE (AMD, AMD Radeon 780M Graphics (radeonsi phoenix ACO), OpenGL 4.6)` | Europe/Berlin |
| Firefox 161 headless | 16 | — / `Linux x86_64` | `Radeon R9 200 Series, or similar` (also `gl.RENDERER`; `WEBGL_debug_renderer_info` present) | Europe/Berlin |
| Firefox 161 headless, `privacy.resistFingerprinting` | **4** | — / `Linux x86_64` | **`Mozilla`** | **Atlantic/Reykjavik** |
| WebKitGTK 6.0 (Epiphany's engine, Safari's family) | **8** | — / `Linux x86_64` | **`Apple GPU`** | Europe/Berlin |

Both runs of every browser gave identical values. What it showed, and what changed because of it:

- **The same card, two strings in one browser.** Chromium's ANGLE backend (GL or Vulkan, which a driver
  update or a Chrome flag can switch) changes the whole string, the model included in different places.
  The normalisation therefore takes the *middle* part of `ANGLE (vendor, model, backend)`, unwraps
  `Vulkan x.y.z (…)`, and then cuts at the first ` (`: both strings become `AMD Radeon 780M`. Without it the
  hash would change with the backend; the proposal's review (H2) expected this, the check confirmed it.
- **Headless Chrome without a GPU reports SwiftShader**, a software renderer. Software renderers become `-`,
  as the proposal said, so a machine whose GPU process falls back does not look like another one, merely
  like a less distinctive one. (Such a fallback between two resumes still breaks the hash once: accepted.)
- **Firefox buckets the card** ("Radeon R9 200 Series, or similar" for a Radeon 780M) and gives the same
  string through `gl.RENDERER` and the debug extension: stable, less distinctive. `, or similar` is cut.
- **Firefox with `resistFingerprinting`** reports 4 cores, `Mozilla` and UTC (`Atlantic/Reykjavik`): stable,
  generic. Such a user is protected mainly by the network check.
- **WebKit caps cores at 8 and reports `Apple GPU`**: Safari-like, generic, stable.
- **Platform differs by engine** (`Linux` from client hints in Chromium, `Linux x86_64` elsewhere). Harmless:
  a profile copy runs the same browser, and the order (client hints first) is fixed.

**Not checked, said plainly:** real Safari on macOS/iOS (only WebKitGTK, its Linux sibling, was available),
Brave (not installed; its `navigator.brave` branch is untested), any mobile browser (Chrome on Android, Safari
on iOS), Windows (ANGLE on Direct3D, whose strings are known only from public reports), and the "once after an
update" read the proposal asked for (no browser update happened during the change). The Windows and macOS
normalisation examples in `remember.js` (`… Direct3D11 vs_5_0 ps_5_0, D3D11`, `ANGLE Metal Renderer: Apple M1`)
were checked only against the normaliser itself (19 sample strings, run in Node), not in those browsers.

## Decisions

### 1. The device value: four properties, normalised, hashed in the browser

```
values  = [ cores, platform, gpu(renderer), zone ]          Brave: cores = "-", gpu = "-"
device  = base64url( SHA-256( values.join("|") ) )          43 characters, posted as field "device"
```

| Property | Read from | Example |
|---|---|---|
| logical cores | `navigator.hardwareConcurrency` | `16` |
| platform | `navigator.userAgentData.platform`, else `navigator.platform` | `Linux` |
| graphics card | WebGL `UNMASKED_RENDERER_WEBGL` where the debug extension exists, else `gl.RENDERER`; normalised | `AMD Radeon 780M` |
| time zone | `Intl.DateTimeFormat().resolvedOptions().timeZone` | `Europe/Berlin` |

The normaliser (`gpu()` in `remember.js`), worked through on real and reported strings:

| Renderer string | Normalised |
|---|---|
| `ANGLE (AMD, AMD Radeon 780M Graphics (radeonsi phoenix ACO), OpenGL 4.6)` | `AMD Radeon 780M` |
| `ANGLE (AMD, Vulkan 1.4.354 (AMD Radeon 780M Graphics (RADV PHOENIX) (0x000015BF)), radv)` | `AMD Radeon 780M` |
| `ANGLE (NVIDIA, NVIDIA GeForce RTX 3060 (0x00002503) Direct3D11 vs_5_0 ps_5_0, D3D11)` | `NVIDIA GeForce RTX 3060` |
| `ANGLE (Intel, Intel(R) UHD Graphics 620 Direct3D9Ex vs_3_0 ps_3_0, igdumdim64.dll)` | `Intel UHD Graphics 620` |
| `ANGLE (Apple, ANGLE Metal Renderer: Apple M1, Unspecified Version)` | `Apple M1` |
| `AMD Radeon 780M Graphics (radeonsi, phoenix, LLVM 17.0.6, DRM 3.57, 6.8.0)` (Mesa, no ANGLE) | `AMD Radeon 780M` |
| `Mesa Intel(R) UHD Graphics 620 (KBL GT2)` | `Intel UHD Graphics 620` |
| `NVIDIA GeForce GTX 1060 6GB/PCIe/SSE2` | `NVIDIA GeForce GTX 1060 6GB` |
| `Radeon R9 200 Series, or similar` (Firefox) | `Radeon R9 200 Series` |
| `ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device …), SwiftShader driver)`, `llvmpipe (LLVM 15.0.7, 256 bits)` | `-` |

Rules, in order: a software renderer (SwiftShader, llvmpipe, softpipe, "software", Microsoft Basic Render) or
no string at all is `-`; `ANGLE (…)` keeps its middle part, unwraps `Vulkan x.y (…)` and drops `ANGLE Metal
Renderer: `; then `(R)`/`(TM)` and a leading `Mesa ` go, the string is cut at the first ` (`, ` Direct3D`, `, `
and `/`, and a trailing ` Graphics` goes.

Why these four, and not others (the proposal's table, kept): each is stable for months and lives outside the
profile. The screen size changes when a laptop docks; the browser version changes every four weeks; Chrome
re-buckets `deviceMemory` across updates (review M8, the memory class dropped). Canvas and audio fingerprints
change with browser updates. The graphics card carries most of the distinction; cores and platform alone
describe half an office.

Brave (`navigator.brave` exists) randomises cores and the WebGL strings per session (review H3), so both are
`-` there, leaving platform and time zone.

Time-zone names are occasionally renamed by tzdata (`Europe/Kiev` → `Europe/Kyiv`): one natural break each,
accepted (review L11).

### 2. Two layers of hashing: SHA-256 in the browser, a keyed HMAC on the server

Worked example. Alice's laptop: `16|Linux|AMD Radeon 780M|Europe/Berlin`. The browser posts
`device = base64url(SHA-256(…))`. The server stores

```
device_hash = hex( HMAC-SHA-256( kek subkey "idp/remember-device",  row id (16 bytes) ‖ device ) )
```

and compares a resume's posted value by recomputing it and `hmac.Equal` (constant time, review M6).

- Why the *browser* hashes: the values never leave the machine as values.
- Why the server *keys* it: the values have little entropy. 64 core counts × 5 platforms × a few thousand
  graphics models × 400 time zones is well under a billion combinations; one GPU tries them in seconds, so a
  plain SHA-256 in a database dump could be reversed to "16 cores, Linux, Radeon 780M, Berlin". Without the
  key encryption key the HMAC cannot be tried.
- Why the *row id* is in it: two accounts remembered on the same (or an identical) machine would otherwise
  carry equal hashes, which links them (review M6).
- The posted `device` value is itself reversible by the same brute force, so it is a security-relevant value:
  never logged, never in an audit event, never in a mail (review M7). It is carried between sign-in pages
  only inside the sealed (AES-GCM) flow cookie, beside the browser key, as field `d`.
- A key-encryption-key change is harmless: the remembered cookie no longer opens, so old hashes are never
  compared.

### 3. Known networks: per user, any known network passes

A *network* is the IPv4 /24 or IPv6 /48 of the client address the server sees after `IDP_TRUSTED_PROXIES`
(the same address the throttle and the audit log use): `203.0.113.17` → `203.0.113.0/24`,
`2001:db8:4:1::5` → `2001:db8:4::/48`. Stored as

```
network_hash = hex( HMAC-SHA-256( kek subkey "idp/remember-device",  user id (16 bytes) ‖ "net" ‖ "203.0.113.0/24" ) )
```

in `known_networks (user_id, network_hash, last_used_at)`, primary key `(user_id, network_hash)`, foreign key
to `users` with `ON DELETE CASCADE`. Never the address, never the prefix; equal networks of two users give
unequal hashes. Both keyed hashes share one purpose (the proposal's "one purpose for both"); their inputs can
never coincide because a row id (a UUIDv7 made for the row) is never a user id, and a prefix's text contains
`.`, `:` or `/`, which base64url never does.

| Event | Effect on the user's known networks |
|---|---|
| a completed sign-in that is not a resume or step-up (password, mail code, passkey, with any second factor; also "Confirm it's you") | its network added, or its `last_used_at` refreshed, in the session's transaction |
| a resume that passed both checks | its network refreshed (the same code path: `completeLogin` with `!StepUp`) |
| a step-up | nothing |
| 14 days without use | no longer known (checked at the resume as `last_used_at > now − 14 days`), deleted by the periodic purge |
| the 21st network | the least recently used forgotten |
| a credential change that ends remembered sign-ins | all forgotten but the one the change is made from (Decision 7) |
| the user deleted | deleted by the foreign key |

The upsert is `INSERT … ON CONFLICT (user_id, network_hash) DO UPDATE SET last_used_at` (GORM's
`clause.OnConflict`; MariaDB gets `ON DUPLICATE KEY UPDATE`), so two sign-ins at once never fail on the key.

Worked example (the proposal's): alice signs in at home on Monday (home known) and ticks Remember me. On
Tuesday her laptop resumes at the office: unknown network, so the remembered sign-in ends, she gets a mail,
signs in once (office known) and ticks the box again. From then on home and office both resume silently; a
café she visits once costs one sign-in and a mail. An infostealer's copy resuming from abroad fails on the
network even if it fakes the device values. A dual-stack network counts as two networks (its /24 and /48),
each learned on first use. A mobile carrier that changes the /24 often (carrier-grade NAT) costs more mails.

### 4. The resume, in order

```
POST /login/resume  (challenge, signature, device)
  0. throttle, challenge used up, row still valid, resumable ............. unchanged
  1. no signature ......................................................... password page, row kept (unchanged)
  2. "nokey" or a signature that fails ................................... row ends, remember.forget via=signature,
                                                                            count resume/failure, password page, NO mail
  3. device missing/malformed/different, or network not known ........... row ends, remember.mismatch {"check": …},
                                                                            count resume/mismatch, mail remember-ended,
                                                                            password page with the name
  4. otherwise ............................................................ session, row slides 30 days, network refreshed
```

The order matters (review M9): only a holder of the browser key reaches step 3, so a stolen cookie alone
cannot make the mail fire. The row is deleted in its own transaction; only the request that actually deleted
it (`RowsAffected = 1`) records the event, counts and mails, so two racing posts mail once.

`check` names only which test failed: `device`, `network` or `both`. The audit actor is anonymous, as after a
failed signature: a matching key does not prove the user is the one resuming.

"The sign-in page with the name filled in" is the same landing as after a failed signature: a pending
sign-in flow for the remembered username and `/login/password`, whose chip shows the name. Signing in there
makes the network known; ticking the box again remembers the browser with a new key and device value.

### 5. Making a remembered sign-in

A sign-in with the box ticked, a valid key and a well-formed device value (43 base64url characters decoding to
32 bytes) makes the row with `device_hash`. Without a well-formed device value the sign-in completes and
nothing is remembered: no row ever lacks a hash. The flow keeps the device value *posted with the key it
keeps*: a later post without a key keeps both; a post with a new key takes the device value beside it (or
none).

### 6. A fresh key at every "Remember me" (review M5)

Before, the browser made its key pair once and reused it. A thief who copied the key once could then use any
later remembered sign-in of that browser with a stolen cookie alone. Now the page makes a new pair when the
box is ticked (once per page), stores it with `put` in place of the old one, and posts its public half. The
resume page still never makes one.

Edge, accepted: the new pair is stored before the form is posted. A user who ticks the box and then abandons
the page has replaced the key of the browser's existing remembered sign-in, whose next resume then fails its
signature (it ends, no mail, password page) — the same cost as a sign-in with the box ticked would have had.
The proposal's "Key kept from an earlier page" case (the password page posts before its script has a key)
still works when the new key is not yet stored; if it was stored but not yet posted (a window of
milliseconds, reachable only by the passkey button's 2-second wait running out), that remembered sign-in
fails its first resume's signature. Storing at submit time instead was rejected: the passkey sign-in posts its
form from `passkey.js` without a submit event, so the key would never be stored there.

### 7. Credential changes forget networks, but not the one they are made from

The proposal: "every credential change that ends the remembered sign-ins" forgets known networks (a thief
who signed in with a stolen password from their network loses it with the password). Taken literally, a user
who changes a factor in **My profile** from their remembered laptop keeps that laptop's remembered sign-in
(the existing rule) but would lose the network it stands on, so the laptop's next resume would end it *and
mail "someone may have a copy of your browser"* minutes after the user secured their account. So
`endOthers` forgets every known network **but the one of the request making the change**:

- in the sign-in flow (new password, factor added) that network is learned again by the sign-in that
  completes right after anyway;
- in My profile it is passed in as `Current.Addr` (filled by the web layer, like `Current.Remembered`);
- an administrator's change passes no address and forgets all.

The thief case still holds: the thief's network is forgotten unless the change is made from it.

### 8. 30 days, a constant

`RememberTTL` = 30 days, `NetworkTTL` = 14 days, 20 networks per user: constants, not settings (simple over
configurable). The device and network checks are what make 30 days acceptable.

### 9. The mail `remember-ended`

Sent once, when a mismatch ends the row (an ended row cannot mismatch again, so the mail cannot be used to
flood the user). Rendered for alice:

```
Subject: A browser on https://www.idp.acmealias.org no longer remembers you

Hi Alice,

A browser (Firefox on Linux) has remembered your account "alice"
on https://www.idp.acmealias.org since 1 December 2026, 10:00 UTC. On 22 December 2026, 08:30 UTC it tried
to continue without a password, but the computer or the network it
came from looked different from before. To keep things safe, that
browser no longer remembers you and asks you to sign in again.

If you changed this computer or are travelling, just sign in again.

If not, someone may have a copy of your browser: change your
password, or ask your administrator to end your sign-ins.
```

"Firefox on Linux" comes from the row's stored user agent of its last good use (`describeUserAgent`, the
words My profile already uses, without the version). No property values, no hashes, no address of the
attempt (it may be the attacker's). A passkey-only user has no password to change, hence the administrator.

### 10. Statistics and the admin app

`internal/stats.All` gains `resume/mismatch`. The admin app's statistics totals table lists outcomes from a
fixed list (`OUTCOMES` in `stats-page.ts`); it gains "Mismatch", otherwise the new series would be dropped
from the totals the `admin-ui` spec promises ("every counted step and outcome"). The audit list needs nothing:
`remember.mismatch` reads "remember mismatch" like the other `remember.*` events.

### 11. Migration 00010

`DELETE FROM remember_challenges; DELETE FROM remembered_sign_ins;` then the column (`CHAR(64) NOT NULL`;
SQLite needs `DEFAULT ''` to add a NOT NULL column, harmless on an empty table) and the table, in all three
dialects. The rows are deleted rather than trusted on first use (review H1): a thief resuming first would pin
their own machine and the victim would get the mail. Cost: every remembered user signs in once more.

## Rejected (from the proposal)

- **A risk score** (0.0–1.0) combining network, device and history. Nobody can say why 0.62 asked and 0.71
  did not; separate rules can be explained and tested.
- **A fingerprint as a positive signal** ("matches, so skip the second factor"). It can be faked by exactly
  the attacker it is meant to stop. A match grants nothing here: some infostealer kits already ship these
  values to "anti-detect" browsers.
- **A fingerprinting library** (FingerprintJS and the like). A dependency for some thirty lines; its canvas
  and audio fingerprints change with browser updates and would end remembered sign-ins every few weeks.
- **Storing the values, or a plain hash of them.** The first is what was asked against; the second is
  reversible by trying all combinations (Decision 2).
- **Signing the device value with the browser key** (`challenge:id:device`). The thief holds the key and
  picks the value; TLS already protects it in transit. It added nothing (review L10).
- **Trust on first use for rows made before this change.** A thief resuming first would pin their machine.
- **Known networks as a positive hint** ("same network, so skip something"). Shared NAT, VPNs and café Wi-Fi
  make "same network" say little about "same person". As a mismatch signal it is in.
- **One hash per property** (allowing "one property may change" and an audit line naming it): five times the
  storage and a tolerance rule to define. Revisit only if natural breaks turn out too frequent (owner,
  decided).

## Risks / Trade-offs

- **The cost of 30 days, said plainly.** A thief whose stealer log carries the victim's cores, graphics card
  and time zone (they routinely do), who spoofs them in an "anti-detect" browser *and* resumes from a network
  the victim used in the last 14 days, keeps a copied profile usable four times longer than before. The
  checks stop naive replays, not a careful attacker.
- **Natural breaks** cost one sign-in and one mail each: a trip to another time zone, a new laptop, a
  dual-GPU laptop on its other card, a GPU-process fallback to software rendering, a tzdata rename, the first
  visit to a network within 14 days, a carrier that changes the /24.
- **A wrong `IDP_TRUSTED_PROXIES`** makes every user share the proxy's address: the network check then passes
  for everyone (it only ever tightens, so this weakens it, never locks anyone out).
- **Legal note.** Reading device properties falls under the EU ePrivacy rule on accessing a device (Art.
  5(3)). Read only after ticking "Remember me" and at a resume, used only to secure that sign-in, it is
  plausibly "strictly necessary"; it must not be used for anything else. The keyed hashes are still personal
  data: `docs/admin/security.md` gains a privacy-notice checklist line for deployers. Not legal advice.

## Migration Plan

Upgrade runs `00010` at start: every remembered sign-in ends; nothing else changes. Rollback (restore the
backup, run the previous image) brings the old rows back; rows made after the upgrade are lost with the
backup's age, as for any rollback.
