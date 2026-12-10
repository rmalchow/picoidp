// The browser key script of "Remember me" (backend/internal/web/static/remember.js), run in a vm
// context with a minimal document, an in-memory IndexedDB and Node's WebCrypto (remember-me
// design.md Decision 17). No dependency: node --test scripts/remember.test.mjs.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { webcrypto } from 'node:crypto';
import vm from 'node:vm';

const source = readFileSync(new URL('../../backend/internal/web/static/remember.js', import.meta.url), 'utf8');

// An in-memory IndexedDB: one database of object stores of Maps; values kept by reference, as a
// structured clone of a CryptoKey keeps the key.
function fakeIndexedDB({ hang = false, racing = null } = {}) {
  const dbs = new Map();
  const later = (fn) => setTimeout(fn, 0);
  return {
    dbs,
    open(name) {
      const req = {};
      if (hang) return req; // never answers
      later(() => {
        let fresh = false;
        if (!dbs.has(name)) {
          dbs.set(name, new Map());
          fresh = true;
        }
        const stores = dbs.get(name);
        const db = {
          createObjectStore(s) { stores.set(s, new Map()); },
          transaction(s) {
            const tx = {};
            tx.objectStore = () => ({
              get(k) {
                const r = {};
                later(() => { r.result = stores.get(s).get(k); r.onsuccess && r.onsuccess(); });
                return r;
              },
              // add: another tab's pair (racing) lands first, as in a race between two tabs.
              add(v, k) {
                const r = {};
                if (racing && !stores.get(s).has(k)) stores.get(s).set(k, racing);
                if (stores.get(s).has(k)) {
                  later(() => { r.error = { name: 'ConstraintError' }; r.onerror && r.onerror({ preventDefault() {} }); });
                } else {
                  stores.get(s).set(k, v);
                  later(() => tx.oncomplete && tx.oncomplete());
                }
                return r;
              },
            });
            return tx;
          },
        };
        req.result = db;
        if (fresh && req.onupgradeneeded) req.onupgradeneeded();
        req.onsuccess && req.onsuccess();
      });
      return req;
    },
  };
}

// A form of named fields; submit() records the values posted.
function fakeForm(fields, attrs = {}) {
  const listeners = [];
  const elements = {};
  const form = {
    elements,
    posted: null,
    attrs,
    getAttribute: (n) => (n in attrs ? attrs[n] : null),
    hasAttribute: (n) => n in attrs,
    addEventListener: (ev, fn) => ev === 'submit' && listeners.push(fn),
    submit() {
      form.posted = Object.fromEntries(Object.entries(elements).map(([k, f]) => [k, f.type === 'checkbox' ? f.checked : f.value]));
    },
    // A press of the submit button: listeners first, then the post unless prevented.
    press() {
      let prevented = false;
      const e = { preventDefault: () => { prevented = true; } };
      listeners.forEach((fn) => fn(e));
      if (!prevented) form.submit();
    },
    button: { hidden: false },
    querySelector: (sel) => (sel === 'button' ? form.button : null),
  };
  for (const [name, f] of Object.entries(fields)) {
    elements[name] = { name, type: 'hidden', value: '', ...f };
  }
  return form;
}

// A page: forms, the box (in the first form) or none; returns the vm context.
function page({ forms, box = null, resume = null, crypto = webcrypto, indexedDB = fakeIndexedDB() }) {
  const document = {
    querySelector(sel) {
      if (sel === 'input[type=checkbox][name=remember]') return box;
      if (sel === 'form[data-resume]') return resume;
      return null;
    },
    querySelectorAll: (sel) => (sel === 'form' ? forms : []),
  };
  const ctx = { document, TextEncoder, btoa, atob, Promise, setTimeout, clearTimeout, Uint8Array };
  if (crypto) ctx.crypto = crypto;
  if (indexedDB) ctx.indexedDB = indexedDB;
  ctx.window = ctx;
  vm.createContext(ctx);
  vm.runInContext(source, ctx);
  return { ctx, indexedDB };
}

