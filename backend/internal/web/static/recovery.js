// The recovery codes page: "Copy" puts every code on the clipboard, one per line. Without the
// clipboard (or without script) the button stays hidden; everything else works without script. The
// words come from the button's data-copied and data-not-copied and its own label, in the page's language.
'use strict';
(function () {
  if (!navigator.clipboard || !window.isSecureContext) {
    return;
  }
  document.querySelectorAll('button[data-copy]').forEach(function (button) {
    var source = document.getElementById(button.dataset.copy);
    var label = button.querySelector('span');
    var copy = label.textContent;
    button.hidden = false;
    button.addEventListener('click', async function () {
      try {
        await navigator.clipboard.writeText(source.textContent);
        label.textContent = button.dataset.copied;
      } catch (e) {
        label.textContent = button.dataset.notCopied;
      }
      setTimeout(function () {
        label.textContent = copy;
      }, 2000);
    });
  });
})();
