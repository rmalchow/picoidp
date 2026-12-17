import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { APP_FILTER_ABOVE, type Application, AppFilter, AppTiles, Icon, PageHead, apiError, kt } from '@idp/shared';
import { T } from './i18n';
import { MeApi } from './me-api';

/**
 * My apps: the applications the user may open, from GET /api/me/applications, as the admin Overview's
 * My applications shows them (kit AppTiles); "/" focuses the filter shown above APP_FILTER_ABOVE of them.
 */
@Component({
  selector: 'idp-apps',
  imports: [AppFilter, AppTiles, Icon, PageHead, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <kit-page-head><div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="app" /></span><h1>{{ 'profile.nav.apps' | t }}</h1></div></kit-page-head>
    <kit-app-tiles [apps]="apps()" [(query)]="query" [filter]="(apps()?.length ?? 0) > filterAbove"
      [empty]="kitT('apps.empty')" [noMatch]="kitT('apps.none_match')">
      <idp-app-filter filter [(query)]="query" [shortcut]="true" />
      @if (error(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
    </kit-app-tiles>
  `,
  styles: `
    .kit-notice { margin: 0 var(--space-5) var(--space-5); }
  `,
})
export class Apps {
  private readonly me = inject(MeApi);
  protected readonly apps = signal<Application[] | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly query = signal('');
  protected readonly filterAbove = APP_FILTER_ABOVE;
  protected readonly kitT = kt;

  constructor() {
    this.me.applications().then(
      (list) => this.apps.set(list),
      (err) => this.error.set(apiError(err).message),
    );
  }
}
