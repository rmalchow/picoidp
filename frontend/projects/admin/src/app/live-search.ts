import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type DirObject } from './admin-api';
import { KIND_ICON } from './rules';

/** How many matches the dropdown shows; the rest are on the search page. */
export const SHOWN = 8;
const DELAY = 250;

/**
 * The top bar's search (design Decision 11): matches in a dropdown while typing, after 2 characters
 * and 250 ms; arrows and Enter open a match, Enter without one (or "All results") opens the search page.
 */
@Component({
  selector: 'idp-live-search',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(focusout)': 'blur($event)' },
  template: `
    <label for="top-search" class="visually-hidden">Search</label>
    <input
      id="top-search"
      type="search"
      placeholder="Search"
      autocomplete="off"
      role="combobox"
      aria-autocomplete="list"
      aria-controls="top-search-list"
      [attr.aria-expanded]="open()"
      [attr.aria-activedescendant]="active() >= 0 ? 'top-search-opt-' + active() : null"
      [value]="q()"
      (input)="type($event)"
      (keydown)="key($event)"
      (focus)="reopen()"
    />
    @if (open()) {
      <ul id="top-search-list" role="listbox" aria-label="Search results">
        @if (error(); as e) {
          <li class="note bad" role="alert">{{ e }}</li>
        }
        @for (o of shown(); track o.id; let i = $index) {
          <li
            [id]="'top-search-opt-' + i"
            role="option"
            [attr.aria-selected]="active() === i"
            [class.active]="active() === i"
            (mousedown)="$event.preventDefault()"
            (click)="go(o)"
            (mouseenter)="active.set(i)"
          >
            <idp-icon [name]="icon(o)" />
            <span class="name">{{ o.name }}</span>
            <span class="muted">{{ o.kind }}@if (o.kind === 'user' && o.email) { · {{ o.email }} }</span>
          </li>
        } @empty {
          @if (!searching() && !error()) { <li class="note muted">Nothing found.</li> }
        }
        <li
          [id]="'top-search-opt-' + shown().length"
          role="option"
          class="all"
          [attr.aria-selected]="active() === shown().length"
          [class.active]="active() === shown().length"
          (mousedown)="$event.preventDefault()"
          (click)="all()"
          (mouseenter)="active.set(shown().length)"
        >
          All results for “{{ q().trim() }}”
        </li>
      </ul>
    }
  `,
  styles: `
    :host { position: relative; display: block; flex: 0 1 20rem; min-width: 6rem; }
    input { height: 2rem; width: 100%; }
    ul {
      position: absolute; top: calc(100% + var(--space-1)); left: 0; right: 0; z-index: 20;
      min-width: 18rem; max-height: 24rem; overflow: auto; margin: 0; padding: var(--space-1) 0; list-style: none;
      background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius-m); box-shadow: var(--shadow-1);
    }
    li { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-1) var(--space-3); cursor: pointer; }
    li.active { background: var(--color-surface-hover); }
    li.note { cursor: default; }
    li.bad { color: var(--tone-bad); }
    li.all { border-top: 1px solid var(--color-border); color: var(--color-link); }
    .name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .muted { font-size: var(--font-size-s); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  `,
})
export class LiveSearch {
  private readonly api = inject(AdminApi);
  private readonly router = inject(Router);
  protected readonly q = signal('');
  private readonly found = signal<DirObject[]>([]);
  protected readonly shown = computed(() => this.found().slice(0, SHOWN));
  protected readonly searching = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly open = signal(false);
  /** The highlighted option: a match, shown().length for "All results", -1 for none. */
  protected readonly active = signal(-1);
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }

  protected type(e: Event): void {
    const q = (e.target as HTMLInputElement).value;
    this.q.set(q);
    this.active.set(-1);
    clearTimeout(this.timer);
    if (q.trim().length < 2) {
      this.found.set([]);
      this.open.set(false);
      return;
    }
    this.searching.set(true);
    this.timer = setTimeout(async () => {
      try {
        const items = await this.api.search(q.trim());
        if (this.q() !== q) return; // a later keystroke owns the dropdown
        this.error.set(null);
        this.found.set(items);
      } catch (err) {
        if (this.q() !== q) return;
        this.found.set([]);
        this.error.set(apiError(err).message);
      } finally {
        if (this.q() === q) {
          this.searching.set(false);
          this.open.set(true);
        }
      }
    }, DELAY);
  }

  protected key(e: KeyboardEvent): void {
    const last = this.shown().length; // the "All results" option
    switch (e.key) {
      case 'ArrowDown':
        if (!this.open()) return this.reopen();
        e.preventDefault();
        this.active.set(this.active() >= last ? 0 : this.active() + 1);
        return;
      case 'ArrowUp':
        if (!this.open()) return;
        e.preventDefault();
        this.active.set(this.active() <= 0 ? last : this.active() - 1);
        return;
      case 'Enter': {
        e.preventDefault();
        const o = this.open() ? this.shown()[this.active()] : undefined;
        if (o) this.go(o);
        else if (this.q().trim().length >= 2) this.all();
        return;
      }
      case 'Escape':
        if (this.open()) {
          e.preventDefault();
          this.open.set(false);
          this.active.set(-1);
        }
        return;
    }
  }

  /** Focus or ArrowDown shows the last matches again, if the field still holds a query. */
  protected reopen(): void {
    if (this.q().trim().length >= 2 && !this.searching()) this.open.set(true);
  }

  protected blur(e: FocusEvent): void {
    const host = e.currentTarget as HTMLElement;
    if (!host.contains(e.relatedTarget as Node | null)) {
      this.open.set(false);
      this.active.set(-1);
    }
  }

  protected go(o: DirObject): void {
    this.close();
    void this.router.navigate(['/objects', o.id, 'attributes']);
  }

  protected all(): void {
    const q = this.q().trim();
    this.close();
    void this.router.navigate(['/search'], { queryParams: { q } });
  }

  private close(): void {
    clearTimeout(this.timer);
    this.q.set('');
    this.found.set([]);
    this.error.set(null);
    this.searching.set(false);
    this.open.set(false);
    this.active.set(-1);
  }
}
