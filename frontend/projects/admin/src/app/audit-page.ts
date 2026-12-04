import { PageHead } from './page-head';
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon } from '@idp/kit';
import { AuditList } from './audit-list';

/** /admin/audit: the whole directory's audit log. */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList, Icon, PageHead],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <idp-page-head>
      <nav class="adm-crumbs" aria-label="Location"><span>Administration</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">Audit log</span></nav>
      <div class="page-title"><span class="big-ico plain" aria-hidden="true"><idp-icon name="history" /></span><h1>Audit log</h1></div>
      <p class="page-sub">Every change in the directory, newest first.</p>
    </idp-page-head>
    <section class="card flush"><idp-audit-list /></section>
  `,
})
export class AuditPage {}
