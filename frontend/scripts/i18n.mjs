// The translation generator (openspec change i18n-source): reads i18n/ at the repository root, the one
// place the texts live, checks it, and writes every language file the code reads. No dependency.
//
//   node scripts/i18n.mjs          check i18n/, then write the generated files (npm run i18n)
//   node scripts/i18n.mjs --check  check i18n/, then fail if a generated file differs or is stale
//
// i18n/languages.json   the offered languages in order, English first: [{ "tag", "name" }]
// i18n/<tag>/signin.json the sign-in pages and Go's messages  -> backend/internal/i18n/catalogs/<tag>.json
// i18n/<tag>/mail/*.txt  the mails                             -> backend/internal/mail/templates/<tag>/
// i18n/<tag>/kit.json    the apps' shared words                -> frontend/projects/kit/src/messages.generated.ts
// i18n/<tag>/profile.json My profile                           -> frontend/projects/profile/src/app/messages.generated.ts
// i18n/<tag>/admin.json  the admin app                         -> frontend/projects/admin/src/app/messages.generated.ts
// languages.json also writes backend/internal/i18n/languages.go and frontend/projects/kit/src/languages.generated.ts.
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '../..');
const src = join(root, 'i18n');
const check = process.argv.includes('--check');
const errors = [];
const fail = (msg) => errors.push(msg);

/** The catalog areas: the source file's name, and where it goes. */
const APPS = [
  { area: 'kit', out: 'frontend/projects/kit/src/messages.generated.ts', kit: './i18n' },
  { area: 'profile', out: 'frontend/projects/profile/src/app/messages.generated.ts', kit: '@idp/kit' },
  { area: 'admin', out: 'frontend/projects/admin/src/app/messages.generated.ts', kit: '@idp/kit' },
];
const AREAS = ['signin', ...APPS.map((a) => a.area)];
const CATALOGS = 'backend/internal/i18n/catalogs';
const MAILS = 'backend/internal/mail/templates';
const CATEGORIES = ['zero', 'one', 'two', 'few', 'many', 'other'];
const PLACEHOLDER = /\{[A-Za-z_]+\}/g;
const MAIL_FIELD = /\{\{[^}]*?(\.[A-Z]\w*)/g;
// Placeholders the code fills in two spellings, a translation using either: attr-form.ts passes the
// object's name lower-cased for English's "Saved {what}." and as written for German's "{title} gespeichert.".
const SPELLINGS = { 'admin:attr.saved': { '{title}': '{what}' } };

const readJSON = (path) => {
  try {
    return JSON.parse(readFileSync(path, 'utf8'));
  } catch (e) {
    fail(`${relative(root, path)}: ${e.message}`);
    return undefined;
  }
};
const sorted = (xs) => [...new Set(xs)].sort();
const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);

// The languages: listed in languages.json, one directory each, English first.
const languages = readJSON(join(src, 'languages.json')) ?? [];
const tags = languages.map((l) => l.tag);
if (!Array.isArray(languages) || tags[0] !== 'en') fail('i18n/languages.json: a list of { "tag", "name" }, "en" first');
for (const l of languages) if (!/^[a-z]{2,3}(-[A-Za-z0-9]+)*$/.test(l.tag ?? '') || !l.name) fail(`i18n/languages.json: bad entry ${JSON.stringify(l)}`);
const dirs = readdirSync(src).filter((d) => statSync(join(src, d)).isDirectory());
for (const d of dirs) if (!tags.includes(d)) fail(`i18n/${d}/: not listed in i18n/languages.json`);
for (const t of tags) if (!dirs.includes(t)) fail(`i18n/languages.json: ${t} has no directory i18n/${t}/`);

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

