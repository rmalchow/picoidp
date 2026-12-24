import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  DataCell,
  DataList,
  Icon,
  type KitColumn,
  Notice,
  PageHead,
  Pager,
  Paging,
  Toggle,
  debounced,
} from '@pico/pico-uikit';
import { AdminApi, type Kind, type ListObj } from './admin-api';
import { type AdminKey, t } from '../i18n/messages';
import { KIND_ICONS, ObjectChip } from './object-chip';
import { PLURAL, displayName } from './rules';

/** The page's title per kind (the list's heading and its table label). */
const TITLE_KEYS: Record<Kind, AdminKey> = {
  folder: 'admin.title.folder',
  user: 'admin.title.user',
  group: 'admin.title.group',
  client: 'admin.title.client',
};

/** The search box's placeholder per kind. */
const PLACEHOLDER_KEYS: Record<Kind, AdminKey> = {
  folder: 'admin.object_list.placeholder_folder',
  user: 'admin.object_list.placeholder_user',
  group: 'admin.object_list.placeholder_group',
  client: 'admin.object_list.placeholder_client',
};

/** The count while a search or a filter is on ("3 users match"), per kind. */
const MATCH_KEYS: Record<Kind, AdminKey> = {
  folder: 'admin.list.matches_folder',
  user: 'admin.list.matches_user',
  group: 'admin.list.matches_group',
  client: 'admin.list.matches_client',
};

/** The count of all objects of a kind ("3 users in all"), per kind. */
const IN_ALL_KEYS: Record<Kind, AdminKey> = {
  folder: 'admin.object_list.in_all_folder',
  user: 'admin.object_list.in_all_user',
  group: 'admin.object_list.in_all_group',
  client: 'admin.object_list.in_all_client',
};

/**
 * /folders, /users, /groups, /clients (route data `kind`): one list per kind. The list is the page's content, so it
 * has no headline of its own: its search, filters and pager share the title bar (USAGE section 3, case D).
 * Search and filters are held here, not in the URL. Paging is by cursor, from the search API.
 */
