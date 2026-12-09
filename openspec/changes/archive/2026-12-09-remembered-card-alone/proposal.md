## Why

A browser that remembers someone showed their card **above** the full sign-in form: name field,
passkey button, "Remember me", "Create account". The owner wants the remembered case to be one
decision: continue as the remembered person, or say "not me".

## What Changes

- With a valid remembered sign-in (the browser's `__Host-idp_remember` cookie naming a live row), `GET /login` outside the account choice shows
  only the heading, the card (Continue, ×) and a link **Use a different account**.
- The link is `/login?noresume=1&other=1&return=…`: the ordinary sign-in form without the card, and
  without the automatic resume (`noresume=1` already suppressed it; `other=1` also suppresses it so the
  page never jumps back to the remembered person).
- A failed attempt on that form (wrong password typed together with the name, a failed passkey)
  renders the form again, not the card: the person already said "not me".
- Cancel links from later steps (password page, code page) still go back to `/login` and so to the card.
  That is the start of the sign-in, which is what Cancel means.

Rejected: a nameless chip back to the card on the `other=1` page (as "Another account" has in the
account choice). The browser's Back does the same; one more control is not worth it.

## Impact

- `backend/internal/web` (`pages.go`, `mfa.go`, `web.go`, `templates/login.html`), the golden page
  `login-remembered.html`, `remember_test.go`.
- `authentication` spec: the Sign-in and Remembered-account requirements.
- `docs/users/signing-in.md`.
