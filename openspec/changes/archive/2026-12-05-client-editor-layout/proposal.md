## Why

A client's **Attributes** tab in the admin app (`/admin`, a client such as `wiki` opened from
**Clients**) shows one card, **Identity and protocol**, drawn by the generic attribute form
`<idp-attr-form>` (`frontend/projects/admin/src/app/attr-form.ts`) from the field list
`CLIENT_FIELDS` in `frontend/projects/admin/src/app/fields.ts`. Its fields stand under four small
headings (the form calls them *groups*: an `<h3 class="adm-group">` above a grid of cells): Identity,
URLs, Protocol, Lifetimes.

The **grant types** are the OAuth 2.0 ways a client may obtain tokens. This idp supports three:
`authorization_code` (a user signs in in the browser), `refresh_token` (the application renews tokens
without sending the user back) and `client_credentials` (a machine signs in as itself; confidential
clients only). They are stored per client in `grant_types` and edited as a *multi* field: one switch
(`<idp-toggle>`, the kit's on/off control) per grant type.

Today that field reads, for the confidential client `wiki`:

```
Protocol
Grant types           (●  ) authorization_code
                      (●  ) refresh_token
                      (  ●) client_credentials
Groups claim          (●  ) Send   [ Name      ▾]
```

The label sits in a left column, the switches stack one per line under each other, and on a public
client (one without a secret, such as a single-page app) `client_credentials` is simply missing, so a
public and a confidential client show lists of different length.

On 2026-12-05 the owner asked for a layout pass on this field (UI only, small):

- a headline **"Grant types"**, then **all grant types in one row**, switches side by side, in the same
  toggle style as the Sign-in panel (the client's Sign-in tab, `policy-editor.ts`): disabled while
  reading, enabled while editing, nothing moving between the two;
- **"Device flow"** in that row too, **always disabled**, with a hint that the idp does not support it.
  The *device flow* is the OAuth 2.0 device authorization grant (RFC 8628,
  `urn:ietf:params:oauth:grant-type:device_code`): a TV or a CLI shows a short code, the user enters
  it on a phone or laptop. The idp does not implement it and this change does not either; the
  disabled switch only says so where an administrator would look for it;
- the **Groups claim** toggle stays as it is.

## What Changes

- **A "Grant types" heading of its own.** In `CLIENT_FIELDS` the grant types open a group named
  "Grant types", between URLs and Protocol. The field shows no label of its own (the heading names
  it) and spans the whole width of the card. Protocol keeps the Groups claim field, unchanged.
- **One row of switches.** The multi field lays its switches out side by side (`flex-direction:
  row`, wrapping only when the card is too narrow), in both modes, in the same cells: reading shows
  the switches disabled, editing enables them, nothing moves.
- **Every grant type shown, those that cannot be chosen disabled with a reason.** A multi option may
  carry a reason it cannot be chosen; such an option is shown as a disabled switch with the reason as
  tooltip and in the switch's screen-reader name, in reading and editing alike, and the form never
  switches it on. Two options use it:
  - **Device flow**: always, "Not supported by this idp";
  - **`client_credentials`** on a public client: "Confidential clients only" (it was hidden until
    now; the backend already refuses it on a public client).
- The option property `hide` is replaced by this reason (it had one user, `client_credentials`).
- **Docs**: `docs/users/applications.md` names the new heading and mentions the disabled Device flow.

No backend, API, schema or OIDC discovery change: `grant_types_supported` stays exactly
`authorization_code`, `refresh_token`, `client_credentials`.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `admin-ui`: the requirement **Client editor** groups the settings under Identity, URLs, Grant
  types, Protocol and Lifetimes, and says how grant types are shown (one row, disabled ones with a
  reason, the device flow always disabled as not supported).

## Impact

- `frontend/projects/admin/src/app/fields.ts`: `GRANTS` (Device flow added, `client_credentials`
  disabled rather than hidden on public clients), group headings moved.
- `frontend/projects/admin/src/app/attr-form.ts`: the `Field` gains `headed` (no label, the group
  heading names it); a multi option's `hide` becomes `off` (the reason it cannot be chosen); the multi
  row layout.
- `frontend/projects/admin/src/app/attr-form.spec.ts`: the existing client-grouping test follows the
  new heading list (no new tests: layout is cosmetic, test policy of 2026-12-05).
- `docs/users/applications.md`.
- Nothing in `backend/`.
