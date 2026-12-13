#!/usr/bin/env node
// Adds application logos to the admin app's catalogue (openspec change logo-catalogue-frontend,
// design Decisions 2, 3, 5). The catalogue lives in frontend/projects/admin/src/app/app-logos/:
//   logos.json       the manifest: one entry per logo, read, checked, filled, rewritten
//   svg/{name}.svg   each logo in its final form: the mark on a white disc, simplified once
//   marks/{name}.svg the hand-drawn marks of `manual` entries
//   licenses/*.txt   the licence texts a logo's licence asks to accompany it
// and it writes
//   app-logos/catalogue.ts                          names, titles and the sprite, a lazy chunk
//   frontend/projects/admin/public/app-logo-credits.html   the credits page
//
// Usage: node frontend/scripts/app-logos.mjs [--precision 2]   (needs npm and network access to add)
//
// Every entry's licence is checked on every run. Only an entry without its svg/{name}.svg is drawn:
// from the pinned simple-icons release (the manifest's `simple_icons`, fetched with `npm pack`) or from
// marks/{name}.svg, flattened into the disc and simplified with svgo (pinned, run with npx) at one
// decimal, or at --precision for detailed marks, falling back to two when svgo throws. A logo already
// in svg/ is never processed again. Any failed check fails the run naming the entry, and nothing is
// written.

import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const SVGO = 'svgo@3.3.5';
const MIN_CONTRAST = 1.5; // below this against white, the mark is drawn black
const MAX_FILE = 32 * 1024; // a logo file

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const dir = join(root, 'frontend/projects/admin/src/app/app-logos');
const manifestFile = join(dir, 'logos.json');
const catalogueFile = join(dir, 'catalogue.ts');
const creditsFile = join(root, 'frontend/projects/admin/public/app-logo-credits.html');

const args = process.argv.slice(2);
const precision = args[0] === '--precision' ? Number(args[1]) : 1;
if (!(precision >= 1 && precision <= 3)) {
  console.error('app-logos: --precision is 1, 2 or 3');
  process.exit(2);
}

// Throws rather than exiting, so that the finally below removes the temporary directory; nothing
// has been written when it is called.
function fail(msg) {
  throw new Error(`app-logos: ${msg}`);
}

// The known licences: what an entry must carry, and which full text it needs. Anything else, and
// every id containing -NC, is refused.
const V = '(2\\.0|2\\.5|3\\.0|4\\.0)';
const G = '(-only|-or-later)';
const LICENCES = [
  { re: /^(CC0-1\.0|Unlicense)$/, needs: [] },
  { re: new RegExp(`^CC-BY(-SA)?-${V}$`), needs: ['author'] },
  { re: /^(MIT|ISC|BSD-2-Clause|BSD-3-Clause)$/, needs: ['author', 'notice'] },
  { re: /^Apache-2\.0$/, needs: ['author'], texts: () => ['Apache-2.0'] },
  { re: /^MPL-2\.0$/, needs: ['author'] },
  {
    re: new RegExp(`^(GPL-2\\.0|GPL-3\\.0|LGPL-2\\.1|LGPL-3\\.0|AGPL-3\\.0)${G}$`),
    needs: ['author'],
    // LGPL-3.0 is a set of additional permissions on top of the GPL-3.0: both texts.
    texts: (id) => {
      const base = id.replace(/-(only|or-later)$/, '');
      return base === 'LGPL-3.0' ? ['LGPL-3.0', 'GPL-3.0'] : [base];
    },
  },
  { re: /^LicenseRef-custom$/, needs: ['author', 'terms'] },
];

// The order of an entry's fields in logos.json.
const FIELDS = ['name', 'title', 'origin', 'scale', 'source', 'upstream', 'license', 'terms', 'author', 'notice', 'attribution', 'added'];