function boxPage(opts = {}) {
  const label = { hidden: true };
  const box = { type: 'checkbox', name: 'remember', checked: !!opts.checked, parentElement: label, listeners: [] };
  box.addEventListener = (ev, fn) => box.listeners.push(fn);
  box.toggle = () => { box.checked = !box.checked; box.listeners.forEach((fn) => fn()); };
  const main = fakeForm({ login: { value: 'alice' }, remember: box, remember_key: {} });
  delete main.elements.remember.value;
  main.elements.remember = box;
  const passkey = fakeForm({ credential: {}, remember: {}, remember_key: {} });
  const other = fakeForm({ return: { value: '/profile/' } });
  const p = page({ forms: [main, passkey, other], box, ...opts });
  return { ...p, box, label, main, passkey, other };
}

const settle = (ctx) => ctx.window.idpRemember.ready;
const fromB64u = (s) => Buffer.from(s, 'base64url');

test('box hidden without WebCrypto or IndexedDB, shown with both', async () => {
  for (const opts of [{ crypto: null }, { indexedDB: null }]) {
    const { ctx, label } = boxPage(opts);
    await settle(ctx);
    assert.equal(label.hidden, true);
  }
  const { ctx, label } = boxPage();
  await settle(ctx);
  assert.equal(label.hidden, false);
});

test('ticking fills every form with a P-256 SPKI, made once and reused', async () => {
  const { ctx, box, main, passkey, indexedDB } = boxPage();
  await settle(ctx);
  box.toggle();
  await settle(ctx);
  const spki = main.elements.remember_key.value;
  assert.ok(spki);
  assert.equal(passkey.elements.remember_key.value, spki);
  assert.equal(passkey.elements.remember.value, '1');
  const pub = await webcrypto.subtle.importKey('spki', fromB64u(spki), { name: 'ECDSA', namedCurve: 'P-256' }, true, ['verify']);
  assert.equal(pub.algorithm.namedCurve, 'P-256');
  const pair = indexedDB.dbs.get('idp-remember').get('keys').get('browser');
  assert.equal(pair.privateKey.extractable, false);
  await assert.rejects(webcrypto.subtle.exportKey('pkcs8', pair.privateKey));
  // Unticked: the key leaves the forms; ticked again: the same key.
  box.toggle();
  assert.equal(main.elements.remember_key.value, '');
  assert.equal(passkey.elements.remember.value, '');
  box.toggle();
  await settle(ctx);
  assert.equal(main.elements.remember_key.value, spki);
  // Another page in the same browser reuses the stored key.
  const again = boxPage({ checked: true, indexedDB });
  await settle(again.ctx);
  assert.equal(again.main.elements.remember_key.value, spki);
});

test('a submit before the key is ready waits for it', async () => {
  const { ctx, box, main } = boxPage();
  await settle(ctx);
  box.toggle();
  main.press();
  assert.equal(main.posted, null);
  await settle(ctx);
  await new Promise((r) => setTimeout(r, 0));
  assert.ok(main.posted);
  assert.ok(main.posted.remember_key);
});

test('ready settles where the browser has no key store', async () => {
  const { ctx } = boxPage({ crypto: null });
  await settle(ctx);
  const resume = resumePage({ indexedDB: null });
  await settle(resume.ctx);
  assert.equal(resume.form.button.hidden, false);
});

function resumePage(opts = {}) {
  const form = fakeForm({ return: { value: '/profile/' }, challenge: { value: 'Y2hhbGxlbmdl' }, signature: {} },
    { 'data-resume': '', 'data-id': '0193A5C4-0000-7000-8000-0000000000AA', ...(opts.manual ? { 'data-manual': '' } : {}) });
  const p = page({ forms: [form], resume: form, ...opts });
  return { ...p, form };
}

test('the resume page signs challenge:id, id in lowercase, and posts', async () => {
  const idb = fakeIndexedDB();
  const made = boxPage({ checked: true, indexedDB: idb });
  await settle(made.ctx);
  const spki = made.main.elements.remember_key.value;
  const { ctx, form } = resumePage({ indexedDB: idb });
  assert.equal(form.button.hidden, true);
  await settle(ctx);
  assert.ok(form.posted);
  const sig = fromB64u(form.posted.signature);
  assert.equal(sig.length, 64);
  const pub = await webcrypto.subtle.importKey('spki', fromB64u(spki), { name: 'ECDSA', namedCurve: 'P-256' }, true, ['verify']);
  const msg = new TextEncoder().encode('Y2hhbGxlbmdl:0193a5c4-0000-7000-8000-0000000000aa');
  assert.ok(await webcrypto.subtle.verify({ name: 'ECDSA', hash: 'SHA-256' }, pub, sig, msg));
});

