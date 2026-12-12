// A code's two boxes: the mail code's (mail-code-format design.md), xxxx-xxxx, a letter first, and
// the device's user code (device-code design.md), XXXX-XXXX in upper-case letters. Typing fills
// the first box and moves on to the second; a whole code pasted or autofilled into either box is
// spread over both; a digit as the first character is dropped (an authenticator code typed by
// mistake); Backspace in an empty second box goes back. Without script the server joins the boxes.
// The pair's data-alphabet and data-case name the code's characters and case, the mail code's by
// default.
'use strict';
(function () {
  var MAIL = '23456789abcdefghjkmnpqrstuvwxyz';
  document.querySelectorAll('.code-pair').forEach(function (pair) {
    var boxes = pair.querySelectorAll('input.code');
    if (boxes.length !== 2) {
      return;
    }
    var first = boxes[0], second = boxes[1];
    var upper = pair.getAttribute('data-case') === 'upper';
    var alphabet = (pair.getAttribute('data-alphabet') || MAIL).replace(/[^0-9A-Za-z]/g, '');
    var allowed = new RegExp('[^' + alphabet + ']', 'g');
    var clean = function (v) {
      return (upper ? v.toUpperCase() : v.toLowerCase()).replace(allowed, '');
    };
    // spread puts text, the whole code or its start, into the boxes from the first on.
    var spread = function (text, focus) {
      var c = clean(text).replace(/^[0-9]+/, '').slice(0, 8);
      first.value = c.slice(0, 4);
      second.value = c.slice(4);
      if (focus) {
        (c.length >= 4 ? second : first).focus();
      }
    };
    second.maxLength = 4;
    [first, second].forEach(function (box) {
      box.addEventListener('paste', function (e) {
        var text = (e.clipboardData || window.clipboardData).getData('text');
        if (clean(text).length > 4 || box === first) {
          e.preventDefault();
          spread(box === first ? text : first.value + text, true);
        }
      });
    });
    first.addEventListener('input', function () {
      var c = clean(first.value).replace(/^[0-9]+/, '');
      if (c.length > 4) {
        spread(c + second.value, true); // autofill of the whole code
        return;
      }
      if (c !== first.value) {
        first.value = c;
      }
      if (c.length === 4 && first.selectionStart === 4) {
        second.focus();
      }
    });
    second.addEventListener('input', function () {
      var c = clean(second.value);
      if (c !== second.value) {
        second.value = c;
      }
    });
    second.addEventListener('keydown', function (e) {
      if (e.key === 'Backspace' && second.selectionStart === 0 && second.selectionEnd === 0) {
        e.preventDefault();
        first.focus();
        first.value = first.value.slice(0, -1);
      }
    });
  });
})();