function luminance(hex) {
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const contrastOnWhite = (hex) => 1.05 / (luminance(hex) + 0.05);
const quote = (s) => `'${s.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;
const escapeXml = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const today = () => new Date().toISOString().slice(0, 10);

// licence returns the known-table row of id, or fails.
function licence(name, id) {
  if (typeof id !== 'string' || id === '') fail(`${name}: no licence`);
  if (id.includes('-NC')) fail(`${name}: licensed ${id}, a non-commercial licence, refused`);
  const row = LICENCES.find((l) => l.re.test(id));
  if (!row) fail(`${name}: licensed ${id}, a licence this script does not know, refused`);
  return row;
}

// --- Shape rules --------------------------------------------------------------------------------

const TAG = /<(\/?)([A-Za-z][\w:.-]*)((?:\s+[^\s=>\/]+\s*=\s*(?:"[^"]*"|'[^']*'))*)\s*(\/?)>/y;
const ATTR = /([^\s=>\/]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;

// parseSvg splits an SVG into elements; anything that is not a plain tag or whitespace (a comment,
// a declaration, CDATA, text) is refused.
function parseSvg(where, text) {
  const out = [];
  let i = 0;
  while (i < text.length) {
    const lt = text.indexOf('<', i);
    if (text.slice(i, lt === -1 ? text.length : lt).trim() !== '') fail(`${where}: text outside the elements`);
    if (lt === -1) break;
    TAG.lastIndex = lt;
    const m = TAG.exec(text);
    if (!m) fail(`${where}: not a plain element at offset ${lt}`);
    const [, close, el, attrText, selfClose] = m;
    const attrs = {};
    for (const a of attrText.matchAll(ATTR)) attrs[a[1]] = a[2] ?? a[3];
    out.push({ close: close === '/', el, attrs, selfClose: selfClose === '/' });
    i = TAG.lastIndex;
  }
  return out;
}

// checkLogo applies the rules every logo file meets: plain shapes only.
function checkLogo(where, text) {
  if (text.includes('url(')) fail(`${where}: url( is not allowed`);
  for (const t of parseSvg(where, text)) {
    if (t.close) continue;
    if (!['svg', 'circle', 'g', 'path'].includes(t.el)) fail(`${where}: element <${t.el}> not allowed`);
    for (const k of Object.keys(t.attrs)) {
      if (/^on/i.test(k)) fail(`${where}: event attribute ${k} not allowed`);
      if (k === 'style') fail(`${where}: style attribute not allowed`);
      if (k === 'href' || k.endsWith(':href')) fail(`${where}: ${k} not allowed`);
    }
  }
  const size = Buffer.byteLength(text);
  if (size > MAX_FILE) fail(`${where}: ${size} bytes, over the limit`);
}

// readMark reads and checks marks/<name>.svg: a root <svg viewBox> holding only <g> and <path>.
// Returns the viewBox and the inner markup to draw.
function readMark(name) {
  const file = join(dir, 'marks', `${name}.svg`);
  if (!existsSync(file)) fail(`${name}: a manual entry needs marks/${name}.svg`);
  const text = readFileSync(file, 'utf8').trim();
  const where = `${name}: marks/${name}.svg`;
  const tags = parseSvg(where, text);
  const allowed = {
    path: ['d', 'fill', 'fill-rule', 'clip-rule', 'transform'],
    g: ['fill', 'fill-rule', 'clip-rule', 'transform'],
  };
  const first = tags[0];
  if (!first || first.el !== 'svg' || first.close || !first.attrs.viewBox) fail(`${where}: the root must be <svg viewBox>`);
  for (const k of Object.keys(first.attrs)) if (!['xmlns', 'viewBox'].includes(k)) fail(`${where}: root attribute ${k} not allowed`);
  if (!/^-?[\d.]+( -?[\d.]+){3}$/.test(first.attrs.viewBox)) fail(`${where}: viewBox is not four numbers`);
  const last = tags[tags.length - 1];
  if (!last.close || last.el !== 'svg') fail(`${where}: must end with </svg>`);
  for (const t of tags.slice(1, -1)) {
    if (t.close) continue;
    if (!allowed[t.el]) fail(`${where}: element <${t.el}> not allowed in a mark`);
    for (const k of Object.keys(t.attrs)) if (!allowed[t.el].includes(k)) fail(`${where}: attribute ${k} not allowed on <${t.el}>`);
  }
  const inner = text.slice(text.indexOf('>', text.indexOf('<svg')) + 1, text.lastIndexOf('</svg>')).trim().replace(/>\s+</g, '><');
  return { viewBox: first.attrs.viewBox, inner };
}

// flatten fits a mark's viewBox into the disc's 24-unit box (xMidYMid meet) as one transform, so
// svgo never sees a nested <svg> (it resized one when it did).
function flatten({ viewBox, inner }) {
  const [x, y, w, h] = viewBox.split(/\s+/).map(Number);
  const s = Math.min(24 / w, 24 / h);
  const tx = (24 - w * s) / 2 - x * s;
  const ty = (24 - h * s) / 2 - y * s;
  return `<g transform="matrix(${s} 0 0 ${s} ${tx} ${ty})">${inner}</g>`;
}

// simplify runs svgo once on a drawn logo, falling back to two decimals when it throws.
function simplify(tmp, name, svg) {
  const src = join(tmp, `${name}.in.svg`);
  const out = join(tmp, `${name}.svg`);
  writeFileSync(src, svg);
  for (const p of [...new Set([precision, 2])]) {
    try {
      execFileSync('npx', ['-y', SVGO, '-q', '--multipass', '-p', String(p), '-i', src, '-o', out], { stdio: 'pipe' });
      return readFileSync(out, 'utf8').trim() + '\n';
    } catch {
      // svgo 3.3.5's convertPathData throws on some paths at one decimal: try two.
    }
  }
  fail(`${name}: svgo failed`);
}

// --- Credits (design Decision 5) ----------------------------------------------------------------

const isGPL = (id) => /^(GPL|LGPL|AGPL)-/.test(id);

function licenceURL(id) {
  if (id === 'CC0-1.0') return 'https://creativecommons.org/publicdomain/zero/1.0/';
  if (id.startsWith('CC-')) {
    const rest = id.slice(3);
    const i = rest.lastIndexOf('-');
    return `https://creativecommons.org/licenses/${rest.slice(0, i).toLowerCase()}/${rest.slice(i + 1)}/`;
  }
  return `https://spdx.org/licenses/${id}.html`;
}

