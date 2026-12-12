import { ChangeDetectionStrategy, Component, computed, input, signal } from '@angular/core';
import { AppLogo } from './app-logo';
import { KitT } from './messages';
import { APP_FILTER_ABOVE, AppFilter, filterApps } from './search-key';

/** One of the caller's applications, a client they may open (GET /api/applications, GET /api/me/applications). */
export interface Application {
  client_id: string;
  name: string;
  launch_url: string;
  /** The client's logo (built-in or uploaded), host-relative; absent when it has none. */
  logo_url?: string;
}

/**
 * <idp-app-tiles heading="My applications" [apps]="list" [shortcut]="true">messages</idp-app-tiles>:
 * the caller's applications as a card of tiles (logo, name, launch host), each opening its launch URL
 * in a new tab; the same in the admin Overview and the profile's My apps. Above APP_FILTER_ABOVE of
 * them a filter in the card's head narrows them ("/" focuses it with `shortcut`). `apps` null: still
 * loading (head and projected messages only); empty: the `empty` line.
 */
@Component({
  selector: 'idp-app-tiles',
  imports: [AppFilter, AppLogo, KitT],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (heading() || (apps()?.length ?? 0) > filterAbove) {
      <div class="head">
        @if (heading()) { <h2>{{ heading() }}</h2> }
        @if ((apps()?.length ?? 0) > filterAbove) { <idp-app-filter [(query)]="query" [shortcut]="shortcut()" /> }
      </div>
    }
    <ng-content />
    @if (apps(); as list) {
      <div class="apps">
        @if (list.length === 0) {
          <p class="no-apps">{{ empty() || ('apps.empty' | t) }}</p>
        } @else {
          @for (a of shown(); track a.client_id) {
            <a class="app" [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
              <idp-app-logo [src]="a.logo_url ?? null" />
              <span class="name">{{ a.name }}</span>
              <span class="url">{{ host(a.launch_url) }}</span>
            </a>
          } @empty {
            <p class="no-match" role="status">{{ 'apps.none_match' | t }}</p>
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
      > idp-app-filter:only-child { margin-inline-start: auto; }
    }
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
    .app idp-app-logo { grid-row: 1 / 3; }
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
  /** "/" focuses the filter (where nothing else on the page takes it). */
  readonly shortcut = input(false);
  /** The line for no applications; empty: the kit's "No applications available." */
  readonly empty = input('');
  protected readonly filterAbove = APP_FILTER_ABOVE;
  protected readonly query = signal('');
  protected readonly shown = computed(() => filterApps(this.apps() ?? [], this.query()));

  protected host(u: string): string {
    try {
      return new URL(u).host;
    } catch {
      return u;
    }
  }
}
