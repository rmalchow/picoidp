// An authenticator code as six boxes, one digit each (totp-boxes design.md), so that it reads apart from the
// mail code's two boxes of four. Every input[data-digits] becomes a hidden field that keeps its name and is
// posted as before, preceded by the boxes; without script the plain field stays. A digit moves on to the next
// box, Backspace clears and moves back, the arrow keys move; a paste, or an autofill into a box, spreads the
// digits from there (a whole code from the first box); anything but digits is dropped; a digit typed into a
// filled box replaces it. The field's placeholder gives each box its faint digit; its label names the group, and
// each box is named by its place, in the words of the field's data-digit-label ("Digit {n} of {total}", in the
// page's language).
'use strict';
(function () {
  var LENGTH = 6;
  document.querySelectorAll('input[data-digits]').forEach(function (field) {
    var label = field.closest('label');
    var name = label ? label.textContent.replace(/\s+/g, ' ').trim() : '';
    var place = field.dataset.digitLabel || '{n}/{total}';
    var hint = field.getAttribute('placeholder') || '';
    var group = document.createElement('span');
    group.className = 'digits';
    group.setAttribute('role', 'group');
    group.setAttribute('aria-label', name);
    var boxes = [];
    for (var k = 0; k < LENGTH; k++) {
      var b = document.createElement('input');
      b.className = 'code';
      b.setAttribute('inputmode', 'numeric');
      b.setAttribute('autocomplete', k === 0 ? 'one-time-code' : 'off');
      b.setAttribute('aria-label', place.replace('{n}', String(k + 1)).replace('{total}', String(LENGTH)));
      b.setAttribute('placeholder', hint.charAt(k));
      b.required = field.required;
      ['aria-invalid', 'aria-describedby'].forEach(function (a) {
        if (field.hasAttribute(a)) {
          b.setAttribute(a, field.getAttribute(a));
        }
      });
      group.appendChild(b);
      boxes.push(b);
    }
    var focus = field.autofocus;
    var initial = field.value.replace(/\D/g, '').slice(0, LENGTH);
    field.removeAttribute('autofocus');
    field.removeAttribute('required');
    field.type = 'hidden';
    field.parentNode.insertBefore(group, field);

    var sync = function () {
      field.value = boxes.map(function (b) { return b.value; }).join('');
    };
    var focusBox = function (i) {
      boxes[Math.max(0, Math.min(i, LENGTH - 1))].focus();
    };
    var fill = function (i, digits) {
      for (var k = 0; k < digits.length && i + k < LENGTH; k++) {
        boxes[i + k].value = digits.charAt(k);
      }
      sync();
      focusBox(i + digits.length);
    };

    boxes.forEach(function (b, i) {
      b.addEventListener('focus', function () { b.select(); });
      b.addEventListener('input', function () {
        var digits = b.value.replace(/\D/g, '');
        if (digits.length <= 1) {
          b.value = digits;
          sync();
          if (digits && i < LENGTH - 1) {
            focusBox(i + 1);
          }
          return;
        }
        // Several digits at once: an autofill, or a paste the browser did not report as one.
        b.value = '';
        fill(digits.length >= LENGTH ? 0 : i, digits);
      });
      b.addEventListener('keydown', function (e) {
        if (/^\d$/.test(e.key) && !e.ctrlKey && !e.metaKey && !e.altKey) {
          b.value = ''; // a digit typed into a filled box replaces it, wherever the caret was
        } else if (e.key === 'Backspace' && !b.value && i > 0) {
          e.preventDefault();
          boxes[i - 1].value = '';
          sync();
          focusBox(i - 1);
        } else if (e.key === 'ArrowLeft' && i > 0) {
          e.preventDefault();
          focusBox(i - 1);
        } else if (e.key === 'ArrowRight' && i < LENGTH - 1) {
          e.preventDefault();
          focusBox(i + 1);
        }
      });
      b.addEventListener('paste', function (e) {
        var digits = ((e.clipboardData || window.clipboardData).getData('text') || '').replace(/\D/g, '');
        e.preventDefault();
        if (digits) {
          fill(digits.length >= LENGTH ? 0 : i, digits);
        }
      });
    });

    for (var j = 0; j < initial.length; j++) {
      boxes[j].value = initial.charAt(j);
    }
    sync();
    if (focus) {
      focusBox(initial.length);
    }
  });
})();
