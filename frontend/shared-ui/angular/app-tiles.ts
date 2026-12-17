import { ChangeDetectionStrategy, Component, computed, input, model } from '@angular/core';
import { AppLogo } from './app-logo';

/** One of the caller's applications, a client they may open, as the API lists them. */
export interface Application {
  client_id: string;
  name: string;
  launch_url: string;
  /** The client's logo, host-relative; absent when it has none. */
  logo_url?: string;
}

/** The application lists show their filter above this many entries. */
export const APP_FILTER_ABOVE = 6;

/** The applications whose name or launch URL holds the text, ignoring case; all of them for blank text. */
export function filterApps<T extends { name: string; launch_url?: string }>(list: readonly T[], text: string): T[] {
  const q = text.trim().toLowerCase();
  if (!q) return [...list];
  return list.filter((a) => a.name.toLowerCase().includes(q) || (a.launch_url ?? '').toLowerCase().includes(q));
}

/**
 * <kit-app-tiles heading="…" [apps]="list" [(query)]="q" [filter]="true" empty="…" noMatch="…">
 *   <the caller's filter field, with the attribute `filter`, bound to query>
 * </kit-app-tiles>: the caller's applications as a card of tiles (logo, name, launch host), each opening its launch
 * URL in a new tab. The card's head holds the heading and, when `filter` is set, the slot `[filter]` (the caller's
 * filter field, bound to `query`); `query` narrows the list. `apps` null: still loading (head and projected content
 * only); empty: the `empty` line. Every line of text comes from the caller.
 */
@Component({
  selector: 'kit-app-tiles',
  imports: [AppLogo],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (heading() || filter()) {
      <div class="head">
        @if (heading()) { <h2>{{ heading() }}</h2> }
        @if (filter()) { <div class="filter"><ng-content select="[filter]" /></div> }
      </div>
    }
    <ng-content />
    @if (apps(); as list) {
      <div class="apps">
        @if (list.length === 0) {
          <p class="no-apps">{{ empty() }}</p>
        } @else {
          @for (a of shown(); track a.client_id) {
            <a class="app" [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
              <kit-app-logo [src]="a.logo_url ?? null" />
              <span class="name">{{ a.name }}</span>
              <span class="url">{{ host(a.launch_url) }}</span>
            </a>
          } @empty {
            <p class="no-match" role="status">{{ noMatch() }}</p>
          }
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: block; min-width: 0;
      background: var(--color-surface-raised); border: 1px solid var(--card-border);
      border-radius: var(--radius-l); box-shadow: var(--shadow-card);
    }
    .head {
      display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--space-2) var(--space-3);
      min-height: var(--control-height); padding: var(--space-4) var(--space-5) 0; margin-bottom: var(--space-3);
      > h2 { margin: 0; font-size: var(--font-size-l); }
    }
    .filter { margin-inline-start: auto; }
    /* No head (no heading, no filter): the tiles keep the card's padding on top. */
    .apps:first-child { padding-top: var(--space-5); }
    .apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: var(--space-4); padding: var(--space-4) var(--space-5) var(--space-5); }
    .app {
      display: grid; grid-template-columns: auto 1fr; grid-template-rows: auto auto; column-gap: var(--space-3); align-items: center;
      padding: var(--space-4) var(--space-5); border-radius: var(--radius-xl); text-decoration: none; color: var(--color-text);
      background: var(--color-surface-raised); border: 1px solid var(--card-border); box-shadow: var(--shadow-card);
      transition: transform var(--transition-fast), box-shadow var(--transition-fast);
    }
    .app:hover { color: var(--color-text); transform: translateY(-1px); box-shadow: var(--shadow-pop); }
    .app kit-app-logo { grid-row: 1 / 3; }
    .name { font-weight: 600; }
    .url { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .name, .url { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    /* One tile high, across the grid; never a class an app logo or app style already uses (none, empty). */
    .apps > p { grid-column: 1 / -1; display: flex; align-items: center; margin: 0; min-height: calc(var(--app-logo-size, 2.5rem) + 2 * var(--space-4) + 2px); color: var(--color-text-muted); }
    @media (max-width: 48rem) { .head { padding: var(--space-4) var(--space-4) 0; } }
  `,
})
export class AppTiles {
  /** The card's heading; empty: none (the page names the card, as My apps does). */
  readonly heading = input('');
  readonly apps = input<readonly Application[] | null>(null);
  /** The filter text; the caller binds its filter field to it. */
  readonly query = model('');
  /** Whether the head shows the caller's filter (the `[filter]` slot). */
  readonly filter = input(false);
  /** The line for no applications. */
  readonly empty = input('');
  /** The line for a filter that matches none. */
  readonly noMatch = input('');
  protected readonly shown = computed(() => filterApps(this.apps() ?? [], this.query()));

  protected host(u: string): string {
    try {
      return new URL(u).host;
    } catch {
      return u;
    }
  }
}
