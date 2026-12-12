// "Remember me" (remember-me design.md Decision 3, known-browser design.md): an ECDSA P-256 key
// pair made with WebCrypto, its private key not extractable, kept in IndexedDB ("idp-remember",
// store "keys", key "browser"); a page with the box makes a fresh one when the box is ticked,
// replacing the stored one. On a page with the box it shows the box where the browser can hold the
// key and, while it is ticked, puts the public key (SPKI, base64url) and the device value into every
// form; on the resume page it signs "challenge:id" and posts it with the device value. The device
// value is the SHA-256 (base64url) of four properties of the machine, read only then; neither the
// properties nor the value are stored. Hidden fields and form posts only: no fetch.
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
  // put stores a new pair in place of the browser's previous one (known-browser: a fresh key at every
  // "Remember me").
  function put(db, pair) {
    var tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).put(pair, KEY);
    return new Promise(function (resolve, reject) {
      tx.oncomplete = function () { resolve(pair); };
      tx.onerror = function () { reject(tx.error); };
      tx.onabort = function () { reject(tx.error); };
    });
  }

  // gpu is the graphics card's vendor and model from a WebGL renderer string, without versions,
  // driver, kernel or backend; "-" for none or a software renderer (known-browser design.md).
  //   ANGLE (AMD, AMD Radeon 780M Graphics (radeonsi phoenix ACO), OpenGL 4.6)        AMD Radeon 780M
  //   ANGLE (AMD, Vulkan 1.4.354 (AMD Radeon 780M Graphics (RADV PHOENIX) (0x…)), radv) AMD Radeon 780M
  //   ANGLE (NVIDIA, NVIDIA GeForce RTX 3060 Direct3D11 vs_5_0 ps_5_0, D3D11)          NVIDIA GeForce RTX 3060
  //   ANGLE (Apple, ANGLE Metal Renderer: Apple M1, Unspecified Version)               Apple M1
  //   Mesa Intel(R) UHD Graphics 620 (KBL GT2)                                         Intel UHD Graphics 620
  //   Radeon R9 200 Series, or similar                                                 Radeon R9 200 Series
  function gpu(s) {
    s = String(s || '').trim();
    if (!s || /swiftshader|llvmpipe|softpipe|software|basic render/i.test(s)) {
      return '-';
    }
    var angle = /^ANGLE \((.*)\)$/.exec(s);
    if (angle) {
      // ANGLE (vendor, model, backend): the middle part; Vulkan wraps the model once more.
      var inner = angle[1];
      var first = inner.indexOf(', ');
      var last = inner.lastIndexOf(', ');
      s = first >= 0 && last > first ? inner.slice(first + 2, last) : inner;
      var vk = /^Vulkan [\d.]+ \((.*)\)$/.exec(s);
      if (vk) {
        s = vk[1];
      }
      s = s.replace(/^ANGLE Metal Renderer: /, '');
    }
    s = s.replace(/\((R|TM)\)/gi, '').replace(/^Mesa /, '')
      .split(' (')[0].split(' Direct3D')[0].split(', ')[0].split('/')[0]
      .replace(/ Graphics$/, '').replace(/\s+/g, ' ').trim();
    return s || '-';
  }
  // renderer is the WebGL renderer string: the unmasked one where the browser gives it, else
  // gl.RENDERER; "" where WebGL fails.
  function renderer() {
    try {
      var gl = document.createElement('canvas').getContext('webgl');
      if (!gl) {
        return '';
      }
      var ext = gl.getExtension('WEBGL_debug_renderer_info');
      var r = gl.getParameter(ext ? ext.UNMASKED_RENDERER_WEBGL : gl.RENDERER);
      var lose = gl.getExtension('WEBGL_lose_context');
      if (lose) {
        lose.loseContext();
      }
      return r;
    } catch (e) {
      return '';
    }
  }
  // device is the device value: SHA-256, base64url, of cores|platform|graphics card|time zone. Brave
  // randomises the cores and the WebGL strings per session: there both are "-".
  async function device() {
    var brave = !!navigator.brave;
    var zone = '-';
    try {
      zone = Intl.DateTimeFormat().resolvedOptions().timeZone || '-';
    } catch (e) {}
    var values = [
      brave ? '-' : String(navigator.hardwareConcurrency || '-'),
      (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || '-',
      brave ? '-' : gpu(renderer()),
      zone
    ];
    return b64url(await window.crypto.subtle.digest('SHA-256', new TextEncoder().encode(values.join('|'))));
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
    // key makes a fresh key pair, once per page, stores it in place of the browser's previous one,
    // and fills its public half and the device value in.
    function key() {
      if (!spki) {
        spki = (async function () {
          var pair = await window.crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign']);
          var made = { device: await device() };
          await put(db, pair);
          made.key = b64url(await window.crypto.subtle.exportKey('spki', pair.publicKey));
          return made;
        })();
        spki.catch(function () { spki = null; });
      }
      fetching++;
      return spki.then(function (v) {
        if (box.checked) {
          fill('remember_key', v.key);
          fill('device', v.device);
        }
      }).finally(function () { fetching--; });
    }
    function changed() {
      fill('remember', box.checked ? '1' : '');
      if (box.checked) {
        track(key());
      } else {
        fill('remember_key', '');
        fill('device', '');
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
      form.elements.device.value = await device();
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
