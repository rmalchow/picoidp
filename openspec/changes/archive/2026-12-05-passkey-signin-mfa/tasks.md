Paths are under `backend/internal/` unless written out. "Dn" is design Decision n. The tests in
section 4 are part of this change and are written by the implementer in this step, not deferred.

## 1. Auth: the passwordless ceremony under a demand (D1)

- [x] 1.1 `auth/stepup.go`: `func (d Demand) TwoFactors() bool { return d.MFA || d.Policy.MFA() }`; `type DemandOf func(ctx context.Context, ret string) (Demand, error)` with a comment (the demand of a return target for the passwordless sign-in: the governing policy and `acr_values=mfa`; for an ungoverned target the default's passkey uses with nothing required, D1 table)
- [x] 1.2 `auth/passkeys.go` `verification`: new parameter `twoFactors bool`; when true, an answer without UV never counts as reaching the need (`w := !twoFactors && accepts(…KindOf(synced, false)…)`), so the request is `required`; the offer unchanged. Update the doc comment (passkey-matrix D6 + this change D1). Callers: registration and `secondFactorOptions` pass `false`
- [x] 1.3 `LoginPasskeyOptions(d Demand)`: `verification(d.Policy, anyKind, ceremonyPasswordless, d.TwoFactors())`; doc comment
- [x] 1.4 `PasskeyLogin(…, ret string, …, demand DemandOf)`: replace `pol PolicyOf`; after the kind is known and before `s.used`, refuse (the existing `wrong()`) unless `accepts(d.Policy, kind, ceremonyPasswordless)` and `d.Met(Session{AMR: m.AMR, Passkeys: kind.String()})` with `m` computed as now (build `m` before the check); doc comment names the demand in force on arrival
- [x] 1.5 `PolicyOf` stays for the pending sign-in (`PendingSignIn`, `SecondFactor`); no other caller changes

## 2. Web: demand, refusal text, notice, requirer (D1, D2, D4, D5)

- [x] 2.1 `web/policy.go`: `func (h *handler) passkeyDemand(ctx context.Context, ret string) (auth.Demand, error)`: `h.demand(ctx, ret)`; when not governed, `Policy` = the default's with `RequireMFA` and `RequirePasskey` set false, `MFA` false. Keep `passkeyPolicy` for the pending step
- [x] 2.2 `web/pages.go` `renderLogin`: options from `h.passkeyDemand(ret)` → `LoginPasskeyOptions(d)`; when `d.TwoFactors()` set `v.PasskeyHint` (new `view` field, string) to `requirer(ret) + " requires two-step sign-in: use a passkey with its PIN or biometric, or sign in with your password."`
- [x] 2.3 `web/mfa.go` `passkeyLogin`: pass `h.passkeyDemand`; on `ErrWrongCode` the error text is `msgPasskeyFailed` followed by " " + the hint when the target's demand needs two factors (computed from `ret` only, never from the answer: D2); same text for every refusal of that target
- [x] 2.4 `web/pages.go` `loginForm` (GET only): when `st.cur != nil`, `!auth.HasPassword(st.cur.Session.AMR)`, `h.demand(ret)` is governed and `!d.Met(st.cur.Session)`: `v.Notice` = the D4 text — two-step text when `d.TwoFactors()` and some kind of `directory.ParseKinds(st.cur.Session.Passkeys)` taken with user verification (`key` → `key-uv`, `synced` → `synced-uv`; a small helper in `directory` beside `KindOf`) has `d.Policy.Use(…) == directory.UseSignIn`, else "… does not accept a sign-in with this passkey alone. Sign in again."; both start with `requirer(ret)`; session untouched
- [x] 2.5 `web/mfa.go` `requirer`: also "The administration" when `authorizeClient(ret) == oidc.AdminClientSlug` (D5); comment
- [x] 2.6 `web/templates/login.html`: `data-passkey-hint="{{.PasskeyHint}}"` on the passkey form when set (attribute-escaped by `html/template`); `web/static/passkey.js`: in `catch`, the text is "No passkey was used." + (" " + `form.dataset.passkeyHint` when present, else " Try again, or reload the page if this keeps happening."); no other script change, CSP unchanged
- [x] 2.7 Messages as constants beside `msgPasskeyFailed` in `web/pages.go`; no message logs the return target's query

## 3. Docs

- [x] 3.1 `docs/users/signing-in.md`, "When an application demands more": a row for "you signed in with a passkey without its PIN, and the application requires two-step sign-in": the sign-in page says so; use the passkey with its PIN or biometric, or the password; a security key without a PIN cannot sign in alone there (set a PIN on it, or use password + key)
- [x] 3.2 `docs/users/sign-in-policy.md`, "Which passkeys count": one paragraph: a kind "without PIN or biometrics" at Sign-in is one factor; where Require MFA (or Require passkey, or `acr_values=mfa`) applies, the passkey sign-in asks for the PIN or biometric, and a passkey that cannot give one must be used after the password. My profile is unaffected

## 4. Tests (written in this change)

- [x] 4.1 `auth`: table test of `verification` with `twoFactors` true/false for the passwordless ceremony (owner's table: `key`/`key-uv` sign-in → `preferred` without, `required` with; offer false where no UV kind may sign in)
- [x] 4.2 `auth` (`authtest` soft key): under a demand with `require_mfa`, `PasskeyLogin` with `uv=false` → `ErrWrongCode`, no session, `last_used_at` unchanged, a `signin.failure` event; with `uv=true` → session `hwk mfa` / `key-uv`; options sealed under a demand without MFA then the demand tightened, `uv=false` → refused; ungoverned demand (profile) with `uv=false` → session `hwk` / `key`; `acr_values=mfa`-style demand (`Demand.MFA`) → `required`
- [x] 4.3 `web` end-to-end, client: wiki with `require_mfa`, `passkey_key: sign-in`: `/oauth2/authorize` → `/login` whose passkey options carry `"userVerification":"required"` and whose form carries the hint; `POST /login/passkey` without UV → 401, no `Set-Cookie` of a session, body has the two-step text, no redirect to the authorization request; with UV → 303 to the request → 303 to the redirect URI with a code (no second `/login`)
- [x] 4.4 `web` one host, admin: default `require_mfa`, `passkey_key: sign-in`; profile sign-in without UV → `/admin/` → `/login?return=/admin/` → GET shows "The administration requires two-step sign-in" and options `required`; a refused passkey answer (no UV) there leaves the profile session valid (`/profile/` still served with the old cookie); passkey with UV there → `/admin/` served and the old cookie's session is gone; the same with password + second factor instead of the passkey → the old cookie's session is gone. Profile sign-in with UV → `/admin/` served directly
- [x] 4.5 `web` two hosts: `/login` with an `idp-admin` authorization request as return target and a session `hwk` / `key` → notice names "The administration"; the step-up page for an `idp-admin` request names "The administration"
- [x] 4.6 `web` step-up and forced sign-in: `/login/mfa?return=<wiki request with max_age>` with a session `hwk` / `key` → redirect `/login?return=…`; `/login` for a meeting session (`hwk mfa` / `key-uv`, i.e. after `prompt=login`) → no notice; `/login?return=/profile/` with `hwk` / `key` → no notice; a password session → no notice; wiki with `require_mfa`, `passkey_key: second-factor`, `passkey_key_uv: sign-in` and a session `hwk` / `key` → the two-step text (not "not accepted alone"); hr with `passkey_synced_uv: second-factor` and a session `hwk mfa` / `synced-uv` → "does not accept a sign-in with this passkey alone"
- [x] 4.7 Existing tests that call `LoginPasskeyOptions` / `PasskeyLogin` (`auth/verify_test.go`, `auth/events_test.go`, `auth/limits_test.go`, `auth/passkeyuse_test.go`, `auth/stepup_test.go`, `web/verify_test.go`, `web/mfa_test.go`; `grep -rn 'LoginPasskeyOptions\|PasskeyLogin(' backend/internal` finds every one) adapted to `Demand` / `DemandOf`; golden views unchanged except where the hint attribute is now present (update the affected golden files deliberately)
- [x] 4.8 `development/dev test` and `development/dev check` (and `ui-check`) pass — deferred to the round's final combined checks (2026-12-05) — done in the final combined checks (2026-12-05)

## 4b. Owner's answers (verification)

- [x] 4b.1 Hint and two-step notice end with neutral advice to set a PIN on a security key without one (`msgSetPIN`); refusal text and `data-passkey-hint` stay one text; web tests pin it
- [x] 4b.2 Admin UI: `policy-editor.ts` warns under "Which passkeys count" when a kind without UV is at Sign-in and two-step sign-in applies (effective values on a client, live while editing); `policy-editor.spec.ts`; admin-ui delta carries "Sign-in policy editing"
- [x] 4b.3 Docs: `docs/users/signing-in.md`, `docs/users/sign-in-policy.md`

## 5. Hand-check

- [x] 5.1 deferred: archived before this check (2026-12-05). Owner, in a browser on the local stack with the dev policies of the bug report: (a) wiki with the security key alone — with a PIN set: PIN asked, signed in to wiki; without a PIN: the browser fails or offers to set a PIN, the page shows the two-step text, no loop; (b) My profile with the key, then `/admin` — explained sign-in, then admin; with a PIN-protected key, `/admin` directly. Note the browser used and whether the key has a PIN (design Open questions); if a PIN-protected key skips its PIN at the profile sign-in, `/admin` must still end in one explained sign-in, not a loop (design D6)
