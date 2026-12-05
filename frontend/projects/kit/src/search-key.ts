import { ChangeDetectionStrategy, Component, Directive, ElementRef, inject, input, model } from '@angular/core';
import { Icon } from './icon';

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

/** <input idpSearchKey>: "/" on the page (see isSearchKey) focuses this field instead of being typed. */
@Directive({ selector: '[idpSearchKey]', host: { '(document:keydown)': 'key($event)' } })
export class SearchKey {
  private readonly el = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  protected key(e: KeyboardEvent): void {
    if (!isSearchKey(e) || !this.el.isConnected) return;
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
  imports: [Icon, SearchKey],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label class="visually-hidden" [for]="id">Filter applications</label>
    <idp-icon class="glass" name="search" />
    @if (shortcut()) {
      <input idpSearchKey class="keyed" [id]="id" type="search" placeholder="Filter applications" autocomplete="off" [value]="query()"
        (input)="query.set($any($event.target).value)" (keydown.escape)="clear($event)" />
      <kbd class="kit-key" aria-hidden="true">/</kbd>
    } @else {
      <input [id]="id" type="search" placeholder="Filter applications" autocomplete="off" [value]="query()"
        (input)="query.set($any($event.target).value)" (keydown.escape)="clear($event)" />
    }
  `,
  styles: `
    :host { position: relative; display: block; flex: 0 1 16rem; min-width: 10rem; }
    .glass { position: absolute; left: var(--space-3); top: 50%; transform: translateY(-50%); color: var(--color-text-muted); pointer-events: none; }
    input { height: 2.25rem; width: 100%; padding-left: 2.25rem; border-radius: var(--radius-pill); background: var(--color-surface-sunken); border-color: var(--color-border); }
    .kit-key { position: absolute; right: var(--space-3); top: 50%; transform: translateY(-50%); pointer-events: none; }
    input:focus ~ .kit-key, input:not(:placeholder-shown) ~ .kit-key { display: none; }
    @media (hover: hover) { input.keyed:placeholder-shown:not(:focus) { padding-right: 2.5rem; } }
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
