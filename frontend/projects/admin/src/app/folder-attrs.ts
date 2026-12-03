import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import type { DirObject, FolderObj, Kind } from './admin-api';
import { AttrForm } from './attr-form';
import { FOLDER_FIELDS } from './fields';
import { ObjectActions } from './object-actions';
import { KIND_ICON, can } from './rules';
import { TreeStore } from './tree-store';

/** A folder's Attributes: its name, its contents with "New …", move and delete. */
@Component({
  selector: 'idp-folder-attrs',
  imports: [AttrForm, Icon, ObjectActions, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Folder" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write')" (changed)="changed.emit($event)" />
    </section>
    <section class="kit-section">
      <div class="kit-section-head">
        <h2>Contents</h2>
        @if (can(obj(), 'create')) {
          <div class="kit-form-actions">
            @for (k of kinds; track k) {
              <a class="button" [routerLink]="['/objects', obj().id, 'new', k]"><idp-icon name="plus" /> New {{ k }}</a>
            }
          </div>
        }
      </div>
      <table class="adm-table">
        <thead><tr><th>Name</th><th>Kind</th><th>Email</th><th>State</th></tr></thead>
        <tbody>
          @for (c of children(); track c.id) {
            <tr>
              <td><a [routerLink]="['/objects', c.id]"><idp-icon [name]="icon(c)" /> {{ c.name }}</a></td>
              <td>{{ c.kind }}</td>
              <td>{{ c.kind === 'user' ? c.email : '' }}</td>
              <td>{{ c.kind === 'user' ? (c.active ? 'active' : 'inactive') : '' }}</td>
            </tr>
          } @empty {
            <tr><td colspan="4" class="muted">Nothing here you can see.</td></tr>
          }
        </tbody>
      </table>
    </section>
    <idp-object-actions [obj]="obj()" (changed)="changed.emit($event)" (deleted)="deleted.emit()" />
  `,
})
export class FolderAttrs {
  private readonly store = inject(TreeStore);
  readonly obj = input.required<FolderObj>();
  readonly changed = output<DirObject>();
  readonly deleted = output<void>();
  protected readonly fields = FOLDER_FIELDS;
  protected readonly can = can;
  protected readonly kinds: Kind[] = ['folder', 'user', 'group', 'client'];
  protected readonly children = computed(() => this.store.children().get(this.obj().id) ?? []);

  constructor() {
    effect(() => void this.store.load(this.obj().id).catch(() => undefined));
  }

  protected icon(o: DirObject) {
    return KIND_ICON[o.kind];
  }
}
