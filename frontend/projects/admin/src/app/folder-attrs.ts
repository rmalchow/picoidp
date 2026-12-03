import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import type { DirObject, FolderObj, Kind } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { FOLDER_FIELDS } from './fields';
import { KIND_ICON, can } from './rules';
import { TreeStore } from './tree-store';

const GROUPS: readonly { kind: Kind; label: string }[] = [
  { kind: 'folder', label: 'Folders' },
  { kind: 'user', label: 'Users' },
  { kind: 'group', label: 'Groups' },
  { kind: 'client', label: 'Clients' },
];

/** A folder's Attributes (design Decision 6): its contents as chips grouped by kind, "New ▾", its name. */
@Component({
  selector: 'idp-folder-attrs',
  imports: [AttrForm, Chip, Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack', '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'menu.set(false)' },
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>Contents</h2>
        @if (can(obj(), 'create')) {
          <span class="pop new">
            <button type="button" class="primary" aria-haspopup="menu" [attr.aria-expanded]="menu()" (click)="menu.set(!menu())">
              <idp-icon name="plus" /> New <idp-icon name="chevron-down" />
            </button>
            @if (menu()) {
              <div class="pop-menu" role="menu">
                @for (k of kinds; track k) {
                  <a role="menuitem" [class]="'k-' + k" [routerLink]="['/objects', obj().id, 'new', k]"><idp-icon [name]="icon[k]" /> {{ k }}</a>
                }
              </div>
            }
          </span>
        }
      </div>
      @for (g of groups(); track g.kind) {
        <p class="group-label">{{ g.label }}</p>
        <ul class="rows">
          @for (c of g.items; track c.id) {
            <li class="row"><idp-chip [obj]="c" [showPath]="false" /></li>
          }
        </ul>
      } @empty {
        @if (loaded()) {
          <div class="empty small">
            <span class="big-ico k-folder"><idp-icon name="folder-open" /></span>
            <p>This folder is empty.</p>
          </div>
        }
      }
      <div class="pad"></div>
    </section>
    <section class="kit-section">
      <idp-attr-form title="Folder" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write') && obj().folder_id !== null" (changed)="changed.emit($event)" />
    </section>
  `,
  styles: `.pad { height: var(--space-2); } .group-label:first-of-type { padding-top: 0; }`,
})
export class FolderAttrs {
  private readonly store = inject(TreeStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  readonly obj = input.required<FolderObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = FOLDER_FIELDS;
  protected readonly can = can;
  protected readonly icon = KIND_ICON;
  protected readonly kinds: Kind[] = ['folder', 'user', 'group', 'client'];
  protected readonly menu = signal(false);
  private readonly children = computed(() => this.store.children().get(this.obj().id));
  protected readonly loaded = computed(() => !!this.children());
  protected readonly groups = computed(() => {
    const items = this.children() ?? [];
    return GROUPS.map((g) => ({ ...g, items: items.filter((c) => c.kind === g.kind) })).filter((g) => g.items.length);
  });

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => void this.store.load(id, true).catch(() => undefined));
    });
  }

  protected outside(e: Event): void {
    if (this.menu() && !this.host.contains(e.target as Node)) this.menu.set(false);
  }
}
