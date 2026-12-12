// The code boxes' script (backend/internal/web/static/code.js), run in a vm context with a minimal
// document: the mail code's alphabet by default, the device's user code's from the pair's data
// attributes (device-code design.md Decision 2). No dependency: node --test scripts/code.test.mjs.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const source = readFileSync(new URL('../../backend/internal/web/static/code.js', import.meta.url), 'utf8');

// box is an input with the events code.js listens to.
function box() {
  const handlers = {};
  return {
    value: '', selectionStart: 0, selectionEnd: 0, maxLength: 9, focused: false,
    addEventListener(type, fn) { handlers[type] = fn; },
    focus() { this.focused = true; },
    fire(type, e = {}) { handlers[type]({ preventDefault() {}, ...e }); },
  };
}

// page runs code.js over one pair with attrs as its data attributes and returns its boxes.
function page(attrs = {}) {
  const first = box(), second = box();
  const pair = {
    getAttribute: (n) => (n in attrs ? attrs[n] : null),
    querySelectorAll: () => [first, second],
  };
  const document = { querySelectorAll: () => [pair] };
  vm.runInNewContext(source, { document, window: {}, RegExp });
  return { first, second };
}

const paste = (b, text) => b.fire('paste', { clipboardData: { getData: () => text } });

test('mail code: lower case, digits kept, a pasted code spread over both boxes', () => {
  const { first, second } = page();
  paste(first, 'AB2C-D3EF');
  assert.equal(first.value, 'ab2c');
  assert.equal(second.value, 'd3ef');
});

test('mail code: a leading digit is dropped', () => {
  const { first } = page({ 'data-alphabet': '23456789abcdefghjkmnpqrstuvwxyz', 'data-case': 'lower' });
  first.value = '4ab';
  first.fire('input');
  assert.equal(first.value, 'ab');
});

test('device code: upper case, its letters only', () => {
  const { first, second } = page({ 'data-alphabet': 'BCDFGHJKLMNPQRSTVWXZ', 'data-case': 'upper' });
  paste(first, 'kdrt wqpl');
  assert.equal(first.value, 'KDRT');
  assert.equal(second.value, 'WQPL');
  second.value = 'wqa1';
  second.fire('input');
  assert.equal(second.value, 'WQ');
});

test('device code: typing four letters moves to the second box', () => {
  const { first, second } = page({ 'data-alphabet': 'BCDFGHJKLMNPQRSTVWXZ', 'data-case': 'upper' });
  first.value = 'kdrt';
  first.selectionStart = 4;
  first.fire('input');
  assert.equal(first.value, 'KDRT');
  assert.ok(second.focused);
});