// The catalogs: every language the English keys, each entry English's shape and placeholders.
const catalogs = {};
for (const area of AREAS) {
  catalogs[area] = {};
  for (const tag of tags) {
    const file = `i18n/${tag}/${area}.json`;
    const c = existsSync(join(root, file)) ? readJSON(join(root, file)) : (fail(`${file}: missing`), undefined);
    if (!c) continue;
    if (typeof c !== 'object' || Array.isArray(c)) {
      fail(`${file}: not an object of entries`);
      continue;
    }
    for (const [k, v] of Object.entries(c)) {
      const ok =
        typeof v === 'string' ||
        (v && typeof v === 'object' && typeof v.other === 'string' && Object.entries(v).every(([f, s]) => CATEGORIES.includes(f) && typeof s === 'string'));
      if (!ok) fail(`${file}: ${k} is neither a text nor an object of plural forms with "other"`);
    }
    catalogs[area][tag] = c;
  }
  const en = catalogs[area].en;
  if (!en) continue;
  for (const tag of tags) {
    const c = catalogs[area][tag];
    if (!c) continue;
    const file = `i18n/${tag}/${area}.json`;
    const want = categories(tag);
    for (const k of Object.keys(en)) if (!(k in c)) fail(`${file} lacks ${k}`);
    for (const [k, v] of Object.entries(c)) {
      if (!(k in en)) {
        fail(`${file}: ${k} is not in i18n/en/${area}.json`);
        continue;
      }
      const ref = en[k];
      if ((typeof v === 'string') !== (typeof ref === 'string')) {
        fail(`${file}: ${k} is plural in one language only`);
        continue;
      }
      const refText = typeof ref === 'string' ? ref : ref.other;
      if (typeof v !== 'string') {
        const got = sorted(Object.keys(v));
        if (!same(got, want)) fail(`${file}: ${k} has forms ${got.join(', ')}; ${tag} uses ${want.join(', ')}`);
      }
      for (const s of typeof v === 'string' ? [v] : Object.values(v)) {
        const alias = SPELLINGS[`${area}:${k}`] ?? {};
        const got = sorted(placeholders(s).map((p) => alias[p] ?? p));
        const w = placeholders(refText);
        if (!same(got, w)) fail(`${file}: ${k} has placeholders ${got.join(' ') || 'none'}, English has ${w.join(' ') || 'none'}`);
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

if (errors.length) {
  for (const e of errors) console.error(`i18n: ${e}`);
  process.exit(1);
}

// The generated files, path -> content.
const files = new Map();
const MARK = 'Generated by frontend/scripts/i18n.mjs from i18n/: edit there, then run npm run i18n in frontend/.';
for (const tag of tags) {
  files.set(`${CATALOGS}/${tag}.json`, JSON.stringify({ '//': MARK, ...catalogs.signin[tag] }, null, 2) + '\n');
  for (const [f, s] of Object.entries(mails[tag])) files.set(`${MAILS}/${tag}/${f}`, `{{/* ${MARK} */}}\n${s}`);
}
const goStrings = (xs) => xs.map((x) => JSON.stringify(x)).join(', ');
files.set(
  'backend/internal/i18n/languages.go',
  `// Code generated by frontend/scripts/i18n.mjs from i18n/languages.json; DO NOT EDIT.

package i18n

// Offered are the offered languages in catalog order, English first: the source catalog, and the
// tag a matcher falls back to.
var Offered = []string{${goStrings(tags)}}

// Endonyms are the offered languages' names in themselves, as the language picker shows them.
var Endonyms = map[string]string{${languages.map((l) => `${JSON.stringify(l.tag)}: ${JSON.stringify(l.name)}`).join(', ')}}
`,
);
files.set(
  'frontend/projects/kit/src/languages.generated.ts',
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
for (const { area, out, kit } of APPS) {
  const parts = [
    `// ${MARK}\n// Source: i18n/<language>/${area}.json.\nimport type { Catalogs, Translation } from '${kit}';\n`,
    `export const en = ${tsObject(catalogs[area].en)};\n`,
    ...tags.slice(1).map((t) => `export const ${ident(t)}: Translation<typeof en> = ${tsObject(catalogs[area][t])};\n`),
    `/** Every offered language's catalog. */\nexport const catalogs: Catalogs<typeof en> = { ${tags.map((t) => (t === ident(t) ? t : `'${t}': ${ident(t)}`)).join(', ')} };\n`,
  ];
  files.set(out, parts.join('\n'));
}

// Generated files no language produces any more: a removed language or mail.
const stale = [];
const listDir = (d) => (existsSync(join(root, d)) ? readdirSync(join(root, d)) : []);
for (const f of listDir(CATALOGS)) if (f.endsWith('.json') && !files.has(`${CATALOGS}/${f}`)) stale.push(`${CATALOGS}/${f}`);
for (const t of listDir(MAILS)) for (const f of listDir(`${MAILS}/${t}`)) if (!files.has(`${MAILS}/${t}/${f}`)) stale.push(`${MAILS}/${t}/${f}`);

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
