#!/usr/bin/env node
// Copies the shared stylesheets (frontend/shared-ui/styles) into the server's copy (backend/internal/web/static/shared)
// byte for byte (openspec change shared-ui-go-sync). go:embed cannot read outside backend/, so the binary
// carries this copy, and the copy is committed.
//
// Usage:
//   node scripts/sync-shared-css.mjs           writes the copy (removes files the source no longer has)
//   node scripts/sync-shared-css.mjs --check   writes nothing; exits 1 on a missing, extra or changed file
//
// frontend/scripts/check.sh runs --check. Needs no package and no network.

import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const source = resolve(frontend, 'shared-ui/styles');
const target = resolve(frontend, '../backend/internal/web/static/shared');
const check = process.argv.includes('--check');

// Every regular file under dir, as paths relative to dir, sorted.
const files = (dir) => {
  if (!existsSync(dir)) return [];
  const out = [];
  const walk = (d) => {
    for (const name of readdirSync(d).sort()) {
      const p = join(d, name);
      if (statSync(p).isDirectory()) walk(p);
      else out.push(relative(dir, p));
    }
  };
  walk(dir);
  return out;
};

if (!check) {
  rmSync(target, { recursive: true, force: true });
  mkdirSync(target, { recursive: true });
  cpSync(source, target, { recursive: true });
  process.exit(0);
}

const want = files(source);
const have = files(target);
const problems = [];
for (const f of want) {
  if (!have.includes(f)) problems.push(`missing: ${f}`);
  else if (!readFileSync(join(source, f)).equals(readFileSync(join(target, f)))) problems.push(`changed: ${f}`);
}
for (const f of have) if (!want.includes(f)) problems.push(`extra: ${f}`);

if (problems.length > 0) {
  console.error(`shared-css: backend/internal/web/static/shared is not a copy of frontend/shared-ui/styles (run node scripts/sync-shared-css.mjs in frontend/):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