@Component({
  selector: 'idp-object-list',
  imports: [DataCell, DataList, Icon, Notice, ObjectChip, PageHead, Pager, RouterLink, Toggle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kit-page-head>
      <nav class="kit-crumbs" [attr.aria-label]="t('admin.list.location')">
        <ol><li><span aria-current="page">{{ t('admin.common.directory') }}</span></li></ol>
      </nav>
      <div class="kit-page-heading">
        <span class="kit-big-ico" [class]="'kit-big-ico kit-k-' + kind()" aria-hidden="true"><kit-icon [name]="icon()" /></span>
        <h1>{{ title() }}</h1>
      </div>
      <p class="kit-page-sub" aria-live="polite">{{ countText() }}</p>
      @if (mayCreate()) {
        <div class="kit-ph-actions">
          <a class="kit-btn primary" [routerLink]="['/', plural(), 'new']"><kit-icon name="plus" /> {{ t('admin.create.new') }}</a>
        </div>
      }
      <div class="kit-ph-notice">
        @if (paging.error()) {
          <kit-notice tone="bad">{{ t('admin.object_list.load_failed') }}</kit-notice>
        }
      </div>
    </kit-page-head>

    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start">
          <div class="kit-search kit-search-field">
            <kit-icon name="search" />
            <input type="search" kitSearchKey maxlength="100" autocomplete="off" [attr.aria-label]="t('admin.common.search')"
              [placeholder]="placeholder()" [value]="text()" (input)="type($event)" />
          </div>
          @if (kind() === 'user') {
            <kit-toggle [checked]="awaiting()" (changed)="setAwaiting($event)">{{ t('admin.list.awaiting') }}</kit-toggle>
            <kit-toggle [checked]="inactive()" [disabled]="awaiting()" (changed)="inactive.set($event)">{{ t('admin.list.include_inactive') }}</kit-toggle>
          }
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>

      <div class="kit-card-body">
        <kit-data-list [columns]="columns()" [label]="title()">
          @for (o of paging.items(); track o.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().name">
                <idp-object-chip [obj]="o" />
              </kit-data-cell>
              <kit-data-cell [column]="cols().open">
                <span class="kit-row-actions">
                  <a class="kit-btn icon" [routerLink]="['/objects', o.id, 'attributes']" [attr.aria-label]="t('admin.list.open', { name: label(o) })"><kit-icon name="chevron-right" /></a>
                </span>
              </kit-data-cell>
            </div>
          } @empty {
            @if (!paging.loading() && !paging.error()) {
              <div class="kit-empty sm">
                @if (kind() === 'user' && awaiting() && !text()) {
                  <p>{{ t('admin.object_list.no_awaiting') }}</p>
                } @else if (text() || awaiting() || inactive()) {
                  <p>{{ t('admin.object_list.no_match') }}</p>
                  <button type="button" class="kit-btn link" (click)="clear()">{{ t('admin.list.clear') }}</button>
                } @else {
                  <p>{{ t('admin.object_list.none_yet') }}</p>
                }
              </div>
            }
          }
          @if (paging.items().length && paging.total() !== null) {
            <div class="kit-list-foot"><span>{{ countText() }}</span></div>
          }
        </kit-data-list>
      </div>
    </section>
  `,
  styles: `
  `,
})
export class ObjectList {
  protected readonly t = t;
  protected readonly cols = computed(() => ({
    name: { key: 'name', label: t('admin.common.name'), width: 'minmax(14rem, 1.6fr)' } satisfies KitColumn,
    open: { key: 'open', label: '', width: '2.5rem', align: 'end' } satisfies KitColumn,
  }));
  private readonly api = inject(AdminApi);

  /** From the route's data. */
  readonly kind = input.required<Kind>();

  /** The filters in force: the search text and the two user toggles. */
  protected readonly q = signal('');
  protected readonly text = signal('');
  protected readonly awaiting = signal(false);
  protected readonly inactive = signal(false);
  /** The pages of the list; the fetch reads the filters when it runs. */
  protected readonly paging = new Paging<ListObj>();
  protected readonly mayCreate = signal(false);

  protected readonly icon = computed(() => KIND_ICONS[this.kind()]);
  protected readonly title = computed(() => t(TITLE_KEYS[this.kind()]));
  protected readonly placeholder = computed(() => t(PLACEHOLDER_KEYS[this.kind()]));
  protected readonly plural = computed(() => PLURAL[this.kind()]);
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().name, this.cols().open]);

  private readonly debounce = debounced((v: string) => this.q.set(v.trim()));

  protected readonly countText = computed(() => {
    const n = this.paging.total();
    if (n === null) return ' ';
    return this.q() || this.awaiting() || this.inactive() ? t(MATCH_KEYS[this.kind()], { n }) : t(IN_ALL_KEYS[this.kind()], { n });
  });

  private readonly fetchPage = (cursor: string | undefined, limit: number) =>
    this.api.search(this.q(), {
      kinds: [this.kind()],
      inactive: this.kind() === 'user' && (this.inactive() || this.awaiting()),
      awaiting: this.kind() === 'user' && this.awaiting(),
      after: cursor,
      limit,
    });

  constructor() {
    void this.api.createsAnywhere().then((ok) => this.mayCreate.set(ok));
    effect(() => {
      this.kind();
      this.q();
      this.inactive();
      this.awaiting();
      untracked(() => void this.paging.load(this.fetchPage));
    });
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    this.debounce.call(v);
  }

  protected setAwaiting(on: boolean): void {
    this.awaiting.set(on);
    if (on) this.inactive.set(true);
  }

  protected clear(): void {
    this.text.set('');
    this.q.set('');
    this.awaiting.set(false);
    this.inactive.set(false);
  }

  protected label(o: ListObj): string {
    return this.kind() === 'user' && o.display_name ? o.display_name : displayName(o);
  }
}
