## Decisions

**Indexing runs inside the existing build integration.** `docs/site/astro.config.mjs` already has an integration
(`idp-docs`) that runs its checks in `astro:build:done`. The index is made in the same hook, after the checks pass,
with Pagefind's Node API (`createIndex`, `addDirectory`, `writeFiles`, `close`). So `deploy/build.sh`,
`frontend/scripts/check.sh` and the release scripts keep their single `astro build` call. A failed index fails the
build, the same way a failed check does.

**Which pages are indexed.** Only the `<main>` of a page, marked `data-pagefind-body`. The top bar, the menu and
the search box are outside it, so their words do not match every page. The 404 page uses the same layout, so it has the
marked body too; the index leaves it out by name (`404.html` is excluded when the directory is added). Pagefind takes each page's title from `<title>`, which is "Passkeys · PicoIDP documentation";
the index stores the page's address, `/docs/passkeys/`, as its link.

**The interface is ours.** A text box in the top bar and a list below it, styled in `docs.css`. The script calls
Pagefind's search functions (`pagefind.js`, loaded from the site's own `pagefind/` folder with a dynamic import),
and builds the list with DOM calls and `textContent`. The excerpt Pagefind returns contains highlight tags, so it
is the one value set as HTML; the excerpts come from the built pages themselves, not from a reader.

**The script is a file, bundled by Astro.** A `<script>` in `Page.astro` is hoisted by Astro into a hashed file
under `_astro/`, so the page has no inline script, and the policy's `script-src 'self'` allows it. The dynamic
import of `pagefind/pagefind.js` uses a URL built from `document.baseURI` and `/* @vite-ignore */`, so the bundler
does not try to resolve a file that only exists after the build.

**The box is hidden until the script runs.** The box carries the `hidden` attribute in the HTML and the script
removes it once `pagefind.js` has loaded. A reader without script gets the same page as before.

**No inline style for the list.** Results are shown by toggling classes (`is-open`) that `docs.css` styles; the
script never sets a `style` attribute, so `style-src 'self'` holds.

**The CSP is set in one place.** `backend/internal/docs/docs.go` holds the docs policy (`CSP`) and its tests
compare it. The admin app's policy is in `backend/internal/web` and is not touched.

**Two directives stay.** `form-action 'none'` and `frame-ancestors 'none'` were in the policy before; the requested
policy did not list them. They are kept, because they are not part of what search needs.

**Caching.** The `pagefind/` files are not content-hashed, so they get the same 15-minute header as the pages.
The Pagefind script and the index change with the content: a 15-minute delay after a release is acceptable for
search, and the hashed script under `_astro/` keeps its year-long header.

**Verification in a browser.** Chrome enforces the policy, and a console message names any blocked directive. The
check is done against a running binary with the built site: search for a word, open a result, read the console for
policy errors.
