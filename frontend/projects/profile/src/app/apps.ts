import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { Icon, StateView } from '@pico/pico-uikit';
import { Application, MeApi } from './api';
import { t, type ProfileKey } from './i18n/messages';

/**
 * My apps: the applications the person may open, in the order the server gives them. Each is a link tile of the kit's
 * stat grid (`kit-link-tile`), so the list reads as a set of blocks, not as a list of links.
 */
@Component({
  selector: 'idp-apps',
  imports: [Icon, StateView],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">{{ t('profile.nav.apps') }}</h1>
        <section class="kit-card">
      @if (error(); as key) {
        <div class="kit-card-body-padded"><kit-state kind="error">{{ t(key) }}</kit-state></div>
      } @else if (apps() === null) {
        <div class="kit-card-body-padded"><kit-state kind="loading">{{ t('profile.common.loading') }}</kit-state></div>
      } @else if (apps()!.length === 0) {
        <div class="kit-card-body-padded"><kit-state kind="empty">{{ t('profile.apps.none') }}</kit-state></div>
      } @else {
        <div class="kit-card-body-padded">
          <div class="kit-stat-grid">
            @for (app of apps(); track app.client_id) {
              <a class="kit-link-tile" [href]="app.launch_url" rel="noopener">
                <span class="kit-link-tile-title">
                  @if (app.logo_url) { <img [src]="app.logo_url" alt="" /> } @else { <kit-icon name="app" /> }
                  {{ app.name }}
                </span>
              </a>
            }
          </div>
        </div>
      }
    </section>
  `,
  styles: `
    /* The logo and the built-in icon share one box and centre on the title line, so the titles of all tiles align. */
    .kit-link-tile-title { display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
    .kit-link-tile-title img, .kit-link-tile-title kit-icon { flex: none; width: 1.25rem; height: 1.25rem; }
    /* On hover a tile lifts a pixel and casts the pop shadow, as the earlier My apps tiles did. */
    .kit-link-tile { transition: box-shadow var(--transition-fast), transform var(--transition-fast); }
    .kit-link-tile:hover { background: var(--color-surface); transform: translateY(-1px); box-shadow: var(--shadow-pop); }
  `,
})
export class Apps {
  protected readonly t = t;
  private readonly me = inject(MeApi);
  protected readonly apps = signal<Application[] | null>(null);
  /** The key of the line to show when the list could not be loaded. */
  protected readonly error = signal<ProfileKey | null>(null);

  constructor() {
    this.me.applications().then(
      (list) => this.apps.set(list),
      () => this.error.set('profile.apps.load_error'),
    );
  }
}
