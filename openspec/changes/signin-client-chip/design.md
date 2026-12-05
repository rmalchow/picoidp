## Context

### What the sign-in card looks like today

Every server-rendered page of the sign-in flow is one Go `html/template` page set: the shared frame
`backend/internal/web/templates/layout.html` plus one content template (`login.html`, `mfa.html`,
`email.html`, `signup.html`, `signup-confirm.html`, `notice.html`, …), styled only by
`backend/internal/web/static/idp.css`. There is no Angular on these pages and no script except
`passkey.js` on the sign-in and second-factor pages. The frame renders:

```html
<header class="top"><a class="brand" …><!-- theme logo, or the built-in PicoIDP logo --></a></header>
<main class="card">
  <!-- "messages" block: an error or notice line, if any -->
  <!-- "content" block, e.g. login.html: -->
  <h1>Sign in to ACME</h1>
  <p class="lede message">Use your company account.</p>
  <form method="post" action="/login">…</form>
</main>
```

The `.card` has `padding: var(--space-6)` (2rem) all round, and `var(--space-5) var(--space-4)`
(1.5rem top/bottom, 1rem left/right) below 30rem of viewport width; `border-radius: var(--radius-l)`
(12px); background `var(--color-surface)` (white, `#161a20` in the dark scheme).

### How a page knows which application it is for

There is no server-side "flow" object. The flow is the **return target**: a host-relative path the
browser goes back to after signing in, checked by `safeReturn` (`web/returnto.go`) to be a path on the
idp's own origin. When an application starts a sign-in, `/oauth2/authorize` (`web/oidc.go` →
`oidc.Service.Authorize`) validates the request and, if a sign-in is needed, redirects to

```
/login?return=%2Foauth2%2Fauthorize%3Fclient_id%3Djellyfin%26code_challenge%3D…%26redirect_uri%3Dhttps%253A%252F%252Fjellyfin.example%252Fsso%252Fcb%26…
```

i.e. `return` = the canonical authorization request (`/oauth2/authorize?client_id=jellyfin&…`). From
then on, each page carries that return target in one of these ways (read off the handlers):

| Page | Handler | Where the return target comes from |
|---|---|---|
| `GET /login`, `POST /login` (failure re-render), `POST /login/passkey` (failure) | `pages.go` `loginForm`, `login`; `renderLogin` | the `return` query or form field |
| `/login/mfa`, the second factor after the password | `mfa.go` `renderMFA` | the **pending sign-in** (`auth.Pending.Return`), named by the `__Host-idp_mfa` cookie, stored when the password was accepted |
| `/login/mfa?return=…`, the **step-up** of an existing session | `mfa.go` `renderStepUp` | the `return` query, through `safeReturn` |
| `/login/email`, the email-verification gate | `verify.go` `renderEmail` | the **pending verification** (`auth.PendingVerify.Return`), cookie `__Host-idp_verify` |
| `/login/email/verify?token=…`, the page the verification email's link opens | `verify.go` `emailVerifyForm` | nothing: the token only; often opened on another device |
| `/signup?return=…` | `signup.go` `signupForm`, `signup` | the `return` query or form field |
| `/signup/verify?token=…`, the pages the sign-up email's link opens | `signup.go` `signupOutcome` | the **pending sign-up**'s stored return (`auth.SignUpResult.Return`), put into `view.Return` |
| `/oauth2/authorize` itself (the "no access to Jellyfin" and "Jellyfin requires two-step sign-in" pages, and "This sign-in link is invalid") | `oidc.go` `authorize` | the request itself |
| `/password/forgot`, `/password/reset?token=…` | `pages.go` | nothing: the sign-in page links `/password/forgot` without `return` |
| `/logout`, `/oauth2/logout` | `pages.go`, `oidc.go` `rpLogout` | not a sign-in |
| the error page (500) | `fail`, `view.builtin` | nothing, by design |

A **consent** page does not exist: the oidc spec says "There SHALL be no consent step".

This table already exists in code, as the function that picks a page's theme: `pageClient(r, v)` in
`web/theme.go` walks exactly these cases and returns the `client_id` of the return target
(`authorizeClient(ret)`), or the authorize request's own `client_id`. The theming spec's requirement
*Theme of a page* states the same rule normatively.

### What "validated" means here, and why theming does not need it

`pageClient` takes the `client_id` from the return target **without checking it**. For a theme that is
harmless: the worst a crafted link `/login?return=/oauth2/authorize?client_id=payroll` can do is make
the page look like Payroll's sign-in. The band is different: it *says* "Signing in to Payroll". If the
band trusted the same unchecked value, anyone could mail a link that announces one application while
the request behind it goes elsewhere, or nowhere.

