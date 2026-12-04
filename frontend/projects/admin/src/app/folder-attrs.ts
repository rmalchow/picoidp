import { ChangeDetectionStrategy, Component, ElementRef, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon } from '@idp/kit';
import { AdminApi, type DirObject, type FolderObj, type Kind, type Page } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { FOLDER_FIELDS } from './fields';
import { Pager } from './pager';
import { Paging } from './paging';
import { KIND_ICON, can } from './rules';

/**
 * One page of a folder's children, cut from the whole listing: GET /api/folders/{id}/children is not
 * paged, so the cursor is the offset of the page's first child.
 */
export function pageOf<T>(all: readonly T[], cursor: string | undefined, limit: number): Page<T> {
  const from = Number(cursor ?? 0);
  const to = from + limit;
  return { items: all.slice(from, to), next: to < all.length ? String(to) : null, total: all.length };
}

/**
 * A folder's Attributes (design Decision 6), as the other kinds': its name, then its children in one
 * list, every kind mixed in the API's order, paged; the last row's "New ▾" menu leads to the create pages, this folder preselected.
 */
@Component({
  selector: 'idp-folder-attrs',
  imports: [AttrForm, Chip, Icon, Pager, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack', '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'menu.set(false)' },
  template: `
    <section class="kit-section">
      <idp-attr-form title="Folder" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write') && obj().folder_id !== null" (changed)="changed.emit($event)" />
    </section>
    <section class="card flush">
      <div class="kit-section-head"><h2>Children</h2></div>
      <div class="toolbar"><idp-pager [paging]="paging" /></div>
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (c of paging.items(); track c.id) {
          <li class="row"><idp-chip [obj]="c" size="list" [showPath]="false" /></li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty small">
          <span class="big-ico k-folder"><idp-icon name="folder-open" /></span>
          <p>This folder is empty.</p>
        </div>
      }
      @if (can(obj(), 'create')) {
        <div class="add-row new">
          <span class="pop">
            <button type="button" aria-haspopup="menu" [attr.aria-expanded]="menu()" (click)="menu.set(!menu())">
              <idp-icon name="plus" /> New <idp-icon class="caret" name="chevron-down" />
            </button>
            @if (menu()) {
              <div class="pop-menu" role="menu" aria-label="New object in this folder">
                @for (k of kinds; track k) {
                  <a role="menuitem" [class]="'k-' + k" [routerLink]="['/', plural[k], 'new']" [queryParams]="{ folder: obj().id }" (click)="menu.set(false)"><idp-icon [name]="icon[k]" /> {{ title[k] }}</a>
                }
              </div>
            }
          </span>
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot"><span>{{ paging.from() }}–{{ paging.to() }} of {{ paging.total() }}</span></div>
      }
    </section>
  `,
  styles: `
    .toolbar { border-top: 0; padding-top: 0; }
    .new { flex-direction: row; }
    .new .pop-menu { left: 0; right: auto; }
    .caret { margin-left: var(--space-1); }
  `,
})
export class FolderAttrs {
  private readonly api = inject(AdminApi);
  readonly obj = input.required<FolderObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = FOLDER_FIELDS;
  protected readonly can = can;
  protected readonly kinds: Kind[] = ['folder', 'user', 'group', 'client'];
  protected readonly paging = new Paging<DirObject>();
  protected readonly plural: Record<Kind, string> = { folder: 'folders', user: 'users', group: 'groups', client: 'clients' };
  protected readonly title: Record<Kind, string> = { folder: 'Folder', user: 'User', group: 'Group', client: 'Client' };
  protected readonly icon = KIND_ICON;
  /** The "New ▾" menu: one entry per kind, each to its create page with this folder preselected. */
  protected readonly menu = signal(false);
  private readonly host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;

  protected outside(e: Event): void {
    if (this.menu() && !this.host.querySelector('.new .pop')?.contains(e.target as Node)) this.menu.set(false);
  }

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => {
        let all: Promise<DirObject[]> | null = null;
        void this.paging.load(async (cursor, limit) => pageOf(await (all ??= this.api.children(id)), cursor, limit));
      });
    });
  }
}
