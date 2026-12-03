import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { DirObject, GroupObj } from './admin-api';
import { AttrForm } from './attr-form';
import { GROUP_FIELDS } from './fields';
import { ObjectActions } from './object-actions';
import { can } from './rules';

/** A group's Attributes: name and description, move and delete. */
@Component({
  selector: 'idp-group-attrs',
  imports: [AttrForm, ObjectActions],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Group" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <idp-object-actions [obj]="obj()" (changed)="changed.emit($event)" (deleted)="deleted.emit()" />
  `,
})
export class GroupAttrs {
  readonly obj = input.required<GroupObj>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly fields = GROUP_FIELDS;
  protected readonly can = can;
}