The authorization endpoint itself has a precise notion of "this request identifies a client", step 1
of `oidc.Service.Authorize` (`backend/internal/oidc/authorize.go`):

```go
// 1. Client and redirect URI: until both are known good, never redirect.
c, err := s.Client(ctx, q.Get("client_id"))          // directory client by slug, or the built-in admin client
…
if r.redirectURI == "" || !slices.Contains(c.RedirectURIs, r.redirectURI) {
    return Result{Outcome: Invalid}, nil
}
```

Once step 1 passes, whatever else is wrong with the request, the browser will end up at that client's
registered redirect URI (with a code, or with an `error`). So a band shown only after step 1 passes
tells the truth: *after this page, you go to Jellyfin*.

### The chip in the apps

The apps name a client with the admin app's chip (`frontend/projects/admin/src/app/chip.ts`), whose
icon is the kit's `<idp-app-logo>` (`frontend/projects/kit/src/app-logo.ts`):

- a round disc, `--app-logo-size` (2.5rem in the apps), `border: 1px solid var(--color-border)`,
  `overflow: hidden`; the image `alt=""`, `object-fit: cover`;
- without a logo: class `none`, no border, background `var(--color-surface-hover)` (kit token: `#eceef2`
  light, `#232932` dark), the icon `app` in `var(--color-text-muted)` at 55% of the disc;
- the icon `app` is Lucide's `plug` (`frontend/projects/kit/src/icons.ts`: `app: Plug`), Lucide 1.70.0,
  ISC licence.

### The owner's mock-up