test('without a key the resume page posts nokey and makes none', async () => {
  const { ctx, form, indexedDB } = resumePage();
  await settle(ctx);
  assert.equal(form.posted.signature, 'nokey');
  assert.equal(indexedDB.dbs.get('idp-remember').get('keys').size, 0);
});

test('data-manual waits for the button', async () => {
  const idb = fakeIndexedDB();
  const made = boxPage({ checked: true, indexedDB: idb });
  await settle(made.ctx);
  const { ctx, form } = resumePage({ indexedDB: idb, manual: true });
  await settle(ctx);
  assert.equal(form.posted, null);
  form.press();
  await settle(ctx);
  assert.ok(form.posted && fromB64u(form.posted.signature).length === 64);
});

test('an IndexedDB that never answers counts as none after 2 seconds', async () => {
  const { ctx, label } = boxPage({ indexedDB: fakeIndexedDB({ hang: true }) });
  const t0 = Date.now();
  await settle(ctx);
  assert.equal(label.hidden, true);
  assert.ok(Date.now() - t0 >= 1900 && Date.now() - t0 < 4000);
  const resume = resumePage({ indexedDB: fakeIndexedDB({ hang: true }) });
  await settle(resume.ctx);
  assert.equal(resume.form.button.hidden, false);
  assert.equal(resume.form.posted, null);
});

test('submits are held only while the box is ticked and its key is on its way', async () => {
  const { ctx, box, main } = boxPage();
  main.press(); // before anything: unticked, posts at once
  assert.ok(main.posted);
  main.posted = null;
  await settle(ctx);
  box.toggle();
  box.toggle(); // unticked again while the key is fetched: not held
  main.press();
  assert.ok(main.posted);
  assert.equal(main.posted.remember_key, '');
  main.posted = null;
  box.toggle();
  await settle(ctx);
  main.press(); // ticked, key ready: not held
  assert.ok(main.posted && main.posted.remember_key);
});

test('a key another tab stored first is used (ConstraintError)', async () => {
  const theirs = await webcrypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
  const { ctx, box, main } = boxPage({ indexedDB: fakeIndexedDB({ racing: theirs }) });
  await settle(ctx);
  box.toggle();
  await settle(ctx);
  const want = Buffer.from(await webcrypto.subtle.exportKey('spki', theirs.publicKey)).toString('base64url');
  assert.equal(main.elements.remember_key.value, want);
});

test('passkey.js waits for idpRemember.ready at most 2 seconds', async () => {
  const passkey = readFileSync(new URL('../../backend/internal/web/static/passkey.js', import.meta.url), 'utf8');
  const run = async (ready) => {
    let click;
    const form = fakeForm({ credential: {} });
    form.dataset = { passkey: '{}' };
    form.button = { addEventListener: (ev, fn) => { click = fn; } };
    form.querySelector = (sel) => (sel === 'button' ? form.button : { hidden: true });
    // The hand-over panel (a <dialog>): only what passkey.js calls on it.
    const node = () => ({ textContent: '', addEventListener() {} });
    const dialog = {
      className: '', innerHTML: '', setAttribute() {}, addEventListener() {}, showModal() {}, focus() {}, close() {}, remove() {},
      querySelector: () => node(),
    };
    const document = {
      querySelectorAll: (sel) => (sel === 'form[data-passkey]' ? [form] : []),
      createElement: () => dialog,
      body: { appendChild() {} },
    };
    const ctx = {
      document, setTimeout, Promise, JSON, AbortController,
      PublicKeyCredential: { parseRequestOptionsFromJSON: (o) => o },
      navigator: { credentials: { get: async () => ({ toJSON: () => ({ id: 'x' }) }) } },
      idpRemember: { ready },
    };
    ctx.window = ctx;
    vm.createContext(ctx);
    vm.runInContext(passkey, ctx);
    const t0 = Date.now();
    await click();
    return { posted: form.posted, ms: Date.now() - t0 };
  };
  const quick = await run(Promise.resolve());
  assert.ok(quick.posted && quick.ms < 500);
  const stuck = await run(new Promise(() => {}));
  assert.ok(stuck.posted && stuck.ms >= 1900 && stuck.ms < 4000);
});
