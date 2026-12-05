import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { Application, MeApi } from './me-api';

/** My apps: the applications the user may open, from GET /api/me/applications. */
@Component({
  selector: 'idp-apps',
  imports: [Icon],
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
          <ul class="apps" [class.logos]="hasLogo(list)">
            @for (a of list; track a.client_id) {
              <li>
                <a [href]="a.launch_url" target="_blank" rel="noopener noreferrer">
                  <span class="logo">
                    @if (a.logo_url) { <img [src]="a.logo_url" alt="" /> } @else { <idp-icon name="app" /> }
                  </span>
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
    .logo { display: inline-flex; align-items: center; justify-content: center; flex: none; height: 2.5rem; min-width: 2.5rem; max-width: 6rem; color: var(--color-text-muted); }
    .logo img { height: 100%; max-width: 6rem; object-fit: contain; }
    .logo idp-icon { width: 1.5rem; height: 1.5rem; }
    .logos .logo { width: 6rem; } /* one logo column, so that the names line up */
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

  protected hasLogo(list: Application[]): boolean {
    return list.some((a) => a.logo_url);
  }

  protected host(u: string): string {
    try {
      return new URL(u).host;
    } catch {
      return u;
    }
  }
}
