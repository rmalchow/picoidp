import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon } from '@idp/kit';
import { AuditList } from './audit-list';

/** /admin/audit: the whole directory's audit log. */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="page-head">
      <nav class="adm-crumbs" aria-label="Location"><span>Activity</span><idp-icon class="sep" name="chevron-right" /><span aria-current="page">Audit log</span></nav>
      <div class="page-title"><h1>Audit log</h1></div>
      <p class="page-sub">Every change in the directory, newest first.</p>
    </div>
    <section class="card flush pad-top"><idp-audit-list /></section>
  `,
  styles: `.pad-top { padding-top: var(--space-4); }`,
})
export class AuditPage {}
