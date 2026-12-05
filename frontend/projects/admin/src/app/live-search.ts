import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { fromEvent, map, of, startWith } from 'rxjs';
import { Router } from '@angular/router';
import { Icon, SearchKey, apiError } from '@idp/kit';
import { Chip } from './chip';
import { Dismiss } from './dismiss';
import { AdminApi, type DirObject } from './admin-api';

function narrowQuery() {
  if (typeof matchMedia !== 'function') return of(false);
  const mq = matchMedia('(max-width: 30rem)');
  return fromEvent<MediaQueryListEvent>(mq, 'change').pipe(map((e) => e.matches), startWith(mq.matches));
}

/** How many matches the dropdown shows; the rest are on the search page. */
export const SHOWN = 8;
const DELAY = 250;

/**
 * The top bar's search (design Decision 11): matches in a dropdown while typing, after 2 characters
 * and 250 ms; arrows and Enter open a match, Enter without one (or "All results") opens the search page.
 * "/" anywhere focuses the field (kit SearchKey).
 */
@Component({
  selector: 'idp-live-search',
  imports: [Chip, Icon, SearchKey],
  changeDetection: ChangeDetectionStrategy.OnPush,
  hostDirectives: [Dismiss],
  template: `
    <label for="top-search" class="visually-hidden">Search</label>
    <idp-icon class="glass" name="search" />
    <input
      idpSearchKey
      id="top-search"
      type="search"
      [placeholder]="narrow() ? 'Search…' : 'Search users, groups, clients…'"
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
    <kbd class="kit-key" aria-hidden="true">/</kbd>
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
            <idp-chip [obj]="o" [link]="false" />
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
    :host { position: relative; display: block; flex: 0 1 26rem; min-width: 6rem; margin-right: auto; margin-left: var(--space-6); }
    .glass { position: absolute; left: var(--space-3); top: 50%; transform: translateY(-50%); color: var(--color-text-muted); pointer-events: none; }
    .kit-key { position: absolute; right: var(--space-3); top: 50%; transform: translateY(-50%); pointer-events: none; }
    input:focus ~ .kit-key, input:not(:placeholder-shown) ~ .kit-key { display: none; }
    input { height: 2.25rem; width: 100%; padding-left: 2.25rem; border-radius: var(--radius-pill); background: var(--color-surface-sunken); border-color: var(--color-border); }
    @media (hover: hover) and (min-width: 30.0625rem) { input:placeholder-shown:not(:focus) { padding-right: 2.5rem; } }
    @media (max-width: 30rem) { .kit-key { display: none; } }
    ul {
      position: absolute; top: calc(100% + var(--space-2)); left: 0; right: 0; z-index: 40;
      min-width: 20rem; max-height: 28rem; overflow: auto; margin: 0; padding: var(--space-1); list-style: none;
      background: var(--color-surface-raised); border: 1px solid var(--color-border); border-radius: var(--radius-l); box-shadow: var(--shadow-pop);
    }
    li { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3); cursor: pointer; border-radius: var(--radius-m); }
    li.active { background: var(--color-surface-hover); }
    /* Centred in the top bar's middle column on a wide window (kit top-bar.ts, same breakpoint): no offset. */
    @media (min-width: 60rem) { :host { margin-left: 0; margin-right: 0; } }
    @media (max-width: 48rem) { :host { margin-left: 0; } ul { min-width: 0; position: fixed; left: var(--space-3); right: var(--space-3); top: calc(var(--topbar-height) - var(--space-1)); } }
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
  /** Below 30rem the placeholder is short. */
  protected readonly narrow = toSignal(narrowQuery(), { initialValue: false });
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
    inject(Dismiss).dismissed.subscribe(() => {
      this.open.set(false);
      this.active.set(-1);
    });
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
        const items = (await this.api.search(q.trim())).items;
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
