import { Directive, ElementRef, booleanAttribute, inject, input } from '@angular/core';

/** What may take a typed "/": a field, or an open dialog or pop-up menu, which owns the keyboard. */
const TYPING = 'input, textarea, select, [contenteditable]:not([contenteditable="false"])';
const DIALOG = 'dialog[open], [role="dialog"], [role="alertdialog"], [aria-modal="true"], [role="menu"]';

/**
 * Whether a keydown is the page's search shortcut: a bare "/" (Shift allowed, as some layouts need it),
 * not typed into a field and not while a dialog or a pop-up menu (rendered only while open) is open.
 */
export function isSearchKey(e: KeyboardEvent): boolean {
  if (e.key !== '/' || e.ctrlKey || e.altKey || e.metaKey || e.isComposing || e.defaultPrevented) return false;
  const t = e.target instanceof Element ? e.target : null;
  if (t && (t.closest(TYPING) || (t as HTMLElement).isContentEditable)) return false;
  return !document.querySelector(DIALOG);
}

/** <input kitSearchKey>: "/" on the page (see isSearchKey) focuses this field instead of being typed; `[kitSearchKey]="false"`: not. */
@Directive({ selector: '[kitSearchKey]', host: { '(document:keydown)': 'key($event)' } })
export class SearchKey {
  private readonly el = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  readonly kitSearchKey = input(true, { transform: booleanAttribute });

  protected key(e: KeyboardEvent): void {
    if (!this.kitSearchKey() || !isSearchKey(e) || !this.el.isConnected) return;
    e.preventDefault();
    this.el.focus();
  }
}
