// Passkeys on /login and /login/mfa: forms with data-passkey carry the request options as JSON.
// Without the WebAuthn JSON helpers the forms stay hidden; everything else works without script.
'use strict';
(function () {
  var PKC = window.PublicKeyCredential;
  if (!PKC || typeof PKC.parseRequestOptionsFromJSON !== 'function' || !navigator.credentials) {
    return;
  }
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
