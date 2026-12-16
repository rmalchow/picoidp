import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { type Application, AppTiles, apiError } from '@idp/kit';
import { T } from './i18n';
import { MeApi } from './me-api';

/**
 * My apps: the applications the user may open, from GET /api/me/applications, as the admin Overview's
 * My applications shows them (kit AppTiles); "/" focuses the filter shown above APP_FILTER_ABOVE of them.
 */
@Component({
  selector: 'idp-apps',
  imports: [AppTiles, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <h1 class="kit-page-title">{{ 'profile.nav.apps' | t }}</h1>
    <idp-app-tiles [apps]="apps()" [shortcut]="true">
      @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
    </idp-app-tiles>
  `,
  styles: `
    .kit-notice { margin: 0 var(--space-5) var(--space-5); }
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
}
