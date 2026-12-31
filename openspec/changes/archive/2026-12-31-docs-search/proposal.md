## Why

The documentation has no search. A reader who knows a word from the settings or the errors has to scroll the menu
and guess the page. The apps site (picoapps) asks for search that works without any backend: the documentation is
static files, so the search must be static too.

Search means a script on the documentation pages. Until now the documentation policy allowed no script at all
(`default-src 'none'`, no `script-src`), and the build check forbids inline scripts and styles. So this change is a
security change as well as a feature: the policy gains exactly what the search needs, for the documentation routes
only.

## What changes

- **An index, built at build time.** After the pages are built, Pagefind (a static search tool; it writes a search
  index and a small WebAssembly program) reads every page of the site and writes its files into `pagefind/` inside
  the site. Example: `/docs/pagefind/pagefind.js` is the entry the search script loads. The index is part of the
  built site, so `idp docs export` writes it too, with no change to the export.
- **A search box in the top bar.** It is hidden until the page's script has loaded, so a reader without script sees
  the same page as before. Typing a word lists matching pages: a title and a short excerpt, each a link to the page.
- **A new policy for `/docs` only.** The documentation's Content-Security-Policy becomes:

      default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; connect-src 'self';
      style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'

  The requested policy, plus `form-action 'none'` and `frame-ancestors 'none'`, which the request did not list and
  which stay: they stop a page on another site from embedding the documentation or receiving a form from it.
- The admin app's policy is not changed.

## Worked example

A reader on `/docs/` types `passkey` in the top bar. The script loads `/docs/pagefind/pagefind.js` (allowed by
`script-src 'self'`), which reads the index files with `fetch` (allowed by `connect-src 'self'`) and compiles the
WebAssembly (allowed by `'wasm-unsafe-eval'`). The results list shows "Passkeys" with an excerpt, linking to
`/docs/passkeys/`. Pressing Escape clears the box.

## Rejected

- **Pagefind's own search UI.** It builds its interface with inline styles and inline scripts, which the policy and
  the build check forbid. A small interface of our own, in the page's CSS, needs neither.
- **A search server in the binary.** It would need a second route, an index held in memory, and a backend for a job
  the static files already do. The request was for no backend.
- **Allowing inline scripts or styles.** Not needed; the search script is a file, bundled by Astro.
- **Dropping `form-action` and `frame-ancestors`.** They are not part of the search and close off framing and form
  posts from the documentation; removing them would widen the policy for no reason the search needs.