`/home/rm/Desktop/signin-client-chip.html` (variant "Left"; not in the repository) is the current
`idp.css` plus a few mock rules. It shows the band as the first child of `.card`, pulled out to the
card's edges with negative margins, a 2rem disc, the name in weight 600, a visually hidden
"Signing in to ", a 1px `--color-border` line below, background transparent, `justify-content` left
(the mock's "Centre" and "Right" toggles were the alternatives the owner looked at and dropped). Its
generic disc uses a four-squares glyph and `--color-border` as the disc colour; see Decision 7 for why
the implementation uses the kit's plug and disc colour instead.

## Goals / Non-Goals

**Goals:**

- Name the client, with its logo, on every page of a sign-in flow that belongs to a validated
  authorization request; never on any other page.
- Look like the apps' chip, in CSS, without Angular.
- Change nothing about theming, the pages' security headers, or the flow itself.

**Non-Goals:**

- No band in the instance default theme's preview (Settings › Theming). A **client's** theme preview
  does show it (Decision 10, an owner decision taken during review).
- No change to the texts that already name the client ("You have no access to Jellyfin", "This
  application requires a passkey").
- No new endpoint, table, setting or dependency.

## Decisions

### Decision 1: Which pages show the band: those whose theme rule finds an authorization request

**Rule:** a page shows the band when, under the rule that picks its theme, it belongs to an
authorization request (the request itself on `/oauth2/authorize`, otherwise a return target whose path
is `/oauth2/authorize`), and that request passes step 1 of the authorization endpoint (Decision 2) at
the moment the page is rendered. Sign-out pages are excluded even though they can belong to a client
for theming: they are not a sign-in.

Per page, with the reason:

| Page | Band | Why |
|---|---|---|
| `/login` with a `return` that is an authorization request | **yes** | the flow's first page |
| `/login` re-rendered after a wrong password, `/login/passkey` failure | **yes** | same `return` in the form |
| `/login` with no `return`, or `return=/profile/`, `return=/admin/` | no | no authorization request: signing in to My profile or the admin app |
| `/login/mfa`, second factor after the password | **yes** | the pending sign-in's return target |
| `/login/mfa?return=…`, step-up | **yes** | the request being stepped up for |
| `/login/email`, email-verification gate | **yes** | the pending verification's return target |
| `/login/email/verify?token=…` | no | carries no return target (token only); often on another device; theming gives it the default theme for the same reason |
| `/signup?return=…` | **yes** | the sign-up continues into the client |
| `/signup/verify?token=…` (confirm, "taken", awaiting approval, …) | **yes** | the pending sign-up's stored return target; on success it redirects there |
| notice pages rendered on `/login`, `/signup`, `/signup/verify` (throttled sign-in, awaiting approval, "check your email", sign-up closed, "an account exists") | **yes** | the band is in `layout.html`, outside the notice page's own `messages` block, so the same rule applies |
| the "too many attempts" notice on `/login/mfa` and `/login/email` | no | `h.throttled` renders a bare `notice` view: no `v.MFA`, no `v.Verify`, no `return` on these paths. The theme falls back to the default there for the same reason; band and theme stay in step, and a throttle notice is no place to add flow data |
| `/oauth2/authorize`: "no access to Jellyfin", "Jellyfin requires two-step sign-in" | **yes** | the request itself; step 1 passed |
| `/oauth2/authorize`: "This sign-in link is invalid" | no | step 1 failed; that is why the page exists |
| `/password/forgot`, `/password/reset` | no | not linked with a return target; the reset is finished from an email link |
| `/logout`, `/oauth2/logout` | no | sign-out |
| the error page (internal error) | no | built-in look, nothing looked up |
| the admin app's one-host gate notice, `/attributions` | no | not a sign-in flow |

Mechanically: a function next to `pageClient` in `web/theme.go`, say `pageRequest(r, v) string`,
returns the authorization request a page belongs to ("" for none) by the same switch: `v.builtin` → "";
path `/oauth2/logout` → ""; `v.MFA` → `v.MFA.Return`; `v.Verify` → `v.Verify.Return`; path
`/oauth2/authorize` → `"/oauth2/authorize?" + r.URL.RawQuery`; paths `/login`, `/login/passkey`,
`/signup` → `safeReturn(r.FormValue("return"))`; path `/signup/verify` → `v.Return`; else "". Only a
result whose path is `/oauth2/authorize` (checked as `authorizeClient` checks it) counts.
`pageClient` is left as it is: theming keeps its own, unvalidated, rule. The step-up needs no case of
its own: `renderStepUp` puts the target into `v.MFA.Return` too.

**The spec states the rule without pointing at the theme rule** (review change). The first draft of the
requirement said "when, under the rule that picks a page's theme, it belongs to an authorization
request". That made the band's requirement depend on the wording of `theming` *Theme of a page*, which
also says "The client SHALL serve only to pick the theme": a reader could take the band as a breach of
that sentence. It is not (the band does not use the theme's unvalidated client, it does its own
lookup), but the spec should not need this paragraph to be read correctly. The requirement now says
"a page of the sign-in flow that continues an authorization request, being that request on
`/oauth2/authorize` or carrying it as its return target", and the scenarios name the pages. The code
still keeps `pageRequest` beside `pageClient`, as above.

**Rejected:**

- *Show the band wherever `pageClient` finds a client.* Would put it on the sign-out confirmation
  (which is themed for the client) and would trust an unchecked `client_id` (Decision 2).
- *Carry the band's data explicitly from each handler* (a field set in `loginForm`, `renderMFA`, …).
  Ten call sites to keep in step, against one function beside the theme rule that already enumerates
  them. The theme rule and the band rule should read side by side.
- *Leave notice pages out.* The notice pages inside a flow are part of it ("Your account awaits
  approval" while signing in to Jellyfin); excluding them needs a special case in the frame for no
  gain.

### Decision 2: Validation reuses step 1 of the authorization endpoint

`oidc.Service` gets an exported method holding today's step 1, which `Authorize` itself then calls:

```go
// Identify finds the client and redirect URI of an authorization request: ok when client_id names a
// client (the built-in admin client included) and redirect_uri is one of its registered redirect URIs,
// compared exactly. Nothing else of the request is checked.
func (s *Service) Identify(ctx context.Context, q url.Values) (c directory.Client, ok bool, err error)
```

The page side parses the request found by Decision 1 (`url.Parse(ret).Query()`), calls `Identify`, and
shows the band only for `ok`. `ErrNotFound` is `ok == false`; any other error is logged
(`"client band not read"`, with the error only: never the return target or its query, which carry
`state`, `nonce` and `code_challenge`) and the page is served without a band, as `signupLink` does with sign-up
settings: a band is a courtesy, never a reason to fail the sign-in page. `h.oidc == nil` (a binary run
without the OIDC service, as some tests do) means no band.

Worked example, three links for the client `jellyfin` whose only redirect URI is
`https://jellyfin.example/sso/cb`:

| `return` | `Identify` | Theme | Band |
|---|---|---|---|
| `/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb&…` | ok | jellyfin's | **Jellyfin** |
| `/oauth2/authorize?client_id=jellyfin&redirect_uri=https://evil.example/cb` | not ok | jellyfin's (theme rule unchanged) | none |
| `/oauth2/authorize?client_id=payroll` (no such client) | not ok | default | none |

The check runs at render time on every page, not once at `/oauth2/authorize`: a client deleted, or a
redirect URI removed, while someone sits on the second-factor page makes the band disappear on the next
page, matching what `/oauth2/authorize` will then answer.

**Rejected:**

- *Trust `client_id` as theming does.* See Context: the band makes a claim, the theme does not.
- *Run the whole of `Authorize`.* It decides about sessions, policies and the gate and may issue a
  code; the band needs only "which client, and will the browser end up there".
- *Check in the web package by hand* (`h.dir.ClientBySlug` plus `slices.Contains`). Would miss the
  built-in admin client's special lookup and duplicate a protocol rule; `web/oidc.go` says "every
  protocol decision is oidc's".
- *Seal the validated client into the flow* (a signed `return`, or a field in the pending records).
  Would change the return-target format that the step-up, sign-up and email links all rely on, for a
  check that costs one indexed lookup.

### Decision 3: The built-in admin client shows no band

When `IDP_ADMIN_URL` is set, the admin app lives on its own host and signs in like any application,
through `/oauth2/authorize?client_id=idp-admin&redirect_uri=<admin host>/login/callback`. `Identify`
would pass it (`oidc.Service.Client` returns the built-in client, display name `Administration`, no
logo). The band is suppressed for it (`c.ID == directory.AdminClientID`).

Why nothing rather than a fixed "Administration" band:

- **Consistency between the two set-ups.** Without `IDP_ADMIN_URL` the admin app's sign-in is
  `/login?return=/admin/`, no authorization request, so no band can appear. A band only on the
  two-host set-up would make the same sign-in look different depending on a deployment setting.
- **Theming already treats it this way.** The admin client has no theme of its own (`PageSettings`
  excludes `AdminClientID`); its pages show the default look.
- **The pages already say it where it matters.** The step-up says "The administration requires …"
  (`requirer` in `mfa.go`).
- A fixed band would be a generic disc and the word "Administration": little information, and the
  only band whose content is not admin-entered data.

### Decision 4: What the band shows, and where it comes from

- **Name**: `directory.Client.Name`, the display name (at most 128 characters, `directory.MaxName`).
- **Logo**: `clientLogoURL(c.ID, c.Logo)` (`web/applogo.go`), the same host-relative URL My apps uses:
  `/static/app-logos/jellyfin.svg` for a built-in logo, `/client-logos/3f2a…?v=1c9e…` for an upload,
  nil for none. Both are served on the base host, which is where the sign-in pages are.

The view (`web/web.go`) gets one field filled by `render`, next to `Theme`:

```go
Client *clientBand // the band at the top of the card, nil for none (filled by render)

type clientBand struct {
    Lead string // the visually hidden words before the name (Decision 5)
    Name string
    Logo string // host-relative logo URL, "" for the generic icon
}
```

The **theme's logo** is untouched: it stays in `<header class="top">` and comes from
`mergedTheme.logoURL()` (`/theme/{key}/logo?v=…`). The two never substitute for each other. A client
whose theme logo and client logo are the same picture shows it twice, once as the operator's header
and once in the band; that is accepted, since one says *who runs the sign-in* and the other *what it is
for*.

### Decision 5: Markup and what a screen reader hears

In `layout.html`, the first thing inside `<main class="card">`, before the `messages` block (so an
error line sits below the band, not above it):

```html
{{- with .Client}}
<p class="client-band"><span class="client-logo{{if not .Logo}} none{{end}}" aria-hidden="true">{{if .Logo}}<img src="{{.Logo}}" alt="">{{else}}<svg …plug…></svg>{{end}}</span><span class="client-name"><span class="visually-hidden">{{.Lead}}</span> {{.Name}}</span></p>
{{- end}}
```

Rendered for Jellyfin, before and after:

```html
<!-- before -->
<main class="card">
<h1>Sign in to ACME</h1>

<!-- after -->
<main class="card">
<p class="client-band"><span class="client-logo" aria-hidden="true"><img src="/static/app-logos/jellyfin.svg" alt=""></span><span class="client-name"><span class="visually-hidden">Signing in to</span> Jellyfin</span></p>
<h1>Sign in to ACME</h1>
```

- **Announcement.** The disc is `aria-hidden` and the image has `alt=""` (the name follows, so the
  picture adds nothing for a screen reader). The paragraph's text is "Signing in to Jellyfin": reading
  the page from the top, a screen reader says "Signing in to Jellyfin", then "heading level 1, Sign in
  to ACME". Some readers (VoiceOver in particular) may stop between a visually hidden span and the
  following text and read "Signing in to", "Jellyfin" as two items; the words and order are the same.
  A user jumping straight to the first heading skips the band; that is acceptable: the band is context,
  the heading is the task.
- **The words, per page** (owner decision during review). On the sign-up pages, every page rendered
  on `/signup` and `/signup/verify` (the form, "check your email", the confirmation, "taken", awaiting
  approval, "an account exists"), the hidden words are **"Creating an account for"**; on every other
  page **"Signing in to"**. `clientBand` picks `Lead` by `strings.HasPrefix(r.URL.Path, "/signup")`;
  the template has no condition. The first draft kept one wording everywhere and left this as an open
  question; the owner chose the split, since "Signing in to Jellyfin" read on a sign-up form describes
  the wrong task. Rejected: a third wording for the sign-up notice that only says "an account exists,
  sign in": it is still a page of the sign-up, and its link leads to `/login`, where the words change.
- **The space.** The space between "Signing in to" and the name sits *outside* the hidden span. Inside
  it, at the end of an absolutely positioned element, some browsers drop it from the accessible text
  ("Signing in toJellyfin"). Outside, it is ordinary text; visually it is the first character of the
  line in `.client-name`, and CSS removes collapsible white space at the start of a line, so the name
  stays flush with the disc.
- **Escaping.** `{{.Name}}` is text content and `{{.Logo}}` a `src` attribute: `html/template` escapes
  both contextually. A client named `<b>Wiki</b>` shows those characters literally. The logo URL is
  built by the idp from a built-in name (one of a fixed set, checked when stored) or a UUID and a hex
  digest; it is never admin-typed text.
- **Not a link.** Linking to the application (its launch URL) would invite leaving the sign-in
  half-done; the owner asked for none.
- **A `<p>`**, not a `<div>`: one paragraph of text with a decorative picture, and it reads as a unit in
  a screen reader's paragraph navigation. Not a landmark, not a heading.
- **`.visually-hidden`** is new in `idp.css` (the apps' class of the same name), the usual clip
  pattern: `position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden;
  clip-path: inset(50%); white-space: nowrap; border: 0`.

### Decision 6: The CSS: flush, white, divider, left

Added to `idp.css` (a sketch, numbers final):

```css
.card {
  --card-pad-y: var(--space-6);
  --card-pad-x: var(--space-6);
  padding: var(--card-pad-y) var(--card-pad-x);           /* replaces padding: var(--space-6) */
}
@media (max-width: 30rem) {
  .card { --card-pad-y: var(--space-5); --card-pad-x: var(--space-4); }   /* replaces the padding line */
}

/* The client band (signin-client-chip design.md Decisions 5, 6) */
.client-band {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: var(--space-3);
  margin: calc(-1 * var(--card-pad-y)) calc(-1 * var(--card-pad-x)) var(--space-5);
  padding: var(--space-3) var(--card-pad-x);
  border-bottom: 1px solid var(--color-border);
  color: var(--color-text);
  font-weight: 600;
}
.client-logo {
  flex: none;
  display: inline-flex; align-items: center; justify-content: center;
  width: 2rem; height: 2rem;
  border-radius: 50%; overflow: hidden;
  border: 1px solid var(--color-border);
}
.client-logo img { display: block; width: 100%; height: 100%; object-fit: cover; }
.client-logo.none { border: none; background: var(--color-surface-hover); color: var(--color-text-muted); }
.client-logo.none svg { width: 55%; height: 55%; }
.client-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
```

plus the token `--color-surface-hover` (`#eceef2` light, `#232932` dark, the kit's values) in `:root`
and its dark block.

- **Flush with the top and sides.** The band's negative margins cancel the card's padding, which is
  why the padding becomes two custom properties: the narrow-screen rule changes the properties, and the
  band follows without a second media query. (The mock-up used one `--pad` for both axes; the real
  narrow card has 1.5rem top and 1rem sides, so one value would leave the band 0.5rem off the top
  edge on phones.) The left padding of the band equals the card's, so the disc's left edge lines up with
  the heading and the input fields.
- **Clipped to the radius, without `overflow: hidden` on the card.** The band has no background of its
  own (it is the card's white), so at the two rounded top corners there is nothing to clip; the only
  thing it draws is the divider, 3.5rem below the top edge, far from the 12px corners. `overflow:
  hidden` on `.card` was in the mock and is left out: it would also cut off focus rings and anything a
  future rule lets overhang the card, for no visible effect.
- **Top padding.** The card's own top padding is absorbed by the band; the band's `--space-3`
  (0.75rem) above and below the 2rem disc make it 3.5rem tall plus the 1px line. Below the line, the
  usual `--space-5` gap (1.5rem, the same as between header and card) to the heading or the message.
- **Left alignment is one value.** `justify-content: flex-start`, nothing else depends on it.
- **Narrow screens.** The disc is `flex: none`; `.client-name` has `min-width: 0` so the flex item may
  shrink below its text width, and the ellipsis cuts a long name on one line. The band never wraps and
  never grows taller.
- **Dark scheme.** Every colour is a token that already switches: `--color-border` for the line and
  the disc's ring, `--color-text` for the name, `--color-surface-hover` and `--color-text-muted` for the
  generic disc. A built-in logo keeps its white disc (it is part of the logo file), as in the apps.
- **Theming.** A client theme sets `--accent`, a background image and, through `body.accent`,
  `--color-primary`, `--color-link` and their shades. The band uses none of them: no accent on the
  name, no tinted background, no accent ring. Reasons: the band identifies the application, the accent
  belongs to the operator's look; an accent-coloured name would look like a link, which it is not; and
  the theme's contrast guarantees (`theming` *Accent contrast*) would have to be extended to a new use.
  A background image is behind the card, not in it, so it never shows through the band.
- **Notice pages.** `.notice { text-align: center }` applies inside the `messages` block only; the band
  is outside it and stays left-aligned above the centred notice.

### Decision 7: The generic icon is the kit's plug, inline; Lucide's licence moves onto the attributions page

The sign-in pages already draw one icon inline: the built-in PicoIDP logo, an `<svg … aria-hidden="true"
focusable="false">` in `layout.html`. The generic application icon is drawn the same way, with Lucide
1.70.0's `plug` paths copied verbatim from `frontend/node_modules/lucide/dist/esm/icons/plug.mjs` and
Lucide's default attributes:

```html
<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"
  stroke-linejoin="round" focusable="false"><path d="M12 22v-5"/><path d="M15 8V2"/>
  <path d="M17 8a1 1 0 0 1 1 1v4a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V9a1 1 0 0 1 1-1z"/><path d="M9 8V2"/></svg>
```

with a template comment naming the source and version.

The attributions page (`web/templates/attributions.html`, section "UI icons") today says: "Lucide, ISC
licence; its text is in the web apps' package lists below." With this change the binary carries a
Lucide icon outside the apps, and a binary built without the apps carries it with no package list at
all. ISC asks that "the above copyright notice and this permission notice appear in all copies". The
section therefore carries Lucide's licence text itself, in a `<details>` like the font's OFL text,
copied from `frontend/node_modules/lucide/LICENSE` (the ISC part; `plug` is not among the icons that
file lists as derived from Feather under MIT) into `backend/internal/web/static/lucide-ISC.txt`,
embedded like `roboto-condensed-OFL.txt`. The *Attributions page* requirement in `platform` changes
from "the fonts with their licence text; the UI icons" to both with their licence texts.

**Rejected:**

- *The mock-up's four-squares glyph.* That is Lucide's `layout-grid`, so no licence difference, and it
  is not the icon the apps use for "an application without a logo"; the sign-in pages should show what
  My apps and the admin chips show.
- *A static file* (`/static/app.svg`) loaded as `<img>`. Another embed and route for 300 bytes, and it
  could not use `currentColor`, so the muted colour would have to be baked in per scheme.
- *A CSS `mask-image` with a `data:` URL.* The pages' CSP has `img-src 'self'`, which governs CSS
  images too; `data:` would need a CSP change.
- *An own-drawn glyph to avoid the licence line.* The licence duty is a paragraph on a page that
  already exists; a second, slightly different "application" icon would be a visible inconsistency.
- *The mock-up's disc colour `--color-border`.* One step darker than the kit's
  `--color-surface-hover`; the kit is the reference for the chip look, and the token is added under its
  kit name.

### Decision 8: Security and headers

- **Admin-controlled data, escaped.** Name and logo are set by administrators with `write` on the
  client. The name is template text; the logo is an `<img src>` (Decision 5).
- **Same-origin images only.** Both logo URLs are host-relative and served by the idp:
  `/static/app-logos/{name}.svg` (CSP `default-src 'none'; img-src data:; sandbox`) and
  `/client-logos/{id}` (`default-src 'none'; sandbox`), each with `nosniff` and
  `Cross-Origin-Resource-Policy: same-origin`. An SVG loaded through `<img>` runs no script anyway.
- **The pages' CSP is unchanged.** `csp` in `web/web.go` is `default-src 'none'; style-src 'self';
  img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'`; `img-src 'self'` covers both
  logo paths; the plug is inline SVG markup, which CSP does not restrict; no inline style is added.
- **No new information disclosed.** The band appears only for a request that already names a client
  and one of its registered redirect URIs, i.e. for someone who already knows both. **Decided: a
  client's display name and logo are public** to anyone holding a valid authorization request for it
  (logo files are public already, `oidc` *Client logo files*; the "no access to Jellyfin" page prints
  the name). A `client_id` that does not validate shows nothing, so the band cannot be used to probe
  which client ids exist beyond what `/oauth2/authorize`'s own error page already tells.
- **No new oracle.** The page already looks up the unvalidated `client_id` of every return target for
  its theme (`PageSettings`, by slug), so a timing difference between an existing and an unknown
  client id exists today, and a client with its own theme is visibly told apart. `Identify` is one more
  lookup by the same slug; it adds nothing an attacker could not already measure, and the slug is in
  every authorize link the client's users click.
- **A link someone else sends.** Anyone can mail `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…`:
  redirect URIs are in every authorize link, so they are not secret. The band then says "Jellyfin",
  and that is **true**: after signing in, the browser goes to Jellyfin's registered redirect URI, which
  the sender does not control, and Jellyfin refuses an answer to a request it did not start (its
  `state` check). The band names the *destination*, not the sender's honesty; it adds nothing to what
  the theme (which follows even an unvalidated `client_id`) already shows on such a link today. What
  the band does stop is the misleading case: a link naming Jellyfin with a foreign redirect URI, or a
  made-up client, shows no band.
- **The name is administrator-chosen.** Anyone with `write` on a client (folder ACLs can grant that
  below the root) can name it "Payroll" and give it Payroll's logo; the band then says "Payroll" for
  that client. The same name already appears in My apps and the "no access" page; administrators who
  may create clients are trusted to name them honestly. Accepted, not addressed here.

### Decision 9: Rejected designs for the band itself

The owner looked at several variants before settling on this one. Recorded so they are not proposed
again:

- **A text line "to continue to Jellyfin"** under the heading (the Google style). Rejected: the owner
  wanted the logo and a visual element, not another line of prose between heading and form.
- **A pill under the h1** (a rounded chip with logo and name, like the admin chip inline). Rejected:
  it competed with the heading and the theme's message, and wrapped awkwardly on phones.
- **A band at the bottom of the card**, below the form and the aside links. Rejected: seen last, after
  the user has already typed the password; the point is to see it first.
- **A grey band** (`--color-surface-sunken` background at the top). Rejected: read as a separate
  header strip or a disabled area; white with a divider keeps the card one surface.
- **Centred or right-aligned content.** The mock-up's "Centre" and "Right" toggles; rejected for left,
  which lines up with the heading and the fields.
- **A tooltip (`title`) with the full name** for an ellipsised one. The owner asked for no other text;
  the full name is still in the page for screen readers.
- **"Signing in to" as visible text.** Same: no visible text but the name.

### Decision 10: A client's theme preview shows the band (owner decision during review)

`admin-ui` *Theme preview* draws a static picture of `/login` in the Theming section
(`frontend/projects/admin/src/app/theme-preview.ts`, used by `theme-editor.ts`, which object-pane
mounts with `[client]="crm"` and the Settings page with `[client]="null"`). The first draft left the
preview alone ("the band is not part of the theme"). The owner decided otherwise: an administrator
theming crm should see what crm's users see, band included. So:

- **Client preview only.** `ThemePreview` gets an optional input `band: { name: string; logo: string | null } | null`;
  `ThemeEditor` passes `{ name: client.display_name, logo: client.logo_url ?? null }` when `client()`
  is set, `null` for the default theme. The default theme's preview has no band: no single client is
  "the" client of the default theme, and a made-up "Example app" would be a fake.
- **Stored values.** Name and logo are the client object as loaded (the Attributes section edits
  them, not the Theming section), so the preview shows the stored ones; the theme's "edited values"
  rule is about theme fields.
- **Drawn like the page, in the preview's fixed light colours.** The preview does not follow the admin
  app's dark mode (its comment: "Fixed light colours from static/idp.css's light palette"). The band
  is the first child of the preview's `.card`, pulled to its edges like the page's (negative margins
  equal to the preview card's padding), a 1px `#dde1e7` line below, the disc scaled as the preview
  scales everything else (the page's 2rem at the preview's ratio). The disc is the kit's
  `<idp-app-logo>` (already used by the chip), with its colour tokens set locally to the light values
  (`--color-surface-hover: #eceef2; --color-text-muted: #525b68; --color-border: #dde1e7`), so the
  generic plug and disc match the page in light mode whatever mode the admin app is in.
- **No text for assistive technology.** The whole preview is `role="img"` with an `aria-label`; its
  contents are not read, so the band needs no hidden words there.
- **Loads.** The preview now also loads the client's logo (same origin, the URL My apps uses);
  `admin-ui` *Theme preview*'s scenario "No embedded page" names it.

Rejected: *a band in the default preview with the first client's name* (arbitrary, and wrong for every
other client); *the full hidden-text markup in the preview* (unread inside `role="img"`).

## Changes made in review

- Spec requirement rewritten without reference to the theme rule (Decision 1); scenarios cut from 12
  to 10: second factor, email gate and step-up merged into "Later pages of the flow"; plain `/login`
  merged into "Pages without a band"; "Theme logo and client logo" and "Headers unchanged" merged into
  "Band beside a themed page".
- Decision 1's table corrected: the throttle notice on `/login/mfa` and `/login/email` shows no band
  (and no client theme), the draft claimed it did.
- Decision 2: the lookup failure log carries the error only.
- Decision 5: "Creating an account for" on the sign-up pages (owner).
- Decision 8: display names decided public; theme lookup as the existing oracle; attacker-sent links;
  administrator-chosen names.
- Decision 10 and the `admin-ui` delta: a client's theme preview shows the band (owner).
- Decision 7 (Lucide's ISC text on the attributions page) kept after weighing an own glyph: the
  licence text is one embedded file and a `<details>`, an own glyph would be a second "application"
  icon differing from My apps and the admin chips, and the owner asked for the generic app icon.
- Owner answers on the open questions: disc colour `--color-surface-hover` kept; no band for the admin
  client kept.

## Implementation notes

Deviations from and details beyond the decisions above, recorded while implementing (2026-12-05):

- **`authorizeQuery`.** The parse `authorizeClient` does (`/oauth2/authorize`, no scheme, no host) is
  now its own function in `web/theme.go`, returning the whole query; `authorizeClient` calls it, and
  `clientBand` passes its query to `Identify`. Behaviour of `authorizeClient` unchanged.
- **`Identify` inside `Authorize`.** The local result flag is named `known` (`ok` is taken further
  down by the gate's result); the redirect URI is still read into `authRequest` from the query, so
  every later step sees the same values as before.
- **`clientBand` lives in `web/theme.go`**, beside `pageRequest` and `pageClient`; the `clientBand`
  type in `web/web.go` beside `view`.
- **Attributions page.** The Lucide paragraph names the version (1.70.0) and says the sign-in pages
  draw its `plug`; the apps' package lists still carry it for the apps. The ISC `<details>` sits
  directly under that paragraph, and the GitHub mark sentence, unchanged in wording, became a
  paragraph of its own below it, so the licence text is not read as the GitHub mark's.
- **Admin preview numbers.** The band in `theme-preview.ts`: disc `--app-logo-size: 1.4rem` (the
  page's 2rem at the preview's 1.75/2.5, as the built-in logo), padding `0.5rem 1rem`, gap `0.5rem`,
  name `0.75rem` weight 600; the preview card's flex `gap` (0.45rem) plus a `0.25rem` bottom margin
  stand for the page's `--space-5` below the line. `ThemePreview`'s input type is exported as
  `PreviewBand`; `ThemeEditor` computes it as `band()`.
- **Verification.** The `platform` delta's "the fonts and the UI icons, each with its licence text"
  was wider than the page: the UI icons section also credits the GitHub mark of the apps' footer,
  Simple Icons' CC0 dedication, by a link and not a text (as before this change). The delta now says
  so ("or a link to it for one dedicated to the public domain"); the page is unchanged.
- **Not done in this step:** the tests of section 6 (deferred to the round's final combined checks)
  and the owner's hand-check (7.1).

## Risks / Trade-offs

- **One more query per flow page** → `Identify` is one indexed lookup by slug (`clients.slug`), on
  pages that already do two or three (session, theme settings, policy). Accepted.
- **Visually hidden text read in two pieces by some screen readers** → wording stays understandable;
  checked in the owner's hand-check.
- **A client logo uploaded with transparency** on a dark card shows the dark surface through it, as in
  the apps' dark mode. Same as everywhere else; not addressed here.
- **Name and band vs. heading**: a client theme heading `Sign in to Jellyfin` plus the band `Jellyfin`
  repeats the name. Harmless; operators who now find the heading redundant can drop it from the theme.

## Migration Plan

None: no data, no setting. The band appears on deploy for clients that are already registered.

## Open Questions

None. The owner answered the draft's questions: the generic disc stays `--color-surface-hover`; the
sign-up pages read "Creating an account for" (Decision 5); the admin client has no band (Decision 3);
a client's theme preview shows the band (Decision 10).
