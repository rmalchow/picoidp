import { ChangeDetectionStrategy, Component } from '@angular/core';
import { AuditList } from './audit-list';

/** /admin/audit: the whole directory's audit log. */
@Component({
  selector: 'idp-audit-page',
  imports: [AuditList],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Audit log</h1>
    <idp-audit-list />
  `,
})
export class AuditPage {}