// credit is one logo's row: the licence, its link, and the credit text with its parts.
function creditRow(l, version, texts) {
  const custom = l.license === 'LicenseRef-custom';
  const lic = custom ? `<a href="${escapeXml(l.terms)}">Own terms</a>` : `<a href="${licenceURL(l.license)}">${l.license}</a>`;
  let credit = '';
  if (l.license !== 'CC0-1.0' && l.license !== 'Unlicense') {
    const gpl = isGPL(l.license);
    if (l.attribution) {
      credit = escapeXml(l.attribution);
    } else {
      const from = l.origin === 'simple-icons' ? l.upstream || l.source : l.source;
      let host = '';
      try {
        host = new URL(from).host;
      } catch {}
      credit = `${escapeXml(l.title)} logo by ${escapeXml(l.author)}, from <a href="${escapeXml(from)}">${host}</a>`;
      if (l.origin === 'simple-icons') credit += `, via Simple Icons ${version}`;
      let change = l.origin === 'manual' ? 'Changed: redrawn as plain shapes on a white disc' : 'Changed: drawn in a single colour on a white disc';
      if (l.scale && l.scale !== 1) change += ', drawn smaller';
      change += ', simplified.';
      if (gpl) change = change.replace('Changed:', `Changed ${l.added}:`);
      credit += `. ${change}`;
    }
    if (gpl || l.license.startsWith('CC-BY-SA-')) credit += ` This rendering is licensed ${l.license}.`;
    if (gpl || l.license === 'MPL-2.0') credit += ' The logo file is its own source.';
    for (const t of licence(l.name, l.license).texts?.(l.license) ?? []) credit += ` Licence text: <a href="#licence-${t}">${t}</a>.`;
  }
  if (custom) credit += " Used under its owner's own terms.";
  if (l.notice) credit += `<details><summary>Licence text</summary><pre>${escapeXml(l.notice)}</pre></details>`;
  return `<tr id="logo-${l.name}"><td>${escapeXml(l.title)}</td><td>${lic}</td><td><a href="${escapeXml(l.source)}">source</a></td><td>${credit}</td></tr>`;
}

