import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi } from './admin-api';
import { T, type Key } from './i18n';
import { PageHead } from './page-head';
import { PolicyEditor } from './policy-editor';
import { writesRootFolder } from './rules';
import { ThemeEditor } from './theme-editor';

/**
 * /admin/settings/{sign-in,theming}: the idp's settings, one tab each:
 * the server-wide sign-in setting, and the default login theme.
 */
@Component({
  selector: 'idp-settings-page',
  imports: [Icon, PageHead, PolicyEditor, RouterLink, T, ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" [attr.aria-label]="'admin.settings.location' | t"><span>{{ 'admin.settings.administration' | t }}</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ 'admin.settings.title' | t }}</span></nav>
      <div class="page-title"><span class="idp-big-ico plain" aria-hidden="true"><idp-icon name="cog" /></span><h1>{{ 'admin.settings.title' | t }}</h1></div>
      <p class="page-sub">{{ 'admin.settings.sub' | t }}</p>
      <nav class="kit-tabs" [attr.aria-label]="'admin.settings.sections' | t">
        @for (t of tabs; track t.id) {
          <a [routerLink]="['/settings', t.id]" [class.is-active]="t.id === current()" [attr.aria-current]="t.id === current() ? 'page' : null">{{ t.label | t }}</a>
        }
      </nav>
    </idp-page-head>
    <div class="kit-stack">
      @if (current() === 'theming') {
        <section class="kit-card"><idp-theme-editor [client]="null" [editable]="writes()" /></section>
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
