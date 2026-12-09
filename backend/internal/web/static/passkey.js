// Passkeys on /login and /login/mfa: forms with data-passkey carry the request options as JSON;
// on /login/enrol/passkey the form with data-passkey-create carries the registration options.
// Without the WebAuthn JSON helpers the forms stay hidden; everything else works without script.
// A passkey sign-in waits for remember.js's browser key before it posts (remember-me design.md
// Decision 3).
'use strict';
(function () {
  var PKC = window.PublicKeyCredential;
  if (!PKC || typeof PKC.parseRequestOptionsFromJSON !== 'function' || !navigator.credentials) {
    return;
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
      try {
        var options = PKC.parseCreationOptionsFromJSON(JSON.parse(form.dataset.passkeyCreate));
        var credential = await navigator.credentials.create({ publicKey: options });
        form.elements.credential.value = JSON.stringify(credential.toJSON());
        form.submit();
      } catch (e) {
        error.textContent = 'No passkey was added. Try again, or go back and choose another factor.';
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
      try {
        var options = PKC.parseRequestOptionsFromJSON(JSON.parse(form.dataset.passkey));
        var credential = await navigator.credentials.get({ publicKey: options });
        form.elements.credential.value = JSON.stringify(credential.toJSON());
        // "Remember me": the browser key reaches this form too, once it is ready (remember.js);
        // a key store that does not answer holds the sign-in up for 2 seconds at most.
        if (window.idpRemember) {
          await Promise.race([window.idpRemember.ready, new Promise(function (r) { setTimeout(r, 2000); })]);
        }
        form.submit();
      } catch (e) {
        error.textContent = 'No passkey was used. ' + (form.dataset.passkeyHint ||
          'Try again, or reload the page if this keeps happening.');
        error.hidden = false;
        button.disabled = false;
      }
    });
  });
})();
