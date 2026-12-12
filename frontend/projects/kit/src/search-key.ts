import { ChangeDetectionStrategy, Component, Directive, ElementRef, booleanAttribute, inject, input, model } from '@angular/core';
import { Icon } from './icon';
import { KitT } from './messages';

/** What may take a typed "/": a field, or an open dialog or pop-up menu, which owns the keyboard. */
const TYPING = 'input, textarea, select, [contenteditable]:not([contenteditable="false"])';
const DIALOG = 'dialog[open], [role="dialog"], [role="alertdialog"], [aria-modal="true"], [role="menu"]';

/**
 * Whether a keydown is the page's search shortcut: a bare "/" (Shift allowed, as some layouts need it),
 * not typed into a field and not while a dialog or a pop-up menu (rendered only while open) is open.
 */
function isSearchKey(e: KeyboardEvent): boolean {
  if (e.key !== '/' || e.ctrlKey || e.altKey || e.metaKey || e.isComposing || e.defaultPrevented) return false;
  const t = e.target instanceof Element ? e.target : null;
  if (t && (t.closest(TYPING) || (t as HTMLElement).isContentEditable)) return false;
  return !document.querySelector(DIALOG);
}

/** <input idpSearchKey>: "/" on the page (see isSearchKey) focuses this field instead of being typed; `[idpSearchKey]="false"`: not. */
@Directive({ selector: '[idpSearchKey]', host: { '(document:keydown)': 'key($event)' } })
export class SearchKey {
  private readonly el = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  readonly idpSearchKey = input(true, { transform: booleanAttribute });

  protected key(e: KeyboardEvent): void {
    if (!this.idpSearchKey() || !isSearchKey(e) || !this.el.isConnected) return;
    e.preventDefault();
    this.el.focus();
  }
}

/** The application lists show their filter above this many entries. */
export const APP_FILTER_ABOVE = 6;

/** The applications whose name or launch URL holds the text, ignoring case; all of them for blank text. */
export function filterApps<T extends { name: string; launch_url?: string }>(list: readonly T[], text: string): T[] {
  const q = text.trim().toLowerCase();
  if (!q) return [...list];
  return list.filter((a) => a.name.toLowerCase().includes(q) || (a.launch_url ?? '').toLowerCase().includes(q));
}

let next = 0;

/**
 * <idp-app-filter [(query)]="q" [shortcut]="true" />: the text field filtering a list of applications in the
 * browser (see filterApps). Escape clears it; `shortcut` makes "/" focus it and shows the key.
 */
@Component({
  selector: 'idp-app-filter',
  imports: [Icon, KitT, SearchKey],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-search' },
  template: `
    <label class="visually-hidden" [for]="id">{{ 'apps.filter' | t }}</label>
    <idp-icon name="search" />
    <input [idpSearchKey]="shortcut()" [class.keyed]="shortcut()" [id]="id" type="search" [placeholder]="'apps.filter' | t" autocomplete="off" [value]="query()"
      (input)="query.set($any($event.target).value)" (keydown.escape)="clear($event)" />
    @if (shortcut()) { <kbd class="kit-key" aria-hidden="true">/</kbd> }
  `,
  styles: `
    :host { display: block; flex: 0 1 16rem; min-width: 10rem; }
    input { height: 2.25rem; }
    @media (hover: hover) { input.keyed:placeholder-shown:not(:focus) { padding-inline-end: 2.5rem; } }
  `,
})
export class AppFilter {
  readonly query = model('');
  readonly shortcut = input(false);
  protected readonly id = `app-filter-${++next}`;

  protected clear(e: Event): void {
    if (!this.query()) return;
    e.preventDefault();
    this.query.set('');
  }
}
