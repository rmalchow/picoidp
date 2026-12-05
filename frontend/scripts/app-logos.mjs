#!/usr/bin/env node
// Generates the built-in application logos from their manifest (openspec change third-party-notices,
// design Decisions 1-5):
//   backend/internal/applogos/logos.json            the manifest: read, checked, filled, rewritten
//   backend/internal/applogos/{name}.svg            one per entry, the mark on a white disc
//   frontend/projects/admin/src/app/app-logos.ts    the names and titles for the admin app's picker
//
// Usage: node frontend/scripts/app-logos.mjs   (from anywhere; needs npm and network access)
//
// The pinned simple-icons release (the manifest's `simple_icons`) is fetched with `npm pack` (npm
// checks the registry's integrity hash) into a temporary directory that is removed afterwards.
// A `simple-icons` entry gets `source`, `upstream`, `license`, `terms` and a missing `title` from that
// release; a `manual` entry is drawn from `marks/<name>.svg`. Every hand-written field is kept. Any
// failed check (a non-commercial or unknown licence, a field the licence requires, a mark breaking
// the shape rules, …) fails the run naming the entry, and nothing is written.

import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const MIN_CONTRAST = 1.5; // below this against white, the mark is drawn black
const MAX_FILE = 32 * 1024; // a drawn file
const MAX_IMAGE_FILE = 48 * 1024; // a drawn file holding an embedded image (Decision 3)

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const logoDir = join(root, 'backend/internal/applogos');
const manifestFile = join(logoDir, 'logos.json');
const tsFile = join(root, 'frontend/projects/admin/src/app/app-logos.ts');

// Throws rather than exiting, so that the finally below removes the temporary directory; nothing
// has been written when it is called.
function fail(msg) {
  throw new Error(`app-logos: ${msg}`);
}

