import { ChangeDetectionStrategy, Component, ElementRef, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, Pager, Paging, apiError } from '@idp/shared';
import { AdminApi, type DirObject, type FolderObj, type Kind, type ListObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Chip } from './chip';
import { FOLDER_FIELDS } from './fields';
import { type Key, T } from './i18n';
import { KINDS, KIND_ICON, PLURAL, can } from './rules';

/**
 * A folder's Attributes (design Decision 6), as the other kinds': its name, then its children in one
 * list, every kind mixed in the API's order, paged; the last row's "New ▾" menu leads to the create pages, this folder preselected.
 */
@Component({
  selector: 'idp-folder-attrs',
  imports: [AttrForm, Chip, Icon, Pager, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack', '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'menu.set(false)' },
  template: `
    <section class="kit-card"><div class="kit-card-body">
      <idp-attr-form [title]="'admin.kind.folder' | t" [obj]="obj()" [fields]="fields" [editable]="can(obj(), 'write') && obj().folder_id !== null" (changed)="changed.emit($event)" />
    </div></section>
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head"><div class="kit-bar-start"><h2>{{ 'admin.folder.children' | t }}</h2></div><div class="kit-bar-end"><kit-pager [paging]="paging" /></div></div><div class="kit-card-body">
      @if (paging.error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ apiError(e).message }}</p> }
      <ul class="kit-rows">
        @for (c of paging.items(); track c.id) {
          <li class="kit-row"><idp-chip [obj]="c" size="list" [showPath]="false" /></li>
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="kit-empty small">
          <span class="kit-big-ico kit-k-folder"><kit-icon name="folder-open" /></span>
          <p>{{ 'admin.folder.empty' | t }}</p>
        </div>
      }
      @if (can(obj(), 'create')) {
        <div class="kit-add-row new">
          <span class="idp-pop">
            <button type="button" aria-haspopup="menu" [attr.aria-expanded]="menu()" (click)="menu.set(!menu())">
              <kit-icon name="plus" /> {{ 'admin.folder.new' | t }} <kit-icon class="caret" name="chevron-down" />
            </button>
            @if (menu()) {
              <div class="kit-menu" role="menu" [attr.aria-label]="'admin.folder.new_menu' | t">
                @for (k of kinds; track k) {
                  <a role="menuitem" [class]="'k-' + k" [routerLink]="['/', plural[k], 'new']" [queryParams]="{ folder: obj().id }" (click)="menu.set(false)"><kit-icon [name]="icon[k]" /> {{ title[k] | t }}</a>
                }
              </div>
            }
          </span>
        </div>
      }
      @if (paging.items().length) {
        <div class="kit-list-foot"><span>{{ 'admin.common.range' | t: { from: paging.from(), to: paging.to(), total: paging.total() ?? '' } }}</span></div>
      }
    </div></section>
  `,
  styles: `
    .new { flex-direction: row; }
    .new .kit-menu { left: 0; right: auto; }
    .caret { margin-left: var(--space-1); }
  `,
})
export class FolderAttrs {
  protected readonly apiError = apiError;
  private readonly api = inject(AdminApi);
  readonly obj = input.required<FolderObj>();
  readonly changed = output<DirObject>();
  protected readonly fields = FOLDER_FIELDS;
  protected readonly can = can;
  protected readonly kinds = KINDS;
  protected readonly paging = new Paging<ListObj>();
  protected readonly plural = PLURAL;
  protected readonly title: Record<Kind, Key> = { folder: 'admin.kind.folder', user: 'admin.kind.user', group: 'admin.kind.group', client: 'admin.kind.client' };
  protected readonly icon = KIND_ICON;
  /** The "New ▾" menu: one entry per kind, each to its create page with this folder preselected. */
  protected readonly menu = signal(false);
  private readonly host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;

  protected outside(e: Event): void {
    if (this.menu() && !this.host.querySelector('.new .idp-pop')?.contains(e.target as Node)) this.menu.set(false);
  }

  constructor() {
    effect(() => {
      const id = this.obj().id;
      untracked(() => void this.paging.load((after, limit) => this.api.search('', { parent: id, inactive: true, after, limit })));
    });
  }
}
