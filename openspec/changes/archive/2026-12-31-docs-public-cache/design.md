## Decisions

**One header for every page of the documentation, not one per kind of page.** The handler in
`backend/internal/docs/docs.go` answers every file that is not content-hashed through one function, `serve`. The
overview, a page, and the not-found page all pass through it. Giving them the same header keeps the rule in one
place: a page that is not hashed is fresh for 15 minutes. The hashed files already take a separate branch in the
same function and keep their year-long header.

**The not-found page is cached too.** It is the same handler, so it gets the same header. The only effect is
that a page added after a visitor saw the not-found page can take up to 15 minutes to show for that visitor.

**Redirects carry no cache header.** A redirect from `/docs` to `/docs/` or from a directory without its slash
is answered without `Cache-Control`, as today. Nothing in this change touches them.

**The folder is renamed with `git mv`, so the history of each file follows it.** The folder's name is
written in `docs/site/astro.config.mjs` in two places (the `new URL('../users/', …)` that the build reads, and
the `'../users'` entry of the dev server's `fs.allow` list). `docs/site/check.mjs` takes the folder as a parameter
from the config and needs no edit beyond its comment.

**Memory.** The embedded folder is an `embed.FS`. Only the index page is opened when the binary starts (to decide
whether the site is built); each request opens the file it asks for. The specification states this as a
requirement so that a later change cannot quietly load every page into memory.
