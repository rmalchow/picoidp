## Context

`i18n-sign-in` (archived 2026-12-12) renders every offered language under the card of each sign-in page:

```html
<nav class="languages" aria-label="Language">
  <span lang="en" aria-current="true">English</span>
  <a lang="de" hreflang="de" href="/login?lang=de&amp;return=%2Fprofile%2F">Deutsch</a>
</nav>
```

The addresses come from `languageLinks` (`backend/internal/web/lang.go`), which already knows the hard cases: a page
answering a POST links to the GET that rebuilds it, a token is never carried, a device page links to the address its
handler set. None of that changes; only where and how the list is drawn.

The sign-in pages may use JavaScript only for passkeys, the recovery codes' copy button and the browser key of
Remember me (AGENTS.md). The account menu in the same top bar is therefore already a `<details>`.

## Decisions

### 1. A `<details>` menu in the top bar, not a `<select>` and not a row

The control after this change, for a signed-in German page:

```
┌──────────────────────────────────────────────────────────────┐
│ ▣ PicoIDP                         文A Deutsch ▾    (A) Alice ▾│
└──────────────────────────────────────────────────────────────┘
                                     ┌──────────────┐
                                     │ English      │
                                     │ Deutsch    ✓ │
                                     └──────────────┘
```

```html
<details class="lang" name="top-menu">
  <summary aria-label="Sprache: Deutsch"><svg class="globe" …/><span class="name" lang="de">Deutsch</span><svg class="caret" …/></summary>
  <nav class="menu" aria-label="Sprache">
    <a lang="en" hreflang="en" href="/login?lang=en&amp;return=%2Fprofile%2F">English</a>
    <span lang="de" aria-current="true">Deutsch<svg …check…/></span>
  </nav>
</details>
```

- **Keyboard:** `summary` is focusable and toggles with Enter or Space; Tab then walks the links. Escape does not
  close a `<details>` without script; that is accepted, as for the account menu.
- **Screen readers:** the summary's name is "Sprache: Deutsch" (new catalog key `lang.menu`, "Language: {name}"),
  so a reader announces what the control is and its value; every name carries `lang` so it is pronounced in its own
  language; the current one keeps `aria-current="true"`.
- **One open menu:** both `<details>` carry `name="top-menu"`. Browsers that support exclusive `<details>` (all
  current ones) close the other when one opens; older ones simply allow both open.
- **Right to left:** the menu is placed with `inset-inline-end: 0` and `margin-inline-start: auto` pushes it to the
  bar's end; in an RTL page both mirror. `check.sh` already rejects physical left/right in `idp.css`.
- **390 px:** the wordmark is already hidden below 40rem, and the caret below 48rem; what is left is the brand mark,
  "文A Deutsch" and the avatar, well inside the width. The endonym stays visible: it is the value, and the longest of
  the planned eight ("Português", "Français") is short.

Rejected:

- **A `<select>`.** Changing it needs script to navigate, or a form with a submit button beside it; and the list
  of a `<select>` cannot carry `lang` per option reliably for screen readers.
- **Keeping the row and wrapping it.** Eight names under a card read as content, not as a control.
- **Icon only, no endonym.** Someone who landed on a page in a language they cannot read must find the switch; the
  icon helps, but their own language's name in the menu is what they look for. Showing the current name costs
  80 px and tells sighted users the state at a glance.

### 2. Hidden with one language

`languageLinks` already returns nothing when fewer than two languages are offered; the template draws the menu only
when there is a list. Nothing to choose, nothing shown.
