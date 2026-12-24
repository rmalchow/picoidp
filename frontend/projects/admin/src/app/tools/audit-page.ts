import { Icon, PageHead } from '@pico/pico-uikit';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { AuditList } from './audit-list';
import { t } from '../i18n/messages';
import { kt } from '@idp/i18n/kit';

/**
 * /audit: the whole directory's audit log, filtered in place (actor, action, period). Whoever holds admin on the
 * root folder only (the route's guard; the side navigation offers it only then).
 */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList, Icon, PageHead],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.audit_page.breadcrumb')"><ol><li>{{ kt('menu.admin') }}</li><li><span aria-current="page">{{ t('admin.audit.title') }}</span></li></ol></nav>
      <div class="kit-page-heading"><span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="history" /></span><h1>{{ t('admin.audit.title') }}</h1></div>
      <p class="kit-page-sub">{{ t('admin.audit_page.sub') }}</p>
    </kit-page-head>
    <idp-audit-list />
  `,
})
export class AuditPage {
  protected readonly t = t;
  protected readonly kt = kt;
}
