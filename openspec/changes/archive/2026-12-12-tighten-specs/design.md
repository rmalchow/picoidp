## Context

A wording pass over the specs. Most edits split run-on requirements, drop rationale and turn inline
enumerations into lists; those need no justification beyond "same meaning". This file records the
edits a reviewer might question: statements that moved, one rename, and two places where the old
wording was literally stale.

## Decisions

**A statement made in two requirements keeps one home.** The other requirement drops it, or names the
home requirement. Examples:

- authentication, Sign-in: "every completed sign-in clears the flow cookie" stays only in *Pending
  sign-in flow*; "same-user sessions are kept, other users' ended" only in *Sessions*; the unverified
  address branch points to *Email verification by code*.
- authentication, Code step: "a flow of a passkey alone ends at its confirm code while passkeys cannot
  sign in alone" moves into *Email verification by code* ("otherwise the flow SHALL end").
- authentication, Code window: "Forgot your password? mails only verified addresses" stays only in
  *Forgot password*; Second-factor step and Step-up no longer restate which user verification a
  passkey is asked for (*Passkeys* holds it).
- theming: the accent rules (white or black text on accent fills, shades derived and not stored,
  4.5:1 and 3:1) live only in *Accent contrast*; *Themed pages* refers to it.
- admin-api: "an admin session that fails the requirement is not the caller and is not ended" lives in
  *Caller*; "ending the admin app's session ends its admin sessions" in *Admin session*; the built-in
  admin client's absence from search in *Built-in admin client*; generic 400/422 answers in *Admin API
  conventions* and *Directory writes*; the `credentials` permission in the operation table.
- oidc: Revocation's public-client sentence is left to *Client authentication*; the client-only
  setting note to *Sign-in policy*.

Rejected: merging whole requirements. The overlaps are clauses, not requirements, and moving whole
blocks would have made the delta far larger without making any spec shorter.

**Rename: "Password set ends other sign-ins" → "Credential changes end other sign-ins".** The rule
covers every credential change (factors, recovery codes, the administrator's actions), and the other
requirements already call it "the rules on credential changes".

**Stale text fixed.**

- authentication, Page top bar said the bar's right side is *empty* without a session. Since the
  language menu moved into the top bar (`language-menu`), *Language picker* and the code put the
  menu there; the requirement now says the right side holds *no account menu*, which is what its
  scenarios already tested.
- admin-api, Client administration: the three client booleans are described as "settable on creation
  and by update". The old text said only "true unless created with false" for `send_groups`;
  *Directory writes* and the code (`backend/internal/directory/clients.go`) already allow the update.
- signup, Sign-up settings: "a deleted sign-up folder leaves sign-up closed" dropped, implied by "open
  exactly when the folder exists" and pinned by its scenario.
- statistics: the two "two instances" scenarios became one carrying both checks.

**Mismatches are not resolved here.** Where the code and a spec disagree the requirement keeps its
meaning; they are listed in tasks.md for a follow-up change.
