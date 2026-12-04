import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Icon } from '@idp/kit';
import { AdminApi } from './admin-api';
import { PageHead } from './page-head';
import { PolicyEditor } from './policy-editor';
import { writesRootFolder } from './rules';
import { ThemeEditor } from './theme-editor';

/**
 * /admin/settings (admin-theming-ui design Decision 3): the idp's settings as a stack of sections, each
 * with its own editing: the default sign-in policy, then the default login theme.
 */
@Component({
  selector: 'idp-settings-page',
  imports: [Icon, PageHead, PolicyEditor, ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" aria-label="Location"><span>Administration</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">Settings</span></nav>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="cog" /></span><h1>Settings</h1></div>
      <p class="page-sub">Settings that apply to the whole idp.</p>
    </idp-page-head>
    <div class="kit-stack">
      <section class="kit-section"><idp-policy-editor [client]="null" [editable]="writes()" /></section>
      <section class="kit-section"><idp-theme-editor [client]="null" [editable]="writes()" /></section>
    </div>
  `,
})
export class SettingsPage {
  private readonly api = inject(AdminApi);
  /** The guard holds this already; the page does not rely on the guard alone. */
  protected readonly writes = computed(() => writesRootFolder(this.api.session()?.roots ?? []));
}