// The known licences (Decision 2): what an entry must carry, and which full text the binary must
// hold (Decision 8). Anything else, and every id containing -NC, is refused.
const V = '(2\\.0|2\\.5|3\\.0|4\\.0)';
const G = '(-only|-or-later)';
const LICENCES = [
  { re: /^(CC0-1\.0|Unlicense)$/, needs: [] },
  { re: new RegExp(`^CC-BY(-SA)?-${V}$`), needs: ['author'] },
  { re: new RegExp(`^CC-BY-ND-${V}$`), needs: ['author', 'unaltered'] },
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
const FIELDS = ['name', 'title', 'origin', 'scale', 'unaltered', 'source', 'upstream', 'license', 'terms', 'author', 'notice', 'attribution', 'added'];

function luminance(hex) {
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const contrastOnWhite = (hex) => 1.05 / (luminance(hex) + 0.05);

const quote = (s) => `'${s.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;

const escapeXml = (s) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

const today = () => new Date().toISOString().slice(0, 10);

// licence returns the known-table row of id, or fails.
function licence(name, id) {
  if (typeof id !== 'string' || id === '') fail(`${name}: no licence`);
  if (id.includes('-NC')) fail(`${name}: licensed ${id}, a non-commercial licence, refused`);
  const row = LICENCES.find((l) => l.re.test(id));
  if (!row) fail(`${name}: licensed ${id}, a licence this script does not know, refused`);
  return row;
}

// --- Shape rules (Decision 3) -------------------------------------------------------------------

const TAG = /<(\/?)([A-Za-z][\w:.-]*)((?:\s+[^\s=>\/]+\s*=\s*(?:"[^"]*"|'[^']*'))*)\s*(\/?)>/y;
const ATTR = /([^\s=>\/]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
const IMAGE_HREF = /^data:image\/(png|jpeg|webp);base64,([A-Za-z0-9+/]+={0,2})$/;
const SIGNATURES = {
  png: (b) => b.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])),
  jpeg: (b) => b.subarray(0, 3).equals(Buffer.from([0xff, 0xd8, 0xff])),
  webp: (b) => b.subarray(0, 4).toString('latin1') === 'RIFF' && b.subarray(8, 12).toString('latin1') === 'WEBP',
};

// parseSvg splits an SVG into elements; anything that is not a plain tag or whitespace (a comment,
// a declaration, CDATA, text outside <title>) is refused.
function parseSvg(where, text) {
  const out = [];
  let i = 0;
  let inTitle = false;
  while (i < text.length) {
    const lt = text.indexOf('<', i);
    const between = text.slice(i, lt === -1 ? text.length : lt);
    if (between.trim() !== '' && !inTitle) fail(`${where}: text outside the elements`);
    if (lt === -1) break;
    TAG.lastIndex = lt;
    const m = TAG.exec(text);
    if (!m) fail(`${where}: not a plain element at offset ${lt}`);
    const [, close, el, attrText, selfClose] = m;
    const attrs = {};
    for (const a of attrText.matchAll(ATTR)) attrs[a[1]] = a[2] ?? a[3];
    out.push({ close: close === '/', el, attrs, selfClose: selfClose === '/' });
    if (el === 'title') inTitle = !close && !selfClose;
    i = TAG.lastIndex;
  }
  return out;
}

// checkImage checks an embedded image's attributes and bytes.
function checkImage(where, attrs) {
  const hrefs = Object.keys(attrs).filter((k) => k === 'href' || k === 'xlink:href');
  if (hrefs.length !== 1) fail(`${where}: an image needs exactly one href`);
  for (const k of Object.keys(attrs)) {
    if (!['width', 'height', 'x', 'y', 'href', 'xlink:href'].includes(k)) fail(`${where}: image attribute ${k} not allowed`);
  }
  const m = attrs[hrefs[0]].match(IMAGE_HREF);
  if (!m) fail(`${where}: an image must be a base64 data: URI of type png, jpeg or webp`);
  if (!SIGNATURES[m[1]](Buffer.from(m[2], 'base64'))) fail(`${where}: the image's bytes are not ${m[1]}`);
}

// checkServed applies the rules every served file must meet; imageAllowed only for an unaltered
// manual mark. Returns whether the file holds an image.
function checkServed(where, text, imageAllowed) {
  if (text.includes('url(')) fail(`${where}: url( is not allowed`);
  let images = 0;
  for (const t of parseSvg(where, text)) {
    if (t.close) continue;
    if (!['svg', 'title', 'circle', 'g', 'path', 'image'].includes(t.el)) fail(`${where}: element <${t.el}> not allowed`);
    for (const k of Object.keys(t.attrs)) {
      if (/^on/i.test(k)) fail(`${where}: event attribute ${k} not allowed`);
      if (k === 'style') fail(`${where}: style attribute not allowed`);
      if ((k === 'href' || k.endsWith(':href')) && t.el !== 'image') fail(`${where}: ${k} not allowed on <${t.el}>`);
    }
    if (t.el === 'image') {
      if (!imageAllowed) fail(`${where}: an embedded image is allowed only in a manual mark drawn unaltered`);
      checkImage(where, t.attrs);
      images++;
    }
  }
  if (images > 1) fail(`${where}: at most one embedded image`);
  const size = Buffer.byteLength(text);
  if (size > (images ? MAX_IMAGE_FILE : MAX_FILE)) fail(`${where}: ${size} bytes, over the limit`);
  return images > 0;
}

// readMark reads and checks marks/<name>.svg: a root <svg viewBox> holding only <g> and <path>
// (and, when imageAllowed, one <image>). Returns the viewBox and the inner markup to draw.
function readMark(name, imageAllowed) {
  const file = join(logoDir, 'marks', `${name}.svg`);
  if (!existsSync(file)) fail(`${name}: a manual entry needs marks/${name}.svg`);
  const text = readFileSync(file, 'utf8').trim();
  const where = `${name}: marks/${name}.svg`;
  const tags = parseSvg(where, text);
  const allowed = {
    path: ['d', 'fill', 'fill-rule', 'clip-rule', 'transform'],
    g: ['fill', 'fill-rule', 'clip-rule', 'transform'],
    image: ['width', 'height', 'x', 'y', 'href', 'xlink:href'],
  };
  const first = tags[0];
  if (!first || first.el !== 'svg' || first.close || !first.attrs.viewBox) fail(`${where}: the root must be <svg viewBox>`);
  for (const k of Object.keys(first.attrs)) {
    if (!['xmlns', 'xmlns:xlink', 'viewBox'].includes(k)) fail(`${where}: root attribute ${k} not allowed`);
  }
  if (!/^-?[\d.]+( -?[\d.]+){3}$/.test(first.attrs.viewBox)) fail(`${where}: viewBox is not four numbers`);
  const last = tags[tags.length - 1];
  if (!last.close || last.el !== 'svg') fail(`${where}: must end with </svg>`);
  for (const t of tags.slice(1, -1)) {
    if (t.close) continue;
    if (!allowed[t.el] || (t.el === 'image' && !imageAllowed)) fail(`${where}: element <${t.el}> not allowed in a mark`);
    for (const k of Object.keys(t.attrs)) if (!allowed[t.el].includes(k)) fail(`${where}: attribute ${k} not allowed on <${t.el}>`);
  }
  checkServed(where, text, imageAllowed);
  const inner = text
    .slice(text.indexOf('>', text.indexOf('<svg')) + 1, text.lastIndexOf('</svg>'))
    .trim()
    .replace(/>\s+</g, '><')
    .replace(/\s+xlink:href=/g, ' href=');
  return { viewBox: first.attrs.viewBox, inner };
}

// --- The run ------------------------------------------------------------------------------------

const manifest = JSON.parse(readFileSync(manifestFile, 'utf8'));
const VERSION = manifest.simple_icons;
if (!/^\d+\.\d+\.\d+$/.test(VERSION ?? '')) fail('logos.json: simple_icons must be a version');

const tmp = mkdtempSync(join(tmpdir(), 'app-logos-'));
try {
  const tgz = execFileSync('npm', ['pack', `simple-icons@${VERSION}`, '--silent'], { cwd: tmp })
    .toString()
    .trim()
    .split('\n')
    .pop();
  execFileSync('tar', ['xzf', tgz], { cwd: tmp });
  const pkg = join(tmp, 'package');
  const data = JSON.parse(readFileSync(join(pkg, 'data/simple-icons.json'), 'utf8'));
  const icons = new Map((Array.isArray(data) ? data : data.icons).map((e) => [e.slug, e]));
  const licenceTexts = existsSync(join(logoDir, 'licenses'))
    ? new Set(readdirSync(join(logoDir, 'licenses')).filter((f) => f.endsWith('.txt')).map((f) => f.slice(0, -4)))
    : new Set();

  const seen = new Set();
  const entries = [];
  const files = [];
  for (const raw of manifest.logos) {
    const e = { ...raw };
    const name = e.name;
    if (typeof name !== 'string' || !/^[a-z0-9]+$/.test(name)) fail(`${JSON.stringify(name)}: a name is lower-case letters and digits`);
    if (name === 'upload') fail('"upload" is reserved and cannot be a name');
    if (seen.has(name)) fail(`${name}: duplicate name`);
    seen.add(name);
    if (!e.added) e.added = today();

    let svgBody;
    if (e.origin === 'simple-icons') {
      const icon = icons.get(name);
      if (!icon) fail(`${name}: not in simple-icons ${VERSION}`);
      const dataLicence = icon.license?.type ?? 'CC0-1.0';
      e.source = `https://github.com/simple-icons/simple-icons/blob/${VERSION}/icons/${name}.svg`;
      if (icon.source) e.upstream = icon.source;
      else delete e.upstream;
      if (dataLicence === 'custom') {
        // Own terms: kept as LicenseRef-custom, or as the standard licence written by hand when the
        // terms turned out to be one; terms are the data's URL unless written by hand.
        e.license ??= 'LicenseRef-custom';
        e.terms ??= icon.license.url;
      } else {
        e.license = dataLicence;
      }
      e.title ??= icon.title;
      const source = readFileSync(join(pkg, 'icons', `${name}.svg`), 'utf8');
      const path = source.match(/<path d="([^"]+)"/)?.[1];
      if (!path) fail(`${name}: no path in the icon file`);
      if (e.unaltered) {
        // As Simple Icons' file renders: no fill (black), no scale.
        svgBody = `<path d="${path}"/>`;
      } else {
        const hex = icon.hex.toLowerCase();
        const fill = contrastOnWhite(hex) < MIN_CONTRAST ? '#000000' : `#${hex}`;
        const transform = e.scale ? ` transform="translate(12 12) scale(${e.scale}) translate(-12 -12)"` : '';
        svgBody = `<path${transform} fill="${fill}" d="${path}"/>`;
      }
      if (e.terms && e.license !== 'LicenseRef-custom' && dataLicence !== 'custom') fail(`${name}: terms without LicenseRef-custom`);
    } else if (e.origin === 'manual') {
      for (const f of ['title', 'source', 'license']) if (!e[f]) fail(`${name}: a manual entry needs ${f}`);
      if ('upstream' in e) fail(`${name}: a manual entry has no upstream`);
      if (e.terms && e.license !== 'LicenseRef-custom') fail(`${name}: terms without LicenseRef-custom`);
      const mark = readMark(name, e.unaltered === true);
      const nested = `<svg width="24" height="24" viewBox="${mark.viewBox}">${mark.inner}</svg>`;
      svgBody = e.scale ? `<g transform="translate(12 12) scale(${e.scale}) translate(-12 -12)">${nested}</g>` : nested;
    } else {
      fail(`${name}: origin must be simple-icons or manual`);
    }

    const row = licence(name, e.license);
    for (const need of row.needs) {
      if (need === 'unaltered' ? e.unaltered !== true : !e[need]) fail(`${name}: licensed ${e.license}, needs ${need}`);
    }
    if (e.license === 'LicenseRef-custom' && !e.terms) fail(`${name}: LicenseRef-custom needs terms`);
    if ('unaltered' in e && e.unaltered !== true) fail(`${name}: unaltered is true or absent`);
    if ('scale' in e) {
      if (typeof e.scale !== 'number' || !(e.scale > 0 && e.scale <= 1)) fail(`${name}: scale must be in (0, 1]`);
      if (e.unaltered) fail(`${name}: an unaltered entry cannot have a scale`);
    }
    for (const t of row.texts?.(e.license) ?? []) {
      if (!licenceTexts.has(t)) fail(`${name}: licensed ${e.license}, needs licenses/${t}.txt`);
    }

    const svg =
      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>${escapeXml(e.title)}</title>` +
      `<circle cx="12" cy="12" r="19" fill="#fff"/>${svgBody}</svg>\n`;
    checkServed(`${name}: the drawn file`, svg, e.origin === 'manual' && e.unaltered === true);
    entries.push(Object.fromEntries(FIELDS.filter((f) => e[f] !== undefined).map((f) => [f, e[f]])));
    for (const k of Object.keys(e)) if (!FIELDS.includes(k)) fail(`${name}: unknown field ${k}`);
    files.push({ name, svg });
  }

  // Everything checked: write.
  for (const f of readdirSync(logoDir)) if (f.endsWith('.svg')) rmSync(join(logoDir, f));
  for (const { name, svg } of files) writeFileSync(join(logoDir, `${name}.svg`), svg);
  entries.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  writeFileSync(manifestFile, JSON.stringify({ simple_icons: VERSION, logos: entries }, null, 2) + '\n');

  const sorted = [...entries].sort((a, b) => a.title.localeCompare(b.title, 'en', { sensitivity: 'base' }));
  writeFileSync(
    tsFile,
    `// Generated by frontend/scripts/app-logos.mjs from backend/internal/applogos/logos.json. Do not edit.\n` +
      `export const APP_LOGOS: readonly { name: string; title: string }[] = [\n` +
      sorted.map((l) => `  { name: ${quote(l.name)}, title: ${quote(l.title)} },\n`).join('') +
      `];\n`,
  );
  console.log(`app-logos: ${entries.length} logos written`);
} catch (err) {
  console.error(err.message);
  process.exitCode = 1;
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