function creditsPage(entries, version, texts) {
  const rows = entries.map((l) => creditRow(l, version, texts)).join('\n');
  const full = [...texts.keys()]
    .sort()
    .map((t) => `<h2 id="licence-${t}">${t}</h2>\n<pre>${escapeXml(texts.get(t))}</pre>`)
    .join('\n');
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Application logo credits · PicoIDP</title>
<!-- Generated by frontend/scripts/app-logos.mjs from logos.json. Do not edit. -->
<style>
body { font: 15px/1.5 system-ui, sans-serif; max-width: 72rem; margin: 2rem auto; padding: 0 1rem; color: #161a20; }
table { border-collapse: collapse; width: 100%; } th, td { text-align: left; vertical-align: top; padding: .35rem .5rem; border-bottom: 1px solid #dde1e6; }
pre { white-space: pre-wrap; font-size: 13px; } a { color: #0b5cad; }
@media (prefers-color-scheme: dark) { body { background: #14171c; color: #e6e9ee; } th, td { border-color: #2c323b; } a { color: #7fb3ff; } }
</style>
</head>
<body>
<h1>Application logo credits</h1>
<p>The admin app offers these logos for picking a client's logo; a picked logo is uploaded as an image.
The marks are trademarks of their respective owners; their use here identifies the applications and implies no endorsement.
Logos marked "Own terms" are used under terms their owners publish themselves; follow the link for them.</p>
<table>
<thead><tr><th>Logo</th><th>Licence</th><th>Source</th><th>Credit</th></tr></thead>
<tbody>
${rows}
</tbody>
</table>
${full}
</body>
</html>
`;
}

// --- The run ------------------------------------------------------------------------------------

const manifest = JSON.parse(readFileSync(manifestFile, 'utf8'));
const VERSION = manifest.simple_icons;
if (!/^\d+\.\d+\.\d+$/.test(VERSION ?? '')) fail('logos.json: simple_icons must be a version');

const tmp = mkdtempSync(join(tmpdir(), 'app-logos-'));
try {
  const svgDir = join(dir, 'svg');
  const missing = (e) => !existsSync(join(svgDir, `${e.name}.svg`));
  // The simple-icons release is fetched only when a simple-icons entry is added.
  let icons = null;
  let pkg = null;
  if (manifest.logos.some((e) => e.origin === 'simple-icons' && missing(e))) {
    const tgz = execFileSync('npm', ['pack', `simple-icons@${VERSION}`, '--silent'], { cwd: tmp }).toString().trim().split('\n').pop();
    execFileSync('tar', ['xzf', tgz], { cwd: tmp });
    pkg = join(tmp, 'package');
    const data = JSON.parse(readFileSync(join(pkg, 'data/simple-icons.json'), 'utf8'));
    icons = new Map((Array.isArray(data) ? data : data.icons).map((e) => [e.slug, e]));
  }
  const texts = new Map();
  const licenceDir = join(dir, 'licenses');
  const known = new Set(readdirSync(licenceDir).filter((f) => f.endsWith('.txt')).map((f) => f.slice(0, -4)));

  const seen = new Set();
  const entries = [];
  const added = [];
  for (const raw of manifest.logos) {
    const e = { ...raw };
    const name = e.name;
    if (typeof name !== 'string' || !/^[a-z0-9]+$/.test(name)) fail(`${JSON.stringify(name)}: a name is lower-case letters and digits`);
    if (seen.has(name)) fail(`${name}: duplicate name`);
    seen.add(name);
    for (const k of Object.keys(e)) if (!FIELDS.includes(k)) fail(`${name}: unknown field ${k}`);
    const isNew = missing(e);
    if (isNew) e.added ??= today();

    let body = null;
    if (e.origin === 'simple-icons') {
      if (isNew) {
        const icon = icons.get(name);
        if (!icon) fail(`${name}: not in simple-icons ${VERSION}`);
        const dataLicence = icon.license?.type ?? 'CC0-1.0';
        e.source = `https://github.com/simple-icons/simple-icons/blob/${VERSION}/icons/${name}.svg`;
        if (icon.source) e.upstream = icon.source;
        if (dataLicence === 'custom') {
          e.license ??= 'LicenseRef-custom';
          e.terms ??= icon.license.url;
        } else {
          e.license = dataLicence;
        }
        e.title ??= icon.title;
        const path = readFileSync(join(pkg, 'icons', `${name}.svg`), 'utf8').match(/<path d="([^"]+)"/)?.[1];
        if (!path) fail(`${name}: no path in the icon file`);
        const hex = icon.hex.toLowerCase();
        const fill = contrastOnWhite(hex) < MIN_CONTRAST ? '#000000' : `#${hex}`;
        body = `<path fill="${fill}" d="${path}"/>`;
        // Terms with a standard licence: the release's custom terms turned out to be that licence.
        if (e.terms && e.license !== 'LicenseRef-custom' && dataLicence !== 'custom') fail(`${name}: terms without LicenseRef-custom`);
      }
    } else if (e.origin === 'manual') {
      for (const f of ['title', 'source', 'license']) if (!e[f]) fail(`${name}: a manual entry needs ${f}`);
      if ('upstream' in e) fail(`${name}: a manual entry has no upstream`);
      if (e.terms && e.license !== 'LicenseRef-custom') fail(`${name}: terms without LicenseRef-custom`);
      if (isNew) body = flatten(readMark(name));
    } else {
      fail(`${name}: origin must be simple-icons or manual`);
    }
    const row = licence(name, e.license);
    for (const need of row.needs) if (!e[need]) fail(`${name}: licensed ${e.license}, needs ${need}`);
    if ('scale' in e && (typeof e.scale !== 'number' || !(e.scale > 0 && e.scale <= 1))) fail(`${name}: scale must be in (0, 1]`);
    for (const t of row.texts?.(e.license) ?? []) {
      if (!known.has(t)) fail(`${name}: licensed ${e.license}, needs licenses/${t}.txt`);
      texts.set(t, readFileSync(join(licenceDir, `${t}.txt`), 'utf8'));
    }

    if (body !== null) {
      if (e.scale) body = `<g transform="translate(12 12) scale(${e.scale}) translate(-12 -12)">${body}</g>`;
      const drawn = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><circle cx="12" cy="12" r="19" fill="#fff"/>${body}</svg>`;
      const svg = simplify(tmp, name, drawn);
      checkLogo(`${name}: the drawn file`, svg);
      added.push({ name, svg });
    } else {
      checkLogo(`${name}: svg/${name}.svg`, readFileSync(join(svgDir, `${name}.svg`), 'utf8'));
    }
    entries.push(Object.fromEntries(FIELDS.filter((f) => e[f] !== undefined).map((f) => [f, e[f]])));
  }
  for (const f of readdirSync(svgDir)) if (!seen.has(f.replace(/\.svg$/, ''))) fail(`svg/${f}: no manifest entry`);

  // Everything checked: write.
  for (const { name, svg } of added) writeFileSync(join(svgDir, `${name}.svg`), svg);
  entries.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  writeFileSync(manifestFile, JSON.stringify({ simple_icons: VERSION, logos: entries }, null, 2) + '\n');

  const byTitle = [...entries].sort((a, b) => a.title.localeCompare(b.title, 'en', { sensitivity: 'base' }));
  const symbols = entries.map((l) => {
    const svg = readFileSync(join(svgDir, `${l.name}.svg`), 'utf8').trim();
    const viewBox = svg.match(/viewBox="([^"]+)"/)[1];
    const inner = svg.slice(svg.indexOf('>') + 1, svg.lastIndexOf('</svg>'));
    return `<symbol id="${l.name}" viewBox="${viewBox}">${inner}</symbol>`;
  });
  writeFileSync(
    catalogueFile,
    `// Generated by frontend/scripts/app-logos.mjs from app-logos/. Do not edit.\n` +
      `// The application logo catalogue, loaded only when a Logo card's choice opens.\n` +
      `export const LOGOS: readonly { name: string; title: string }[] = [\n` +
      byTitle.map((l) => `  { name: ${quote(l.name)}, title: ${quote(l.title)} },\n`).join('') +
      `];\n\n` +
      `/** Every logo as a <symbol id="{name}">. */\n` +
      `export const SPRITE =\n  ${quote(`<svg xmlns="http://www.w3.org/2000/svg">${symbols.join('')}</svg>`)};\n`,
  );
  mkdirSync(dirname(creditsFile), { recursive: true });
  writeFileSync(creditsFile, creditsPage(byTitle, VERSION, texts));
  console.log(`app-logos: ${entries.length} logos, ${added.length} added${added.length ? ': ' + added.map((a) => a.name).join(', ') : ''}`);
} catch (err) {
  console.error(err.message);
  process.exitCode = 1;
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
