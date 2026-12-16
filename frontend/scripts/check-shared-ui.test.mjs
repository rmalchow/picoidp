// The boundary check's own test (openspec shared-ui-foundation, task 3.2): on a clean fixture it passes, and on
// fixtures that break each rule it fails, naming the file. Node's test runner, no dependency.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const script = join(dirname(fileURLToPath(import.meta.url)), 'check-shared-ui.mjs');

const fixture = (files) => {
  const dir = mkdtempSync(join(tmpdir(), 'shared-ui-'));
  for (const [name, text] of Object.entries(files)) {
    mkdirSync(join(dir, name, '..'), { recursive: true });
    writeFileSync(join(dir, name), text);
  }
  return dir;
};

const run = (dir) => spawnSync(process.execPath, [script, dir], { encoding: 'utf8' });

test('a clean folder passes', () => {
  const dir = fixture({ 'styles/a.css': '.kit-card { color: var(--color-text); }\n', 'angular/index.ts': 'export const x = 1;\n' });
  try {
    const r = run(dir);
    assert.equal(r.status, 0, r.stderr);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test('an import out of the folder fails, naming the file', () => {
  const dir = fixture({ 'angular/bad.ts': "import { Admin } from '../../frontend/projects/admin/src/app/app';\n" });
  try {
    const r = run(dir);
    assert.equal(r.status, 1);
    assert.match(r.stderr, /angular\/bad\.ts:\d+: escape/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test('a picoidp class name fails, naming the file and the name', () => {
  const dir = fixture({ 'styles/bad.css': '.idp-card { padding: 0; }\n' });
  try {
    const r = run(dir);
    assert.equal(r.status, 1);
    assert.match(r.stderr, /styles\/bad\.css:1: idp-prefix: idp-c/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test('an api path and the product name fail', () => {
  const dir = fixture({ 'angular/bad.ts': "fetch('/api/me');\n// PicoIDP\n" });
  try {
    const r = run(dir);
    assert.equal(r.status, 1);
    assert.match(r.stderr, /api-path/);
    assert.match(r.stderr, /product-name/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test('a count above the baseline fails, a count below it asks for the baseline to be lowered', () => {
  const dir = fixture({ 'styles/bad.css': '.idp-a{}\n.idp-b{}\n' });
  const base = join(dir, 'baseline.json');
  try {
    writeFileSync(base, JSON.stringify({ 'styles/bad.css': { 'idp-prefix': 1 } }));
    const over = spawnSync(process.execPath, [script, dir, '--baseline', base], { encoding: 'utf8' });
    assert.equal(over.status, 1);
    writeFileSync(base, JSON.stringify({ 'styles/bad.css': { 'idp-prefix': 3 } }));
    const under = spawnSync(process.execPath, [script, dir, '--baseline', base], { encoding: 'utf8' });
    assert.equal(under.status, 1);
    assert.match(under.stderr, /lower the baseline/);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});
