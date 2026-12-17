// The boundary of frontend/shared-ui/ (openspec shared-ui-foundation, spec "Shared UI boundary"): a file under frontend/shared-ui/
// may not reach outside it by a relative path, and may not name a picoidp word. Node built-ins only.
//
//   node scripts/check-shared-ui.mjs [dir]     dir defaults to shared-ui; exit 1 on any violation
//   --baseline FILE   the known violations, counted per file and rule (scripts/shared-ui-boundary.baseline.json).
//                     A count above the baseline fails. A count below it fails too, so the baseline is lowered
//                     as names are renamed (openspec shared-ui-foundation: the baseline is the "not yet enforced" record).
import { readdirSync, readFileSync, existsSync } from 'node:fs';
import { join, dirname, resolve, relative, sep, extname } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = join(dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);
const baselineAt = args.includes('--baseline') ? resolve(args[args.indexOf('--baseline') + 1]) : null;
const dirArg = args.find((a, i) => !a.startsWith('--') && args[i - 1] !== '--baseline');
const root = resolve(dirArg ?? join(frontend, 'shared-ui'));

// Words that only picoidp has. The product name, its classes (idp-), its alias (@idp/), its routes.
const forbidden = [
  { id: 'idp-prefix', re: /(?<![\w-])idp-[\w-]/g },
  { id: 'idp-alias', re: /@idp\//g },
  { id: 'api-path', re: /\/api\//g },
  { id: 'app-path', re: /["'`(\s]\/(?:admin|profile)(?=[\/"'`\s)?#]|$)/g },
  { id: 'product-name', re: /picoidp/gi },
];

const walk = (dir, out = []) => {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name.startsWith('.') || entry.name === 'node_modules') continue;
    const path = join(dir, entry.name);
    if (entry.isDirectory()) walk(path, out);
    else if (['.ts', '.css', '.html', '.mjs', '.js', '.md'].includes(extname(entry.name))) out.push(path);
  }
  return out;
};

// A relative import or link that climbs out of the folder: "../" that leaves root.
const escapes = (file, text) => {
  const hits = [];
  for (const m of text.matchAll(/(?:from\s+|import\s*\(\s*|import\s+|href\s*=\s*|src\s*=\s*|url\(\s*)["']?(\.\.?\/[^"'`)\s]*)/g)) {
    const target = resolve(dirname(file), m[1]);
    const rel = relative(root, target);
    if (rel === '..' || rel.startsWith('..' + sep) || rel.startsWith('/')) hits.push({ rule: 'escape', text: m[1] });
  }
  return hits;
};

if (!existsSync(root)) {
  console.error(`check-shared-ui: ${root} does not exist; the check cannot run`);
  process.exit(1);
}

const files = walk(root).sort();
if (files.length === 0) {
  console.error(`check-shared-ui: no files under ${root}; the check cannot run`);
  process.exit(1);
}

const violations = [];
for (const file of files) {
  const rel = relative(root, file).split(sep).join('/');
  const text = readFileSync(file, 'utf8');
  for (const v of escapes(file, text)) violations.push({ file: rel, line: 0, ...v });
  for (const rule of forbidden) {
    for (const m of text.matchAll(rule.re)) {
      const line = text.slice(0, m.index).split('\n').length;
      violations.push({ file: rel, line, rule: rule.id, text: m[0].trim() });
    }
  }
}

// Count per file and rule, then compare with the baseline (if one is given).
const counts = {};
for (const v of violations) {
  counts[v.file] ??= {};
  counts[v.file][v.rule] = (counts[v.file][v.rule] ?? 0) + 1;
}
const baseline = baselineAt && existsSync(baselineAt) ? JSON.parse(readFileSync(baselineAt, 'utf8')) : {};
const over = violations.filter((v) => counts[v.file][v.rule] > (baseline[v.file]?.[v.rule] ?? 0));
// A baseline count above the current one is a rename that landed: fail until the baseline is lowered.
const stale = [];
for (const [file, rules] of Object.entries(baseline)) {
  for (const [rule, allowed] of Object.entries(rules)) {
    const now = counts[file]?.[rule] ?? 0;
    if (now < allowed) stale.push(`${file} ${rule}: baseline ${allowed}, now ${now}`);
  }
}
if (over.length > 0) {
  for (const v of over) console.error(`${v.file}:${v.line}: ${v.rule}: ${v.text}`);
  console.error(`check-shared-ui: ${over.length} violation(s) above the baseline in ${files.length} file(s)`);
  process.exit(1);
}
if (stale.length > 0) {
  console.error(`check-shared-ui: lower the baseline (scripts/shared-ui-boundary.baseline.json):\n  ${stale.join('\n  ')}`);
  process.exit(1);
}
console.log(`check-shared-ui: ok, ${files.length} file(s) under ${relative(process.cwd(), root) || '.'}, ` +
  `${violations.length} known violation(s) in the baseline`);
