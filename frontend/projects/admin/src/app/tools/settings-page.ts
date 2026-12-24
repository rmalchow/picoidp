import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, PageHead } from '@pico/pico-uikit';
import { PolicyEditor } from './policy-editor';
import { ThemeEditor } from './theme-editor';
import { writesRootFolder } from './rules';
import { type Root, ToolsApi } from './tools-api';
import { t } from '../i18n/messages';
import { kt } from '@idp/i18n/kit';

/**
 * /settings/:tab: the server's settings, one tab each: `sign-in` (the sign-in policy) and `theming` (the default login
 * theme). Whoever holds write on the root folder only (the route's guard; the side navigation offers it only then).
 * Without that write, the tabs show the values read only.
 */
@Component({
  selector: 'idp-settings-page',
  imports: [Icon, PageHead, PolicyEditor, RouterLink, ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.settings_page.breadcrumb')"><ol><li>{{ kt('menu.admin') }}</li><li><span aria-current="page">{{ t('admin.settings.title') }}</span></li></ol></nav>
      <div class="kit-page-heading"><span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="cog" /></span><h1>{{ t('admin.settings.title') }}</h1></div>
      <p class="kit-page-sub">{{ t('admin.settings_page.sub') }}</p>
      <nav class="kit-tabs" [attr.aria-label]="t('admin.settings_page.sections')">
        @for (tb of tabs; track tb.id) {
          <a [routerLink]="['/settings', tb.id]" [class.is-active]="tb.id === current()" [attr.aria-current]="tb.id === current() ? 'page' : null">{{ t(tb.labelKey) }}</a>
        }
      </nav>
    </kit-page-head>
    <div class="kit-stack">
      @if (current() === 'theming') {
        <idp-theme-editor [editable]="writes()" />
      } @else {
        <idp-policy-editor [editable]="writes()" />
      }
    </div>
  `,
})
export class SettingsPage implements OnInit {
  private readonly api = inject(ToolsApi);
  /** The route's `:tab`. */
  readonly tab = input<string>();
  protected readonly t = t;
  protected readonly kt = kt;
  protected readonly tabs = [
    { id: 'sign-in', labelKey: 'admin.settings.tab_sign_in' },
    { id: 'theming', labelKey: 'admin.settings.tab_theming' },
  ] as const;
  protected readonly current = computed(() => (this.tab() === 'theming' ? 'theming' : 'sign-in'));
  private readonly roots = signal<Root[]>([]);
  /** Write on the root folder: the editors offer Edit. */
  protected readonly writes = computed(() => writesRootFolder(this.roots()));

  ngOnInit(): void {
    this.api.session().then((s) => this.roots.set(s.roots), () => undefined);
  }
}
