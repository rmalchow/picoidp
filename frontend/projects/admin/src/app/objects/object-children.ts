import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { DataCell, DataList, Icon, type KitColumn, Notice, Pager, Paging, type Fetch, debounced } from '@pico/pico-uikit';
import { AdminApi, type DirObject, type ListObj } from './admin-api';
import { ObjectChip } from './object-chip';
import { t } from '../i18n/messages';

/**
 * The contents of a folder, on its first tab: the objects directly in it (folders, users, groups and clients), paged,
 * each a chip linking to its own page, with its status pills after the name. A text filter searches within the folder.
 */
@Component({
  selector: 'idp-object-children',
  imports: [DataCell, DataList, Icon, Notice, ObjectChip, Pager],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start">
          <h2>{{ t('admin.object_children.title') }}</h2>
          <div class="kit-search kit-search-field">
            <kit-icon name="search" />
            <input type="search" kitSearchKey maxlength="100" autocomplete="off" [attr.aria-label]="t('admin.common.search')"
              [placeholder]="t('admin.object_children.placeholder')" [value]="text()" (input)="type($event)" />
          </div>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      <div class="kit-card-body">
        @if (paging.error()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_children.load_failed') }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.object_children.title')">
          @for (o of paging.items(); track o.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().name">
                <idp-object-chip [obj]="o" />
              </kit-data-cell>
            </div>
          } @empty {
            @if (!paging.loading() && !paging.error()) {
              <div class="kit-empty sm">
                @if (text()) {
                  <p>{{ t('admin.object_children.no_match') }}</p>
                  <button type="button" class="kit-btn link" (click)="clear()">{{ t('admin.list.clear') }}</button>
                } @else {
                  <p>{{ t('admin.object_children.none') }}</p>
                }
              </div>
            }
          }
        </kit-data-list>
      </div>
    </section>
  `,
})
export class ObjectChildren {
  protected readonly t = t;
  /** The columns, their labels in the current language. */
  protected readonly cols = computed(() => ({
    name: { key: 'name', label: t('admin.common.name'), width: 'minmax(14rem, 1fr)' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().name]);
  private readonly api = inject(AdminApi);

  /** The folder shown, from its page. */
  readonly obj = input.required<DirObject>();

  /** The filter as typed, and the same text once the typing pauses: the fetch reads the latter. */
  protected readonly text = signal('');
  private readonly q = signal('');
  private readonly debounce = debounced((v: string) => this.q.set(v.trim()));

  protected readonly paging = new Paging<ListObj>();

  /** One page of the folder's direct children, matching the filter when there is one. */
  private readonly fetchPage: Fetch<ListObj> = async (cursor, limit) => {
    const page = await this.api.search(this.q(), { parent: this.obj().id, inactive: true, after: cursor, limit });
    return { items: page.items, next: page.next, total: page.total };
  };

  constructor() {
    effect(() => {
      this.obj();
      this.q();
      untracked(() => void this.paging.load(this.fetchPage));
    });
  }

  protected type(e: Event): void {
    const v = (e.target as HTMLInputElement).value;
    this.text.set(v);
    this.debounce.call(v);
  }

  protected clear(): void {
    this.text.set('');
    this.q.set('');
  }
}
