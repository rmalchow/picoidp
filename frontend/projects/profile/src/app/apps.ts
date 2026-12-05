import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { AppLogo, apiError } from '@idp/kit';
import { Application, MeApi } from './me-api';

/** My apps: the applications the user may open, from GET /api/me/applications. */
@Component({
  selector: 'idp-apps',
  imports: [AppLogo],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <h2>My apps</h2>
      @if (error(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
      @if (apps(); as list) {
        @if (list.length === 0) {
          <p class="muted">No applications available.</p>
        } @else {
          <ul class="apps">
            @for (a of list; track a.client_id) {
              <li>
                <a [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
                  <idp-app-logo [src]="a.logo_url ?? null" />
                  <strong>{{ a.name }}</strong>
                  <span class="muted small">{{ host(a.launch_url) }}</span>
                </a>
              </li>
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
    .apps strong { flex: 1; min-width: 0; }
    .apps a:hover strong { text-decoration: underline; }
    .small { font-size: var(--font-size-s); }
  `,
})
export class Apps {
  private readonly me = inject(MeApi);
  protected readonly apps = signal<Application[] | null>(null);
  protected readonly error = signal<string | null>(null);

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
