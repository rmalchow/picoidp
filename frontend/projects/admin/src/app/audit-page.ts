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
      <nav class="adm-crumbs" [attr.aria-label]="'audit.location' | t"><span>{{ 'audit.administration' | t }}</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">{{ 'audit.title' | t }}</span></nav>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="history" /></span><h1>{{ 'audit.title' | t }}</h1></div>
      <p class="page-sub">{{ 'audit.sub' | t }}</p>
    </idp-page-head>
    <section class="card flush"><idp-audit-list /></section>
  `,
})
export class AuditPage {}
