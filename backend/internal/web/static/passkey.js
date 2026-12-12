// Passkeys on /login and /login/mfa: forms with data-passkey carry the request options as JSON;
// on /login/enrol/passkey the form with data-passkey-create carries the registration options.
// Without the WebAuthn JSON helpers the forms stay hidden; everything else works without script.
// A passkey sign-in waits for remember.js's browser key before it posts (remember-me design.md
// Decision 3). The words come from the form's data-text-* attributes, in the page's language
// (i18n-sign-in design.md Decision 11), and are written only as text.
'use strict';
(function () {
  var PKC = window.PublicKeyCredential;
  if (!PKC || typeof PKC.parseRequestOptionsFromJSON !== 'function' || !navigator.credentials) {
    return;
  }
  var KEY = '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/></svg>';
  // The hand-over to the browser: a modal panel shown from the click until the browser answers, so
  // that the click visibly does something while the browser's own prompt takes over. Cancel (or
  // Escape) aborts the browser's prompt. The panel itself takes the focus, not Cancel, so that a held
  // Enter on the button does not cancel at once; done() disables Cancel once the browser answered.
  function handover(form) {
    var t = form.dataset;
    var ctl = new AbortController();
    var d = document.createElement('dialog');
    d.className = 'handover';
    d.setAttribute('aria-labelledby', 'handover-title');
    d.innerHTML = '<span class="handover-icon">' + KEY + '</span><p class="handover-title" id="handover-title"></p>' +
      '<p class="handover-sub"></p><button type="button" class="secondary"></button>';
    d.querySelector('.handover-title').textContent = t.textTitle;
    d.querySelector('.handover-sub').textContent = t.textSub;
    d.querySelector('button').textContent = t.textCancel;
    var cancel = d.querySelector('button');
    cancel.addEventListener('click', function () { ctl.abort(); });
    d.addEventListener('cancel', function (e) { e.preventDefault(); ctl.abort(); });
    d.tabIndex = -1;
    document.body.appendChild(d);
    d.showModal();
    d.focus();
    return {
      signal: ctl.signal,
      done: function () { cancel.disabled = true; },
      close: function () { d.close(); d.remove(); },
    };
  }
  document.querySelectorAll('form[data-passkey-create]').forEach(function (form) {
    var button = form.querySelector('button');
    var error = form.querySelector('[data-passkey-error]');
    form.hidden = false;
    button.addEventListener('click', async function () {
      error.hidden = true;
      if (!form.reportValidity()) {
        return;
      }
      button.disabled = true;
      var h = null;
      try {
        h = handover(form);
        var options = PKC.parseCreationOptionsFromJSON(JSON.parse(form.dataset.passkeyCreate));
        var credential = await navigator.credentials.create({ publicKey: options, signal: h.signal });
        h.done();
        form.elements.credential.value = JSON.stringify(credential.toJSON());
        form.submit();
      } catch (e) {
        if (h) h.close();
        error.textContent = form.dataset.textError;
        error.hidden = false;
        button.disabled = false;
      }
    });
  });
  document.querySelectorAll('form[data-passkey]').forEach(function (form) {
    var button = form.querySelector('button');
    var error = form.querySelector('[data-passkey-error]');
    form.hidden = false;
    button.addEventListener('click', async function () {
      error.hidden = true;
      button.disabled = true;
      var h = null;
      try {
        h = handover(form);
        var options = PKC.parseRequestOptionsFromJSON(JSON.parse(form.dataset.passkey));
        var credential = await navigator.credentials.get({ publicKey: options, signal: h.signal });
        h.done(); // the remember key's wait below cannot be cancelled any more
        form.elements.credential.value = JSON.stringify(credential.toJSON());
        // "Remember me": the browser key reaches this form too, once it is ready (remember.js);
        // a key store that does not answer holds the sign-in up for 2 seconds at most.
        if (window.idpRemember) {
          await Promise.race([window.idpRemember.ready, new Promise(function (r) { setTimeout(r, 2000); })]);
        }
        form.submit();
      } catch (e) {
        if (h) h.close();
        error.textContent = form.dataset.textError + ' ' + (form.dataset.passkeyHint || form.dataset.textRetry);
        error.hidden = false;
        button.disabled = false;
      }
    });
  });
})();
