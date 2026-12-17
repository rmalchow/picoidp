import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Notice } from '@idp/shared';
import { T } from './i18n';
import { Notices } from './notices';

/**
 * <idp-notice-row class="kit-ph-notice" />: the admin's notice row of the page head: the one success notice of the last
 * action, in flow between the tabs and the content (D13, ci-ux 6.1.10). A page puts it as the last child of the shared
 * <kit-page-head> (@shared-ui), so the head's rows are selected one level deep; the row is hidden while it is empty.
 */
@Component({
  selector: 'idp-notice-row',
  imports: [Notice, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (notices.message(); as n) {
      <kit-notice tone="ok" [dismissible]="true" [dismissLabel]="'admin.common.dismiss' | t" (dismiss)="notices.clear()"><p>{{ n }}</p></kit-notice>
    }
  `,
})
export class NoticeRow {
  protected readonly notices = inject(Notices);
}
