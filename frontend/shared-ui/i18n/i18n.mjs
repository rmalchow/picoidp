// The translation generator (openspec change i18n-source, moved to frontend/shared-ui/ by i18n-shared-generator): reads i18n/ at
// the repository root, the one place the texts live, checks it, and writes every language file the code reads. No dependency.
// Its paths and key rules are in i18n/config.json (the only app-specific file). It sits three folders below the repository
// root (frontend/shared-ui/i18n/), so the root is '../../..'.
//
//   node shared-ui/i18n/i18n.mjs          check i18n/, then write the generated files (npm run i18n in frontend/)
//   node shared-ui/i18n/i18n.mjs --check  check i18n/, then fail if a generated file differs or is stale
//
// i18n/languages.json            the offered language tags, English first: ["en", "de", ...]
// i18n/<tag>/server.json         the server's texts (sign-in pages, server messages) -> backend/internal/i18n/catalogs/<tag>.json
// i18n/<tag>/kit.json            the apps' shared words                              -> the kit file named in config.json (kit.ts)
// i18n/<tag>/app/<area>.json     one app's screen area                               -> that app's messages.generated.ts
// i18n/<tag>/mail/*.txt          the mails                                           -> backend/internal/mail/templates/<tag>/
// The language names are computed (Intl.DisplayNames) and written to backend/internal/i18n/languages.go and
// the languages file named in config.json (languages.ts). Literal text in templates is checked against i18n/allow.txt.
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '../../..');
const src = join(root, 'i18n');
const check = process.argv.includes('--check');
const errors = [];
const fail = (msg) => errors.push(msg);

const readJSON = (path) => {
  try {
    return JSON.parse(readFileSync(path, 'utf8'));
  } catch (e) {
    fail(`${relative(root, path)}: ${e.message}`);
    return undefined;
  }
};
const config = readJSON(join(src, 'config.json')) ?? {};
const sorted = (xs) => [...new Set(xs)].sort();
const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);

