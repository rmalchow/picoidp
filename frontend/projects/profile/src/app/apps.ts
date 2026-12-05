import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { APP_FILTER_ABOVE, AppFilter, AppLogo, apiError, filterApps } from '@idp/kit';
import { Application, MeApi } from './me-api';

/**
 * My apps: the applications the user may open, from GET /api/me/applications. Above APP_FILTER_ABOVE of them
 * a filter narrows the list in the browser, and "/" focuses it.
 */
@Component({
  selector: 'idp-apps',
  imports: [AppFilter, AppLogo],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      @if ((apps()?.length ?? 0) > filterAbove) {
        <div class="kit-section-head">
          <h2>My apps</h2>
          <idp-app-filter [(query)]="query" [shortcut]="true" />
        </div>
      } @else {
        <h2>My apps</h2>
      }
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (apps(); as list) {
        @if (list.length === 0) {
          <p class="muted">No applications available.</p>
        } @else {
          <ul class="apps">
            @for (a of shown(); track a.client_id) {
              <li>
                <a [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
                  <idp-app-logo [src]="a.logo_url ?? null" />
                  <strong>{{ a.name }}</strong>
                  <span class="muted small">{{ host(a.launch_url) }}</span>
                </a>
              </li>
            } @empty {
              <li class="no-match muted" role="status">No applications match</li>
            }
          </ul>
        }
      }
    </section>
  `,
  styles: `
    .apps { list-style: none; margin: 0; padding: 0; }
    .apps li { border-bottom: 1px solid var(--color-border); }
    .apps li:last-child { border-bottom: 0; }
    .apps a {
      display: flex; align-items: center; gap: var(--space-3);
      padding: var(--space-3) 0; color: inherit; text-decoration: none;
    }
    .apps > li.no-match { display: flex; align-items: center; min-height: calc(var(--app-logo-size, 2.5rem) + 2 * var(--space-3)); }
    .apps strong { flex: 1; min-width: 0; }
    .apps a:hover strong { text-decoration: underline; }
    .small { font-size: var(--font-size-s); }
  `,
})
export class Apps {
  private readonly me = inject(MeApi);
  protected readonly apps = signal<Application[] | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly filterAbove = APP_FILTER_ABOVE;
  protected readonly query = signal('');
  protected readonly shown = computed(() => filterApps(this.apps() ?? [], this.query()));

  constructor() {
    this.me.applications().then(
      (list) => this.apps.set(list),
      (err) => this.error.set(apiError(err).message),
    );
  }

  protected host(u: string): string {
    try {
      return new URL(u).host;
    } catch {
      return u;
    }
  }
}
