// The CSS check (picorules ci-ux.md sections 2.5, 2.6 and 7, rule C2 and C3 for colours and font sizes):
// the stylesheets of frontend/projects may not hold a literal colour, and every var(--name) must name a
// custom property that some stylesheet defines. Node built-ins only, no dependency.
//
//   node scripts/check-css.mjs          check frontend/projects/**/*.css, exit 1 on any violation
//
// Rules:
//   hex-colour   #rgb, #rgba, #rrggbb or #rrggbbaa outside the token file
//   rgb-hsl      rgb(), rgba(), hsl() or hsla() outside the token file (light-dark() is allowed)
//   font-px      font-size (or a custom property named *font-size*) given in px outside the token file
//   undef-var    var(--name) where no stylesheet in frontend/projects declares --name (a fallback
//                var(--name, x) is reported only when the name itself is undefined)
// Comments are ignored. The token file is the only stylesheet exempt from the literal rules; it is
// still scanned for definitions. Spacing, radius, shadow and breakpoint literals (rest of section 2.5 and
// 2.7) are not in this script yet; the exceptions of section 2.5.2 do not matter for the four rules above.
import { readdirSync, readFileSync, existsSync } from 'node:fs';
import { join, relative, dirname, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = join(dirname(fileURLToPath(import.meta.url)), '..');
const projects = join(frontend, 'projects');
// The kit's stylesheets come from the installed pico-uikit package: the check reads them too.
const kitStyles = join(frontend, 'node_modules', '@pico', 'pico-uikit', 'styles');
const tokenFile = join(kitStyles, 'tokens.css');

const walk = (dir, out = []) => {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name.startsWith('.')) continue;
    const path = join(dir, entry.name);
    if (entry.isDirectory()) walk(path, out);
    else if (entry.name.endsWith('.css')) out.push(path);
  }
  return out;
};

if (!existsSync(projects) || !existsSync(tokenFile)) {
  console.error(`check-css: ${relative(frontend, tokenFile)} or frontend/projects is missing; the check cannot run`);
  process.exit(1);
}

const files = [...walk(projects), ...walk(kitStyles)].sort();
if (files.length === 0) {
  console.error('check-css: no stylesheets found under frontend/projects; the check cannot run');
  process.exit(1);
}

// Blank out comments but keep newlines, so line numbers stay true.
const stripComments = (text) => text.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, ' '));

const lineOf = (text, index) => text.slice(0, index).split('\n').length;

const rules = [
  { id: 'hex-colour', re: /#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})(?![\w-])/g },
  { id: 'rgb-hsl', re: /(?<![\w-])(?:rgba?|hsla?)\(/gi },
  // a declaration whose property is font-size or a custom property containing font-size, then the value
  { id: 'font-px', re: /(?<![\w-])(?:--[\w-]*font-size[\w-]*|font-size)\s*:[^;{}]*?\b\d*\.?\d+px\b/g },
];

// Custom properties that the server writes at run time, in each theme's stylesheet (backend/internal/web/theme.go,
// /theme/{key}.css), so no file here declares them. The kit reads them with a fallback-free var(). Keep in step with theme.go.
// The kit's components set these per element, with style bindings in node_modules/@pico/pico-uikit/fesm2022 (not in a stylesheet):
// --kit-ratio (a field's share of a group row), --kit-cols (a table's columns), --swatch (a colour preset's colour).
const served = ['accent', 'accent-hover', 'accent-on', 'accent-text', 'accent-text-dark', 'kit-ratio', 'kit-cols', 'swatch'];
const defined = new Set(served);
const uses = [];
const violations = [];
const tokenRel = relative(frontend, tokenFile);

// The literal rules are for the apps' stylesheets; the kit's own are read only for the names they define and use.
const appFiles = new Set(walk(projects));

for (const file of files) {
  const rel = relative(frontend, file).split(sep).join('/');
  const text = stripComments(readFileSync(file, 'utf8'));

  for (const m of text.matchAll(/(?<![\w-])--([\w-]+)\s*:/g)) defined.add(m[1]);
  for (const m of text.matchAll(/var\(\s*--([\w-]+)/g)) uses.push({ name: m[1], file: rel, line: lineOf(text, m.index) });

  if (file === tokenFile || !appFiles.has(file)) continue;
  for (const rule of rules) {
    for (const m of text.matchAll(rule.re)) {
      violations.push({ file: rel, line: lineOf(text, m.index), rule: rule.id, text: m[0].trim() });
    }
  }
}

for (const u of uses) {
  if (!defined.has(u.name)) violations.push({ file: u.file, line: u.line, rule: 'undef-var', text: `var(--${u.name})` });
}

violations.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);

if (violations.length > 0) {
  for (const v of violations) console.error(`${v.file}:${v.line}: ${v.rule}: ${v.text}`);
  console.error(`check-css: ${violations.length} violation(s) in ${files.length} stylesheet(s); tokens belong in ${tokenRel}`);
  process.exit(1);
}
console.log(`check-css: ok, ${files.length} stylesheet(s), ${defined.size} custom properties, ${uses.length} var() uses`);
