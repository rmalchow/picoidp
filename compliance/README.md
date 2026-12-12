# OpenID conformance: local dry run

A reproducible, unattended run of the [OpenID Foundation conformance suite](https://gitlab.com/openid/conformance-suite)
against a throwaway PicoIDP, before deciding whether to apply for certification. Nothing is
submitted anywhere; nothing here touches the development stack.

```sh
compliance/run.sh                # build HEAD, run the plans, summarise, tear down (about 15 minutes)
KEEP=1 compliance/run.sh         # leave it up; browse https://localhost.emobix.co.uk:8443/plans.html
PKCE_SHIM=1 compliance/run.sh    # diagnostic: what fails once PKCE is out of the way (see below)
REF=v0.6.1 compliance/run.sh     # another commit
```

Needs Docker with Compose and `openssl`. Results land in `out/<date>-<time>/` (gitignored):
`summary.txt` (per plan and module: result, and counts of SUCCESS / WARNING / FAILURE / REVIEW log
entries, with each non-success line), `summary.json`, `run.log` (the runner), `idp.log`, and per
plan the suite's JSON export and HTML export (`*.html.zip`). The exports contain the run's client
secrets and test password: they are only valid for that throwaway instance.

## How it works

| Piece | What |
|---|---|
| `compose.yml` | Project `idp-compliance`, its own network and volumes. The suite: upstream's prebuilt images at tag `release-v5.3.5` (`server`, `nginx`, `mongodb`, as upstream's `docker-compose-prebuilt.yml`, dev profile: no sign-in to the suite). PicoIDP built from `out/src` (a `git archive` of `REF`, so work in progress in the tree never reaches the image), SQLite in a volume. `op`: Caddy terminating TLS for the issuer. `mailpit` for the first sign-in codes. `runner`: Python with upstream's `run-test-plan.py` at the same commit. Only published port: the suite UI on `127.0.0.1:8443`. |
| TLS and names | The issuer is `https://idp.compliance.test`, a network alias of Caddy with its self-signed `tls internal` certificate. The suite's back-channel client and its scripted browser (HtmlUnit, inside `server`) both accept self-signed certificates, so nothing needs a trust store. The suite keeps its own base URL `https://localhost.emobix.co.uk:8443`: publicly that name resolves to 127.0.0.1 (your browser), and inside the network it is an alias of `nginx` (the scripted browser following redirects to the suite's callbacks). |
| `provision.py` | Through PicoIDP's own admin API, as an operator would: the bootstrap admin (`IDP_BOOTSTRAP_ADMIN_*`) signs in with the code mailed to mailpit and sets a password; creates user `tester` and two confidential clients `conformance-client`, `conformance-client2` (redirect URI `<suite>/test/a/picoidp/callback`, post-logout URI `…/post_logout_redirect`, implicit consent, **Require PKCE** off, admitting the root folder); `tester` signs in once by mailed code and sets a password. The instance is configured with no second factor (`IDP_SETTING_SECOND_FACTOR_REQUIRED=false`, methods `none`, and the admin app's break-glass `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`). Secrets: pepper and key encryption key generated per run into `out/idp.env`; client secrets and the password only in `out/run/plans/`. |
| `plans/picoidp.json` | The plan configuration template (one for all plans): discovery URL, `client`/`client2`, `login_hint`, and the `browser` script: on `/login` type the username and press Continue, on `/login/password` type the password and press Sign in, then wait for the suite's callback page; on `/oauth2/logout` press Sign out if asked, then expect the post-logout redirect. Steps are optional where PicoIDP may skip the page (an existing session, `prompt=none`). `x-snapshots` lists the modules where PicoIDP rightly shows a page of its own (an invalid redirect or sign-out link, the sign-in page again for `prompt=login` and `max_age`, the page after a sign-out without redirect): `provision.py` turns it into per-module `override` browser scripts that hand that page to the suite as the requested screenshot (`update-image-placeholder-optional`, as upstream's own CI does). Such modules end in REVIEW: a human still judges the page. Also a third client for the `client_secret_post` module. |
| `run.sh` | Clean start (`down -v`), export, build, up, provision, `run-test-plan.py` per plan (alias `picoidp`, so modules run one after another) with a minute's pause between plans, `summary.py`, tear down unless `KEEP=1`. The pause: PicoIDP takes at most 30 sign-in starts per minute from one client address (`NameRate` in `backend/internal/auth/signin.go`), and every module signs in from the suite's one address; back to back, the logout plan ran into "Too many attempts". |
| `pkce_shim.py` | Only with `PKCE_SHIM=1`: a pass-through proxy between Caddy and the idp that adds a fixed PKCE challenge to authorization requests without one and the matching verifier to code exchanges. Before `oidc-conformance` PicoIDP required PKCE of every client and the OpenID Connect plans never send it; now the conformance clients are provisioned with **Require PKCE** off, so the shim is only of use to test a client that keeps PKCE required. It is never a basis for certification. |

