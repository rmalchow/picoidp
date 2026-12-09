// "Remember me" (remember-me design.md Decision 3): one ECDSA P-256 key pair per browser, made with
// WebCrypto, its private key not extractable, kept in IndexedDB ("idp-remember", store "keys", key
// "browser"). On a page with the box it shows the box where the browser can hold the key and, while
// it is ticked, puts the public key (SPKI, base64url) into every form; on the resume page it signs
// "challenge:id" and posts it. Hidden fields and form posts only: no fetch.
'use strict';
(function () {
  var DB = 'idp-remember';
  var STORE = 'keys';
  var KEY = 'browser';
  // OPEN_WAIT bounds the opening of the key store: a browser whose IndexedDB never answers (blocked
  // or broken) counts as one without a key store.
  var OPEN_WAIT = 2000;
  var ready = Promise.resolve();
  // passkey.js waits for ready (for a moment at most) before it posts a passkey sign-in.
  window.idpRemember = {
    get ready() {
      return ready;
    }
  };
  function track(p) {
    var mine = p.then(function () {}, function () {});
    ready = mine;
    return mine;
  }

  function b64url(buf) {
    var bytes = new Uint8Array(buf);
    var s = '';
    for (var i = 0; i < bytes.length; i++) {
      s += String.fromCharCode(bytes[i]);
    }
    return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  function request(r) {
    return new Promise(function (resolve, reject) {
      r.onsuccess = function () { resolve(r.result); };
      r.onerror = function () { reject(r.error); };
    });
  }
  // open is the key store, or null where the browser has no WebCrypto, no usable IndexedDB, or an
  // IndexedDB that does not answer within OPEN_WAIT.
  function open() {
    if (!window.crypto || !window.crypto.subtle || !window.indexedDB) {
      return Promise.resolve(null);
    }
    var opened;
    try {
      var r = window.indexedDB.open(DB, 1);
      r.onupgradeneeded = function () { r.result.createObjectStore(STORE); };
      opened = request(r).catch(function () { return null; });
    } catch (e) {
      return Promise.resolve(null);
    }
    var timer;
    var late = new Promise(function (resolve) { timer = setTimeout(function () { resolve(null); }, OPEN_WAIT); });
    return Promise.race([opened, late]).then(function (d) {
      clearTimeout(timer);
      return d;
    });
  }
  function load(db) {
    return request(db.transaction(STORE, 'readonly').objectStore(STORE).get(KEY));
  }
  // add stores a new pair; where another tab stored one first (ConstraintError), that one is used.
  function add(db, pair) {
    var tx = db.transaction(STORE, 'readwrite');
    var r = tx.objectStore(STORE).add(pair, KEY);
    return new Promise(function (resolve, reject) {
      r.onerror = function (e) {
        if (r.error && r.error.name === 'ConstraintError') {
          if (e && e.preventDefault) {
            e.preventDefault();
          }
          resolve(load(db));
        } else {
          reject(r.error);
        }
      };
      tx.oncomplete = function () { resolve(pair); };
    });
  }

  var box = document.querySelector('input[type=checkbox][name=remember]');
  var resume = document.querySelector('form[data-resume]');
  if (box) {
    offer(box);
  } else if (resume) {
    sign(resume);
  }

  // offer runs a page with the box.
  function offer(box) {
    var forms = document.querySelectorAll('form');
    var db = null;
    var spki = null;
    var fetching = 0; // keys being got or made: a submit with the box ticked waits for them
    function fill(name, value) {
      forms.forEach(function (form) {
        var field = form.elements[name];
        if (field && field.type !== 'checkbox') {
          field.value = value;
        }
      });
    }
    // key gets the browser's key pair or makes it, once, and fills its public half in.
    function key() {
      if (!spki) {
        spki = (async function () {
          var pair = await load(db);
          if (!pair) {
            pair = await window.crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
            pair = await add(db, pair);
          }
          return b64url(await window.crypto.subtle.exportKey('spki', pair.publicKey));
        })();
        spki.catch(function () { spki = null; });
      }
      fetching++;
      return spki.then(function (v) {
        if (box.checked) {
          fill('remember_key', v);
        }
      }).finally(function () { fetching--; });
    }
    function changed() {
      fill('remember', box.checked ? '1' : '');
      if (box.checked) {
        track(key());
      } else {
        fill('remember_key', '');
      }
    }
    forms.forEach(function (form) {
      form.addEventListener('submit', function (e) {
        if (!box.checked || fetching === 0) {
          return;
        }
        e.preventDefault();
        ready.then(function () { form.submit(); });
      });
    });
    track(open().then(function (d) {
      if (!d) {
        return;
      }
      db = d;
      box.parentElement.hidden = false;
      box.addEventListener('change', changed);
      if (box.checked) {
        fill('remember', '1');
        return key();
      }
    }));
  }

  // sign runs the resume page: hide "Continue", sign, post. Where the browser cannot sign at all
  // the button stays, and posts the form unsigned.
  function sign(form) {
    var button = form.querySelector('button');
    var unsigned = false;
    async function start() {
      var db = await open();
      if (!db) {
        unsigned = true;
        button.hidden = false;
        return;
      }
      var pair = await load(db);
      if (!pair) {
        // Never make a key here: it could only sign wrongly.
        form.elements.signature.value = 'nokey';
        form.submit();
        return;
      }
      var msg = form.elements.challenge.value + ':' + form.getAttribute('data-id').toLowerCase();
      var sig = await window.crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, pair.privateKey, new TextEncoder().encode(msg));
      form.elements.signature.value = b64url(sig);
      form.submit();
    }
    function run() {
      button.hidden = true;
      track(start().catch(function () {
        unsigned = true;
        button.hidden = false;
      }));
    }
    if (form.hasAttribute('data-manual')) {
      form.addEventListener('submit', function (e) {
        if (unsigned || form.elements.signature.value) {
          return;
        }
        e.preventDefault();
        run();
      });
    } else {
      run();
    }
  }
})();
