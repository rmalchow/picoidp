import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/shared';
import { AdminApi } from './admin-api';
import { T, type Key } from './i18n';
import { PageHead } from '@shared-ui';
import { NoticeRow } from './page-head';
import { PolicyEditor } from './policy-editor';
import { writesRootFolder } from './rules';
import { ThemeEditor } from './theme-editor';

/**
 * /admin/settings/{sign-in,theming}: the idp's settings, one tab each:
 * the server-wide sign-in setting, and the default login theme.
 */
@Component({
  selector: 'idp-settings-page',
  imports: [Icon, PageHead, NoticeRow, PolicyEditor, RouterLink, T, ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="'admin.settings.location' | t"><ol><li>{{ 'admin.settings.administration' | t }}</li><li aria-current="page">{{ 'admin.settings.title' | t }}</li></ol></nav>
      <div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="cog" /></span><h1>{{ 'admin.settings.title' | t }}</h1></div>
      <p class="kit-page-sub">{{ 'admin.settings.sub' | t }}</p>
      <nav class="kit-tabs" [attr.aria-label]="'admin.settings.sections' | t">
        @for (t of tabs; track t.id) {
          <a [routerLink]="['/settings', t.id]" [class.is-active]="t.id === current()" [attr.aria-current]="t.id === current() ? 'page' : null">{{ t.label | t }}</a>
        }
      </nav>
      <idp-notice-row class="kit-ph-notice" />
    </kit-page-head>
    <div class="kit-stack">
      @if (current() === 'theming') {
        <idp-theme-editor class="kit-card kit-card-vpadded kit-card-hpadded" [client]="null" [editable]="writes()" />
      } @else {
        <idp-policy-editor [editable]="writes()" />
      }
    </div>
  `,
})
export class SettingsPage {
  private readonly api = inject(AdminApi);
  /** The route's `:tab`. */
  readonly tab = input<string>();
  protected readonly tabs: readonly { id: 'sign-in' | 'theming'; label: Key }[] = [
    { id: 'sign-in', label: 'admin.settings.tab_sign_in' },
    { id: 'theming', label: 'admin.settings.tab_theming' },
  ];
  protected readonly current = computed(() => (this.tab() === 'theming' ? 'theming' : 'sign-in'));
  /** The guard holds this already; the page does not rely on the guard alone. */
  protected readonly writes = computed(() => writesRootFolder(this.api.session()?.roots ?? []));
}
