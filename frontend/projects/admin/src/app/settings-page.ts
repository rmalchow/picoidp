import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi } from './admin-api';
import { PageHead } from './page-head';
import { PolicyEditor } from './policy-editor';
import { writesRootFolder } from './rules';
import { ThemeEditor } from './theme-editor';

/**
 * /admin/settings/{sign-in,theming}: the idp's default settings, one tab each, as a client's page has
 * them: the default sign-in policy, and the default login theme.
 */
@Component({
  selector: 'idp-settings-page',
  imports: [Icon, PageHead, PolicyEditor, RouterLink, ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" aria-label="Location"><span>Administration</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">Settings</span></nav>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="cog" /></span><h1>Settings</h1></div>
      <p class="page-sub">Settings that apply to the whole idp.</p>
      <nav class="kit-tabs" aria-label="Sections">
        @for (t of tabs; track t.id) {
          <a [routerLink]="['/settings', t.id]" [class.active]="t.id === current()" [attr.aria-current]="t.id === current() ? 'page' : null">{{ t.label }}</a>
        }
      </nav>
    </idp-page-head>
    <div class="kit-stack">
      @if (current() === 'theming') {
        <section class="kit-section"><idp-theme-editor [client]="null" [editable]="writes()" /></section>
      } @else {
        <section class="kit-section"><idp-policy-editor [client]="null" [editable]="writes()" /></section>
      }
    </div>
  `,
})
export class SettingsPage {
  private readonly api = inject(AdminApi);
  /** The route's `:tab`. */
  readonly tab = input<string>();
  protected readonly tabs = [
    { id: 'sign-in', label: 'Sign-in' },
    { id: 'theming', label: 'Theming' },
  ] as const;
  protected readonly current = computed(() => (this.tab() === 'theming' ? 'theming' : 'sign-in'));
  /** The guard holds this already; the page does not rely on the guard alone. */
  protected readonly writes = computed(() => writesRootFolder(this.api.session()?.roots ?? []));
}
