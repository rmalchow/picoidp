// @ts-check
// The documentation site (openspec docs-site, design.md). Static output under /docs, written into
// backend/internal/docs/dist/site, which the idp binary embeds. Nothing inline: the idp serves /docs
// with a CSP that allows no script and no inline style (design.md Decision 6).
import { readdir, readFile, writeFile } from 'node:fs/promises';
import { join, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'astro/config';

/**
 * After the build, over every built page: GFM table alignment (`|:--|--:|`), which renders as
 * style="text-align: …" and is blocked by the CSP, becomes class="align-…" (docs.css); and every
 * link to /docs/… must name a built page and, with a #fragment, a heading id on it, or the build
 * fails listing the broken links (docs-site design.md Decisions 2 and 6). Build only.
 * @type {import('astro').AstroIntegration}
 */
const postBuild = {
  name: 'idp-docs-post-build',
  hooks: {
    'astro:build:done': async ({ dir, logger }) => {
      const root = fileURLToPath(dir);
      /** @type {Map<string, string>} page URL (/docs/users/x/) → its HTML */
      const pages = new Map();
      for (const name of await readdir(root, { recursive: true })) {
        if (!name.endsWith('.html')) continue;
        const file = join(root, name);
        const html = await readFile(file, 'utf8');
        const out = html.replace(/ style="text-align: ?(left|center|right);?"/g, ' class="align-$1"');
        if (out !== html) await writeFile(file, out);
        const rel = name.split(sep).join('/');
        pages.set('/docs/' + rel.replace(/(^|\/)index\.html$/, '$1'), out);
      }
      const broken = [];
      for (const [page, html] of pages) {
        for (const [, href] of html.matchAll(/<a\s[^>]*?\bhref="(\/docs\/[^"]*)"/g)) {
          const [path, fragment] = href.split('#');
          const target = pages.get(path) ?? pages.get(path + '/');
          const ids = target && new Set([...target.matchAll(/ id="([^"]*)"/g)].map((m) => m[1]));
          if (!target || (fragment && !ids.has(decodeURIComponent(fragment)))) broken.push(`${page} → ${href}`);
        }
      }
      if (broken.length) {
        throw new Error(`broken documentation links:\n  ${[...new Set(broken)].join('\n  ')}`);
      }
      logger.info(`${pages.size} pages, every /docs/ link resolves`);
    },
  },
};

export default defineConfig({
  base: '/docs',
  outDir: '../../backend/internal/docs/dist/site',
  build: { format: 'directory', inlineStylesheets: 'never' },
  // Shiki writes style="" on every token; fenced code is styled by docs.css instead.
  markdown: { syntaxHighlight: false },
  integrations: [postBuild],
  devToolbar: { enabled: false },
  // astro dev runs behind Traefik, which routes /docs (and Vite's own paths) to it: the HMR socket
  // must live under /docs too (design.md Decision 9). The pages and their images live outside the
  // project (../users, ../admin): dev serves an image only from an allowed directory.
  vite: { server: { ws: { path: '/docs/__hmr' }, fs: { allow: ['.', '../users', '../admin'] } } },
});
