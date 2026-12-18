import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { DirObject, GroupObj } from './admin-api';
import { AttrForm } from './attr-form';
import { GROUP_FIELDS } from './fields';
import { T } from './i18n';
import { Relations } from './relations';
import { can } from './rules';

/** A group's Attributes: name and description, then its members (design Decision 8, 9). */
@Component({
  selector: 'idp-group-attrs',
  imports: [AttrForm, Relations, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-card"><div class="kit-card-body">
      <idp-attr-form [title]="'admin.kind.group' | t" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </div></section>
    <idp-relations mode="members" [obj]="obj()" />
  `,
})
export class GroupAttrs {
  readonly obj = input.required<GroupObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = GROUP_FIELDS;
  protected readonly can = can;
}
