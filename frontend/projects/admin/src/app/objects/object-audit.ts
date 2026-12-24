import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { AuditList } from '../tools/audit-list';
import type { DirObject } from './admin-api';

/**
 * The Audit tab: the audit trail of one object, newest first, with the audit page's filters and pager. It is the
 * shared audit list (tools/audit-list.ts) given the object; the list does its own card and paging.
 */
@Component({
  selector: 'idp-object-audit',
  imports: [AuditList],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<idp-audit-list [object]="obj().id" />`,
})
export class ObjectAudit {
  /** The object shown, from its page. */
  readonly obj = input.required<DirObject>();
}
