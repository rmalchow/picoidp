// The recovery codes page: "Copy" puts every code on the clipboard, one per line. Without the
// clipboard (or without script) the button stays hidden; everything else works without script.
'use strict';
(function () {
  if (!navigator.clipboard || !window.isSecureContext) {
    return;
  }
  document.querySelectorAll('button[data-copy]').forEach(function (button) {
    var source = document.getElementById(button.dataset.copy);
    var label = button.querySelector('span');
    button.hidden = false;
    button.addEventListener('click', async function () {
      try {
        await navigator.clipboard.writeText(source.textContent);
        label.textContent = 'Copied';
      } catch (e) {
        label.textContent = 'Not copied: select the codes instead';
      }
      setTimeout(function () {
        label.textContent = 'Copy';
      }, 2000);
    });
  });
})();