Plans run: `oidcc-basic-certification-test-plan` (static client, discovery, client_secret_basic,
code), `oidcc-config-certification-test-plan`, and `oidcc-rp-initiated-logout-certification-test-plan`
(PicoIDP publishes `end_session_endpoint`). Not run: form post (discovery lists only
`response_modes_supported: ["query"]`), implicit and hybrid (only `code`), dynamic registration (none),
front- and back-channel logout (not supported).

## From here to certification

- **Self-certification.** The implementer runs the plans on the hosted suite
  (https://www.certification.openid.net, signing in with a Google or GitLab account), not on a
  local instance: the submission names that suite and its version. Per profile, "Publish for
  certification" yields a zip of the logs; the package is that zip plus a signed Certification of
  Conformance, submitted with the fee. No FAILED or INTERRUPTED module is allowed; warnings are
  acceptable. Some modules end in REVIEW and need a screenshot uploaded in the suite (typically
  error pages the OP must show instead of redirecting, and pages it must show again for
  `prompt=login` or `max_age`). Full logs are published: revoke the clients and keys used afterwards.
  See https://openid.net/certification/connect_op_testing/ and
  https://openid.net/certification/how-to-submit-your-certification-request/.
- **Profiles.** The plans map to the profiles Basic OP, Config OP and RP-Initiated Logout OP.
- **Fees.** $700 per deployment for OpenID Foundation members, $3,500 for non-members; open-source
  implementations may be eligible for a waiver under the foundation's open source project
  certification policy (https://openid.net/certification/fees/). Check the policy's conditions
  before applying.
- **The hosted run** needs PicoIDP reachable from the internet over HTTPS with a real certificate,
  a test user with a password and no second factor, and the two clients registered with the hosted
  suite's redirect URIs (`https://www.certification.openid.net/test/a/<alias>/callback`, and
  `…/post_logout_redirect`). The same `plans/picoidp.json` browser script works there.

## Results (run of 2026-12-12, after `userinfo-hardening`)

The plain run (no shim), with the conformance clients set to not require PKCE, has **no FAILED
module**: Basic OP 23 PASSED, 4 WARNING, 4 REVIEW, 4 SKIPPED (the `address`, `phone` and "all" scope
modules, scopes PicoIDP does not offer, and the unsigned request object module, request objects not
being supported); Config OP PASSED; RP-Initiated
Logout OP 3 PASSED, 8 REVIEW. The four earlier failures were fixed by the `oidc-conformance` change:
PKCE per client ("Require PKCE", off only for confidential clients), `POST /oauth2/authorize`,
`acr_values` as a preference, and a confirmed sign-out for a logout request naming no client. Two
warnings were fixed by `userinfo-hardening`: the access token in the userinfo POST body
(`oidcc-userinfo-post-body`) and the access token refused at userinfo once its code is reused
(`oidcc-codereuse-30seconds`).

- **REVIEW** (a screenshot a human judges, by design): the error pages for a missing response type,
  an unregistered redirect URI (twice), an unregistered or altered post-logout URI, an invalid or
  missing ID token hint; the second sign-in page for `prompt=login` and `max_age=1`; the signed-out
  page ("You have been signed out.") for logout without parameters, without post-logout URI and with
  only `state`.
- **Warnings** (acceptable for certification, kept by decision): `email` in the ID token for
  `scope=email` (`oidcc-scope-email`, `oidcc-alternate-happy-flow`), `name` missing from userinfo when
  requested through `claims` (`oidcc-claims-essential`; the parameter is not supported), userinfo
  without every claim of the `profile` scope (`oidcc-scope-profile`: PicoIDP sends the ones it has
  data for, `locale` and `updated_at` included, not `gender`, `birthdate`, `website` and the like).
- Throttle: 30 sign-in starts per minute per client address can also slow a run on the hosted suite.
- Setup limits: results come from a commit (`REF`), not uncommitted work; consent pages are skipped
  through implicit consent; the instance runs without any second factor.
