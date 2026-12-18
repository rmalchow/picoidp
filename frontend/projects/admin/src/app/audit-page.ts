import { PageHead } from '@shared-ui';
import { NoticeRow } from './page-head';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon } from '@idp/shared';
import { AuditList } from './audit-list';
import { T } from './i18n';

/** /admin/audit: the whole directory's audit log, filtered in place (actor, action, period, days). */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList, Icon, PageHead, NoticeRow, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="'admin.audit.location' | t"><ol><li>{{ 'admin.audit.administration' | t }}</li><li aria-current="page">{{ 'admin.audit.title' | t }}</li></ol></nav>
      <div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="history" /></span><h1>{{ 'admin.audit.title' | t }}</h1></div>
      <p class="kit-page-sub">{{ 'admin.audit.sub' | t }}</p>
      <idp-notice-row class="kit-ph-notice" />
    </kit-page-head>
    <section class="kit-card"><div class="kit-card-body"><idp-audit-list /></div></section>
  `,
})
export class AuditPage {
}