// The areas: the server's file, the kit's, and each app's. An app area's keys start with the area's name;
// the server's and the kit's with one of the prefixes config.json lists (C14).
const AREAS = [
  // bareKeys: a key with no dot is allowed when it is a bare identifier (opt-in per file); allowMarkup: the file's texts
  // may hold markup-looking text such as <url> (opt-in per file, for plain-text output such as a terminal's usage lines).
  { area: 'server', file: config.server?.file ?? 'server.json', prefixes: config.server?.prefixes ?? [], bareKeys: config.server?.bareKeys === true, allowMarkup: config.server?.allowMarkup === true },
  { area: 'kit', file: config.kit?.file ?? 'kit.json', prefixes: config.kit?.prefixes ?? [], bareKeys: config.kit?.bareKeys === true, allowMarkup: config.kit?.allowMarkup === true },
  ...(config.apps ?? []).map((a) => ({ area: a.area, file: a.file, prefixes: [a.area], bareKeys: a.bareKeys === true, allowMarkup: a.allowMarkup === true })),
];
const APPS = [
  { area: 'kit', out: config.kit?.ts, kit: config.kit?.import, perLanguage: config.kit?.perLanguage === true },
  ...(config.apps ?? []).map((a) => ({ area: a.area, out: a.ts, kit: a.import, perLanguage: a.perLanguage === true })),
];
// The paths come from i18n/config.json only; a path the config leaves out is not written (no app's default here).
const CATALOGS = config.server?.go?.replace('/<tag>.json', '');
const MAILS = config.mail?.replace('/<tag>/', '');
const CATEGORIES = ['zero', 'one', 'two', 'few', 'many', 'other'];
const PLACEHOLDER = /\{[A-Za-z_]+\}/g;
const MAIL_FIELD = /\{\{[^}]*?(\.[A-Z]\w*)/g;
// Markup in a text: a tag or an entity such as &amp; (C13). The code escapes every text, so it would show as typed.
const MARKUP = /<\/?[a-zA-Z][^>]*>|&[a-zA-Z]+;|&#\d+;/;
// Placeholders the code fills in two spellings, a translation using either: attr-form.ts passes the
// object's name lower-cased for English's "Saved {what}." and as written for German's "{title} gespeichert.".
const SPELLINGS = { 'admin.attr.saved': { '{title}': '{what}' } };

// The languages: listed in languages.json, one directory each, English first.
const tags = readJSON(join(src, 'languages.json')) ?? [];
if (!Array.isArray(tags) || tags[0] !== 'en' || !tags.every((t) => typeof t === 'string' && /^[a-z]{2,3}(-[A-Za-z0-9]+)*$/.test(t))) {
  fail('i18n/languages.json: a list of language tags, "en" first, e.g. ["en", "de"]');
}
const dirs = readdirSync(src).filter((d) => statSync(join(src, d)).isDirectory());
for (const d of dirs) if (!tags.includes(d)) fail(`i18n/${d}/: not listed in i18n/languages.json`);
for (const t of tags) if (!dirs.includes(t)) fail(`i18n/languages.json: ${t} has no directory i18n/${t}/`);

/**
 * The language's name in itself, capitalised (Intl.DisplayNames, not written by hand). zh-Hans is 简体中文.
 */
function languageName(tag) {
  const name = new Intl.DisplayNames([tag], { type: 'language' }).of(tag) ?? tag;
  return name.charAt(0).toLocaleUpperCase(tag) + name.slice(1);
}
const languages = tags.map((tag) => ({ tag, name: languageName(tag) }));

/**
 * The plural categories lang uses for the integers 0 to 1000, and "other", the fallback every counted
 * entry carries (Polish uses it for fractions only): the backend's catalog check asks the same.
 */
function categories(lang) {
  const r = new Intl.PluralRules(lang);
  const set = new Set(['other']);
  for (let n = 0; n <= 1000; n++) set.add(r.select(n));
  return sorted(set);
}

const placeholders = (s) => sorted(s.match(PLACEHOLDER) ?? []);

// The catalogs: every language has the English keys, each entry English's shape and placeholders.
const catalogs = {};
// An app's override of a kit key: "tag|area" -> the keys it overrides (C15). Written as { "override": true, "value": "..." }.
const overrides = new Map();
for (const { area, file: areaFile, prefixes, bareKeys, allowMarkup } of AREAS) {
  catalogs[area] = {};
  for (const tag of tags) {
    const path = `i18n/${tag}/${areaFile}`;
    const c = existsSync(join(src, tag, areaFile)) ? readJSON(join(src, tag, areaFile)) : (fail(`${path}: missing`), undefined);
    if (!c) continue;
    if (typeof c !== 'object' || Array.isArray(c)) {
      fail(`${path}: not an object of entries`);
      continue;
    }
    overrides.set(`${tag}|${area}`, new Set());
    for (const [k, raw] of Object.entries(c)) {
      // An override is an app's own text for a kit key: { "override": true, "value": "..." }. Kit and server texts cannot
      // override; the value is unwrapped in place, so the rest of the generator sees a plain text.
      let v = raw;
      let overriding = false;
      if (raw && typeof raw === 'object' && !Array.isArray(raw) && 'override' in raw) {
        const shaped = raw.override === true && typeof raw.value === 'string' && Object.keys(raw).every((x) => x === 'override' || x === 'value');
        if (area === 'kit' || area === 'server' || !shaped) fail(`${path}: ${k} is an override only in an app's file, as { "override": true, "value": "..." }`);
        else { overrides.get(`${tag}|${area}`).add(k); overriding = true; v = raw.value; c[k] = v; }
      }
      // C14: the area prefix (app areas: the area's name; server and kit: their listed prefixes).
      const first = k.split('.')[0];
      const bare = !k.includes('.') && bareKeys && /^[a-z][a-z0-9_]*$/.test(k);
      // An override is named after the kit key it replaces, so the area prefix does not apply to it (C15 checks it instead).
      if (!bare && !overriding && (!k.includes('.') || !prefixes.includes(first))) {
        fail(`${path}: ${k} does not start with ${prefixes.length === 1 ? `"${prefixes[0]}."` : 'a prefix that i18n/config.json lists for this file'}`);
      }
      const ok =
        typeof v === 'string' ||
        (v && typeof v === 'object' && typeof v.other === 'string' && Object.entries(v).every(([f, s]) => CATEGORIES.includes(f) && typeof s === 'string'));
      if (!ok) fail(`${path}: ${k} is neither a text nor an object of plural forms with "other"`);
      // C13: no markup in any catalogue, the TypeScript ones included.
      else if (!allowMarkup && (typeof v === 'string' ? [v] : Object.values(v)).some((x) => MARKUP.test(x))) fail(`${path}: ${k} holds markup: entries are plain text`);
    }
    catalogs[area][tag] = c;
  }
  const en = catalogs[area].en;
  if (!en) continue;
  for (const tag of tags) {
    const c = catalogs[area][tag];
    if (!c) continue;
    const path = `i18n/${tag}/${areaFile}`;
    const want = categories(tag);
    for (const k of Object.keys(en)) if (!(k in c)) fail(`${path} lacks ${k}`);
    for (const [k, v] of Object.entries(c)) {
      if (!(k in en)) {
        fail(`${path}: ${k} is not in i18n/en/${areaFile}`);
        continue;
      }
      const ref = en[k];
      if ((typeof v === 'string') !== (typeof ref === 'string')) {
        fail(`${path}: ${k} is plural in one language only`);
        continue;
      }
      const refText = typeof ref === 'string' ? ref : ref.other;
      if (typeof v !== 'string') {
        const got = sorted(Object.keys(v));
        if (!same(got, want)) fail(`${path}: ${k} has forms ${got.join(', ')}; ${tag} uses ${want.join(', ')}`);
      }
      for (const s of typeof v === 'string' ? [v] : Object.values(v)) {
        const alias = SPELLINGS[k] ?? {};
        const got = sorted(placeholders(s).map((p) => alias[p] ?? p));
        const w = placeholders(refText);
        if (!same(got, w)) fail(`${path}: ${k} has placeholders ${got.join(' ') || 'none'}, English has ${w.join(' ') || 'none'}`);
      }
    }
  }
}

// The mails: every language the English templates, each naming the same fields.
const mails = {};
for (const tag of tags) {
  const dir = join(src, tag, 'mail');
  mails[tag] = existsSync(dir) ? Object.fromEntries(readdirSync(dir).filter((f) => f.endsWith('.txt')).sort().map((f) => [f, readFileSync(join(dir, f), 'utf8')])) : {};
}
const mailFields = (s) => sorted([...s.matchAll(MAIL_FIELD)].map((m) => m[1]));
for (const tag of tags) {
  const names = Object.keys(mails[tag]);
  const en = Object.keys(mails.en ?? {});
  if (!same(names, en)) fail(`i18n/${tag}/mail/: has ${names.join(', ') || 'nothing'}; i18n/en/mail/ has ${en.join(', ')}`);
  for (const f of names) {
    if (!mails.en?.[f]) continue;
    const got = mailFields(mails[tag][f]);
    const w = mailFields(mails.en[f]);
    if (!same(got, w)) fail(`i18n/${tag}/mail/${f}: uses ${got.join(' ')}, English uses ${w.join(' ')}`);
  }
}

// The literal-text scan (C12). A template holds no words a person reads outside the catalogue: no text
// node, and no static accessible name (aria-label, aria-description, title, placeholder, alt). State
// attributes (aria-invalid, aria-describedby) and data-* values are not read, so they are not scanned.
// The words that stay literal (brand names, example codes) and the files exempt from the scan are listed
// in i18n/allow.txt, one per line, with the reason in a comment above it; the list is reviewed in the diff.
const allow = readAllow(join(root, config.allow ?? 'i18n/allow.txt'));
function readAllow(path) {
  const literals = [];
  const files = new Set();
  if (!existsSync(path)) {
    fail('i18n/allow.txt: missing');
    return { literals, files };
  }
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    const t = line.trim();
    if (!t || t.startsWith('#')) continue;
    if (t.startsWith('file ')) files.add(t.slice(5).trim());
    else literals.push(t);
  }
  return { literals, files };
}
const STATIC_ATTR = /(?:^|[\s<])(aria-label|aria-description|title|placeholder|alt)\s*=\s*("([^"]*)"|'([^']*)')/g;
// A tag starts with a letter after "<" (a "<" in an expression does not), and runs to its ">" outside quotes.
const TAG = /<\/?[a-zA-Z!](?:"[^"]*"|'[^']*'|[^'">])*>/g;
const BLOCK = /@(?:else\s+if|if|for|switch|case|defer|placeholder|loading|error)\s*\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\)\s*\{|@(?:else|empty|default|placeholder|loading|error)\s*\{|@let\s[^;]*;/g;
/** The literal words of one template: the text a person reads, and the static accessible names. */
function literalText(html) {
  const found = [];
  // Comments, script and style bodies and every template action ({{ }}, @block) are not text as written.
  const clean = html
    .replace(/<!--[\s\S]*?-->/g, ' ')
    .replace(/<(script|style)\b[\s\S]*?<\/\1>/gi, ' ')
    .replace(/\{\{[\s\S]*?\}\}/g, ' ')
    .replace(BLOCK, ' ')
    .replace(/[{}]/g, ' ');
  for (const tag of clean.match(TAG) ?? []) {
    for (const m of tag.matchAll(STATIC_ATTR)) {
      const v = m[3] ?? m[4] ?? '';
      if (/[A-Za-z]/.test(v)) found.push(`${m[1]}="${v}"`);
    }
  }
  // Attribute syntax (name="value" pairs of a define's fragment), paths and query parameters are not words.
  const text = clean
    .replace(TAG, ' ')
    .replace(/&[a-zA-Z]+;|&#\d+;/g, ' ')
    .replace(/[\w:.-]+\s*=\s*"[^"]*"/g, ' ')
    .replace(/\/[\w./-]*/g, ' ')
    .replace(/[?&]\w+=?/g, ' ')
    .replace(/["'=]/g, ' ');
  for (const t of text.split(/\s{2,}|\n/)) if (/[A-Za-z]{2,}/.test(t)) found.push(t.trim());
  return found;
}
/** A found literal left after the allowed words are taken out still holds words: a violation. */
const isLiteral = (lit) => {
  let rest = lit.replace(/^\w+="/, '').replace(/"$/, '');
  // Whole words only: a word in the allow list does not excuse a longer name that contains it.
  for (const a of allow.literals) rest = rest.replace(new RegExp(`(?<![\\w.-])${a.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\w.-])`, 'g'), ' ');
  return /[A-Za-z]{2,}/.test(rest);
};

/** The template sources: .html files, and the inline templates of .ts files (not specs, not generated). */
function templateSources(dir) {
  const out = [];
  if (!existsSync(dir)) return out;
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== 'node_modules') out.push(...templateSources(p));
    } else if (e.name.endsWith('.html') && e.name !== 'index.html') {
      out.push({ file: p, html: readFileSync(p, 'utf8') });
    } else if (e.name.endsWith('.ts') && !e.name.endsWith('.spec.ts') && !e.name.includes('.generated.')) {
      for (const m of readFileSync(p, 'utf8').matchAll(/\btemplate:\s*`([\s\S]*?)`/g)) out.push({ file: p, html: m[1] });
    }
  }
  return out;
}
const goTemplates = (dir) => {
  const abs = join(root, dir);
  return existsSync(abs) ? readdirSync(abs).filter((f) => f.endsWith('.html')).map((f) => ({ file: join(abs, f), html: readFileSync(join(abs, f), 'utf8') })) : [];
};
const scanned = [
  ...(config.templates?.angular ?? []).flatMap((d) => templateSources(join(root, d))),
  ...(config.templates?.go ? goTemplates(config.templates.go) : []),
];
for (const { file, html } of scanned) {
  const rel = relative(root, file);
  if (allow.files.has(rel)) continue;
  for (const lit of literalText(html)) if (isLiteral(lit)) fail(`${rel}: literal text "${lit}": use a message key (or i18n/allow.txt)`);
}
for (const f of allow.files) if (!existsSync(join(root, f))) fail(`i18n/allow.txt: file ${f} does not exist`);

// Merge check (C15): the kit's keys and an app's keys merge into one catalogue at run time, so a key in both would
// silently override one of them. A key may be in the kit or in one app's file, not both. Server texts are not merged
// with the frontend (they are Go catalogues), and two apps never merge with each other, so they are not compared.
for (const tag of tags) {
  const kitKeys = new Set(Object.keys(catalogs.kit?.[tag] ?? {}));
  for (const { area } of AREAS) {
    if (area === 'kit' || area === 'server') continue;
    const ov = overrides.get(`${tag}|${area}`) ?? new Set();
    for (const k of Object.keys(catalogs[area]?.[tag] ?? {})) {
      if (kitKeys.has(k) && !ov.has(k)) fail(`i18n/${tag}: ${k} is in the kit and in ${area}: the two merge into one catalogue, so one would silently override the other (mark it { "override": true, "value": "..." } to override on purpose)`);
    }
    for (const k of ov) if (!kitKeys.has(k)) fail(`i18n/${tag}: ${k} is marked as an override in ${area}, but the kit has no such key`);
  }
}
if (errors.length) {
  for (const e of errors) console.error(`i18n: ${e}`);
  process.exit(1);
}

// The generated files, path -> content.
const files = new Map();
const MARK = 'Generated by frontend/scripts/i18n.mjs from i18n/: edit there, then run npm run i18n in frontend/.';
for (const tag of tags) {
  if (CATALOGS) files.set(`${CATALOGS}/${tag}.json`, JSON.stringify({ '//': MARK, ...catalogs.server[tag] }, null, 2) + '\n');
  if (MAILS) for (const [f, s] of Object.entries(mails[tag])) files.set(`${MAILS}/${tag}/${f}`, `{{/* ${MARK} */}}\n${s}`);
}
const goStrings = (xs) => xs.map((x) => JSON.stringify(x)).join(', ');
if (config.languages?.go) files.set(
  config.languages.go,
  `// Code generated by frontend/scripts/i18n.mjs from i18n/languages.json; DO NOT EDIT.

package i18n

// Offered are the offered languages in catalog order, English first: the source catalog, and the
// tag a matcher falls back to.
var Offered = []string{${goStrings(tags)}}

// Endonyms are the offered languages' names in themselves, as the language picker shows them.
var Endonyms = map[string]string{${languages.map((l) => `${JSON.stringify(l.tag)}: ${JSON.stringify(l.name)}`).join(', ')}}
`,
);
if (config.languages?.ts) files.set(
  config.languages.ts,
  `// ${MARK}

/** The languages the apps offer, in the sign-in pages' order (i18n/languages.json), each named in itself. */
export const LANGUAGES = [
${languages.map((l) => `  { tag: ${JSON.stringify(l.tag)}, name: ${JSON.stringify(l.name)} },`).join('\n')}
] as const;
`,
);
const tsEntry = (v) => (typeof v === 'string' ? JSON.stringify(v) : `{ ${Object.entries(v).map(([f, s]) => `${f}: ${JSON.stringify(s)}`).join(', ')} }`);
const tsObject = (c) => `{\n${Object.entries(c).map(([k, v]) => `  ${JSON.stringify(k)}: ${tsEntry(v)},`).join('\n')}\n}`;
const ident = (tag) => tag.replace(/-/g, '_');
for (const { area, out, kit, perLanguage } of APPS) {
  if (!out) continue;
  if (perLanguage) {
    // One module per language, so a page loads only the language it shows. `out` is a directory: en.ts (the typed
    // source, always statically importable: the fallback never waits), <tag>.ts for each other language, and
    // index.ts with loaders[tag]() that resolves to { messages }.
    const dir = out.replace(/\/$/, '');
    const head = `// ${MARK}\n// Source: i18n/<language>/${AREAS.find((a) => a.area === area).file}.\n`;
    files.set(`${dir}/en.ts`, `${head}import type { Catalogs, Translation } from '${kit}';\n\nexport const en = ${tsObject(catalogs[area].en)};\n\n/** The English catalog under the name every language module uses. */\nexport const messages = en;\n`);
    for (const t of tags.slice(1)) {
      files.set(`${dir}/${t}.ts`, `${head}import type { Translation } from '${kit}';\nimport type { en } from './en';\n\nexport const messages: Translation<typeof en> = ${tsObject(catalogs[area][t])};\n`);
    }
    const loaders = tags.map((t) => (t === tags[0] ? `  ${JSON.stringify(t)}: () => Promise.resolve({ messages: en }),` : `  ${JSON.stringify(t)}: () => import('./${t}'),`)).join('\n');
    files.set(`${dir}/index.ts`, `${head}import type { Translation } from '${kit}';\nimport { en } from './en';\n\n/** Each language's module, loaded on demand; English is always loaded. */\nexport const loaders: Record<string, () => Promise<{ messages: Translation<typeof en> }>> = {\n${loaders}\n};\n`);
    continue;
  }
  const parts = [
    `// ${MARK}\n// Source: i18n/<language>/${AREAS.find((a) => a.area === area).file}.\nimport type { Catalogs, Translation } from '${kit}';\n`,
    `export const en = ${tsObject(catalogs[area].en)};\n`,
    ...tags.slice(1).map((t) => `export const ${ident(t)}: Translation<typeof en> = ${tsObject(catalogs[area][t])};\n`),
    `/** Every offered language's catalog. */\nexport const catalogs: Catalogs<typeof en> = { ${tags.map((t) => (t === ident(t) ? t : `'${t}': ${ident(t)}`)).join(', ')} };\n`,
  ];
  files.set(out, parts.join('\n'));
}

// Generated files no language produces any more: a removed language or mail.
const stale = [];
const listDir = (d) => (existsSync(join(root, d)) ? readdirSync(join(root, d)) : []);
if (CATALOGS) for (const f of listDir(CATALOGS)) if (f.endsWith('.json') && !files.has(`${CATALOGS}/${f}`)) stale.push(`${CATALOGS}/${f}`);
if (MAILS) for (const t of listDir(MAILS)) for (const f of listDir(`${MAILS}/${t}`)) if (!files.has(`${MAILS}/${t}/${f}`)) stale.push(`${MAILS}/${t}/${f}`);

const changed = [...files].filter(([p, s]) => !existsSync(join(root, p)) || readFileSync(join(root, p), 'utf8') !== s).map(([p]) => p);
if (check) {
  if (changed.length || stale.length) {
    for (const p of changed) console.error(`i18n: ${p} differs from i18n/`);
    for (const p of stale) console.error(`i18n: ${p} comes from no file in i18n/`);
    console.error('i18n: the generated files are stale: run npm run i18n in frontend/ (never edit them by hand)');
    process.exit(1);
  }
} else {
  for (const p of changed) {
    mkdirSync(dirname(join(root, p)), { recursive: true });
    writeFileSync(join(root, p), files.get(p));
  }
  for (const p of stale) rmSync(join(root, p));
  for (const p of [...changed, ...stale]) console.log(`i18n: ${stale.includes(p) ? 'removed' : 'wrote'} ${p}`);
}
