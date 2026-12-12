## Decisions

### 1. Six real boxes, made by a script, over one field that stays the fallback

The template keeps the one field it had (`<input class="code" name="code" … data-digits>`). `static/digits.js`
inserts six unnamed `<input class="code">` before it and makes it `type=hidden`; every change in a box writes the
joined digits back into it. So the form posts `code=482913` exactly as before, the server and its tests are
unchanged, and a browser without script gets the old field.

A box takes one digit and moves on; Backspace in an empty box clears the one before; the arrow keys move; a paste
anywhere spreads the digits from that box (a whole code from the first); an autofill of the whole code into the
first box (`autocomplete="one-time-code"`, as password managers and phones fill it) is spread the same way. Anything
but digits is dropped, so `482 913` or `482-913` from a clipboard works.

Accessibility: the boxes sit in a `role="group"` named by the label's text ("Code from your app, 6 digits"), each box
is named "Digit n of 6"; the field's `aria-invalid` and `aria-describedby` (the error) are copied to every box.

Rejected:
- **One field drawing six slots behind its text** (a background gradient under spaced monospaced digits). No
  script, but the slots line up with the digits only for one exact font and spacing, and centred text moves while
  typing, so the first digit would not sit in the first slot. Fragile in every font fallback.
- **Six boxes in the template, without script.** Six named fields need a server change, and typing six separate
  fields without the moving-on is worse than the one field.

### 2. The same in My profile: `idp-digits`

A small kit control with `[(value)]`, the same keys, paste and autofill rules as the script, and its own styles (a
component's inputs do not get the host page's `input.code` rule). Setting the value from outside (the form clears
`code` after a submit) fills the boxes anew.

### 3. The authenticator page's policy allows own scripts

`/login/enrol/totp` is sent with `cspQR` (its QR code is a `data:` image), which allowed no script at all. It gains
`script-src 'self'`, the same as `cspScripts`: still no inline script, only the idp's own files.
