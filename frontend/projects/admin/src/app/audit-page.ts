import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon } from '@idp/kit';
import { AuditList } from './audit-list';
import { T } from './i18n';

/** /admin/audit: the whole directory's audit log. */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList, Icon, PageHead, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" [attr.aria-label]="'admin.audit.location' | t"><span>{{ 'admin.audit.administration' | t }}</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ 'admin.audit.title' | t }}</span></nav>
      <div class="page-title"><span class="idp-big-ico plain" aria-hidden="true"><idp-icon name="history" /></span><h1>{{ 'admin.audit.title' | t }}</h1></div>
      <p class="page-sub">{{ 'admin.audit.sub' | t }}</p>
    </idp-page-head>
    <section class="kit-card flush"><idp-audit-list /></section>
  `,
})
export class AuditPage {}
