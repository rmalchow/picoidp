// The scheme switch (signin-scheme-switch design.md): light or dark, as the apps' theme switch
// (frontend/projects/idp-shared/src/theme.ts), sharing its stored choice "idp.theme" in localStorage
// (per host). Loaded in <head> without defer, so that a stored choice is on <html> as data-theme
// before the first paint; without one the page follows the system's preference (idp.css). The
// button in the top bar is hidden until this script shows it. Storage is best effort: without it a
// choice lasts until the page changes.
'use strict';
(function () {
  var KEY = 'idp.theme';
  var root = document.documentElement;
  function stored() {
    try {
      var v = localStorage.getItem(KEY);
      return v === 'light' || v === 'dark' ? v : null;
    } catch (e) {
      return null;
    }
  }
  var choice = stored();
  if (choice) root.setAttribute('data-theme', choice);
  function shown() {
    return choice || (window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  }
  document.addEventListener('DOMContentLoaded', function () {
    var button = document.querySelector('button.scheme');
    if (!button) return;
    button.hidden = false;
    button.addEventListener('click', function () {
      choice = shown() === 'dark' ? 'light' : 'dark';
      root.setAttribute('data-theme', choice);
      try {
        localStorage.setItem(KEY, choice);
      } catch (e) {
        // storage unavailable: the choice lasts until the page changes
      }
    });
  });
})();
