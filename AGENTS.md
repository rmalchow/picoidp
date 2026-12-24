# idp

A compact, lightweight identity provider: an OpenID Connect provider with its own internal directory
(folders, users, groups) and folder-based ACLs. One static Go binary on SQLite, PostgreSQL or MariaDB;
a server-rendered sign-in flow; two Angular apps (My profile, admin) embedded in the binary. Personal
project.

Successor of `~/Git/gitlab.rand0m.me/ruben/go/picoidp`, which never left the design stage. This one
stays small on purpose: when in doubt, leave it out.

## Layout and stack

```
backend/            Go module: cmd/idp (the one binary), internal/, migrations/<dialect>/, scripts/ (what CI runs)
frontend/           Angular workspace, two apps (profile, admin) on the pico-uikit npm package (the kit); built into backend/internal/spa/dist, embedded.
                    Also `reference`, the development-only shared-components page (`ng serve reference`, port 4440), never built into the apps
i18n/               every text the code shows, per language (README.md); the generator for the frontend apps is out until the catalogue is rebuilt
development/        local stack: `development/dev` is the entry point
deploy/             production Dockerfile, compose/{sqlite,postgres,mariadb}, helm/picoidp (chart)
docs/               development.md (local stack), proposals/ (shaping)
openspec/           specs and changes
```

- One binary, `backend/cmd/idp`. It serves the OIDC endpoints, the server-rendered sign-in flow
  (`/login`, `/login/code`, `/login/mfa`, `/login/enrol`, `/login/resume`, `/logout`, …; `html/template`, no framework,
  JavaScript only for passkeys, the recovery codes' copy button and the browser key of Remember me), the profile app under `/profile` with its self-service API `/api/me/…` (always on the
  base host), and the admin app under `/admin` with the admin API under the rest of `/api`.
- Persistence: GORM over three dialects, `sqlite` (pure Go, no cgo), `postgres`, `mysql` (MariaDB).
  Migrations are goose SQL files, one directory per dialect, kept in step: a migration is added to all
  three or to none. The store tests run against all three (`development/dev test`). Primary keys are
  UUIDs.
- Run everything through `development/dev` (`up`, `status`, `logs`, `test`, `check`, `ui-check`, …).
  `test` and `check` run `backend/scripts/*.sh`, `ui-check` runs `frontend/scripts/check.sh`, exactly
  what CI runs. Details: `docs/development.md`.
- Locally the issuer is https://www.test.acmealias.org, the admin app https://www.test.acmealias.org/admin
  (Traefik on :443, shared with the owner's other stacks, which never run at the same time). The domain
  is `BASE_DOMAIN` in `development/.env`; everything else derives from it.
- Images: own images go to `harbor.rand0m.me/public/`. Never use the owner's work registries
  (`harbor.infra.cvcl.services` etc.): this is a personal project.
- Reference code (read-only, never copy work branding or code verbatim): the OIDC behaviour was modelled
  on `~/Git/gitlab-mcww-automation.versioncontrol.io/automation/all/services/mcg-automation-idp`, the
  directory and ACL model on `…/services/mcg-automation-sso`, dev stack and layout on `../katalog`.

## Where truth lives

```
openspec/
  specs/<capability>/spec.md     CURRENT TRUTH. Rewritten in place, never appended to.
  changes/<change>/              In-flight changes: proposal.md, design.md, specs/ deltas, tasks.md
  changes/archive/               Landed changes, kept for provenance
docs/proposals/                  Shaping: broad designs before they become changes (no authority)
```

A spec changes only through an OpenSpec change carrying a delta, which replaces the old requirement
text on archive. Never hand-edit `openspec/specs/`: propose a change (`/opsx:propose`), then archive
it (`/opsx:archive`). Validate with `npx openspec validate --strict`.

## Shaping happens in `docs/proposals/`, before any change exists

An OpenSpec change is for work whose shape is already clear. While something is still being shaped
it lives in `docs/proposals/<name>/` as HTML (`index.html`, linking `../proposal.css`), so it can
carry diagrams and UI sketches. `docs/proposals/index.html` lists the active proposals; update it
when adding or archiving one.

```
docs/proposals/<name>/            index.html: goal, affected surface, proposed solution
        │                         changes.html: the split, dependencies, coverage
        │  shape is clear enough
        ▼
openspec/changes/<change>/        one or more changes split out of the proposal
        │  proposal fully covered by changes
        ▼
docs/proposals/archive/<name>/
```

Split along lines that make each change independently reviewable and archivable. A proposal
transitions **completely**: nothing in it may be left that no change carries. The split is written
first, in `changes.html` (from `docs/proposals/CHANGES-TEMPLATE.html`).

**Never read `docs/proposals/archive/`** unless the task is research into past proposals. A shaping
proposal carries no authority: don't cite a proposal for code work.

Proposal sections, in order (start from `docs/proposals/TEMPLATE.html`, bullets over paragraphs):
Goal · Affected components · New entities and API surfaces · Additional deployments · Integration
tasks · Proposed solution (the only section that may grow).

## Two registers: specs are terse, changes are verbose

**Spec deltas are normative and short.** State the general rule; never enumerate the particulars it
covers. Concrete instances go in scenarios; real exceptions are recorded as deviations.

**`proposal.md` and `design.md` are explanatory and verbose.** Explain every term of art inline the
first time it appears. Prefer a worked example with real paths, tables and values from this repo
over a definition. Record what was **rejected** and why. Length is not a fault here.

**Small changes are short.** A UI tweak or other small change with no new behaviour, data or endpoint
still needs a correct, complete spec delta (specs must always match the code), but its `proposal.md`
is a few lines and `design.md` is optional: only the decisions a reviewer would ask about.

## Working rules

- Implement changes in series, one at a time; each change gets an adversarial review pass before it
  is implemented. Exception, the fast lane for small UI-only changes: one agent implements and writes the
  short change, then an independent reviewer reads the diff and the spec delta, fixes what is wrong and
  archives. Several small tweaks may share one change. Behaviour, security, data or API changes always
  take the full lane (propose, review, implement, verify, archive).
- A tweaking round runs through one long-lived orchestrator: new items are queued to it as they come, and it
  hands each implementer and reviewer a precise, focused brief (the exact files, components, the wanted
  result and what not to touch) instead of the whole history.
- Never `git commit -a`; commit with explicit pathspecs. Push only when asked.
- Secrets live only in untracked files (`development/.env`, `development/traefik.env`), with
  committed `*.example` files. Never ask for secrets in chat; the owner fills those files.
- Security-relevant values are never logged: passwords, codes, tokens, secrets, keys, cookies.
- Compactness is a feature. A new dependency, table, setting or endpoint needs a reason a reviewer
  would accept; "might be useful" is not one.
