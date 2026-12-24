import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Combobox, Confirm, DataCell, DataList, type Fetch, type KitColumn, Notice, Pager, Paging, debounced } from '@pico/pico-uikit';
import { AdminApi, type ClientObj, type ClientPrincipal, type Kind, type ListObj } from './admin-api';
import { type AdminKey, t } from '../i18n/messages';
import { type ChipObj, ObjectChip } from './object-chip';
import { can, displayName, kindWord } from './rules';

type PrincipalKind = ClientPrincipal['principal_kind'];

/** The plural name of each kind, as the filter's options and the pill show it. */
const KIND_LABELS: Record<'user' | 'group' | 'folder', AdminKey> = {
  user: 'admin.client.users',
  group: 'admin.client.groups',
  folder: 'admin.client.folders',
};

/** The question that asks before a principal is removed, by its kind. */
const REMOVE_QUESTIONS: Record<'user' | 'group' | 'folder', AdminKey> = {
  user: 'admin.client.remove_user',
  group: 'admin.client.remove_group',
  folder: 'admin.client.remove_folder',
};

/** A row of the list: the principal, by its name when the caller can read it. */
interface PrincipalRow {
  id: string;
  kind: PrincipalKind;
  name: string;
}

/**
 * Who may sign in to a client: its principals (users, groups and folders), as a paged list filtered by text and kind,
 * with the add row (a search for one principal) and remove (asks first with the inline confirm). The client it answers
 * with is passed up, so that the editor and the page hold the same client.
 */
@Component({
  selector: 'idp-object-client-principals',
  imports: [Combobox, Confirm, DataCell, DataList, Notice, ObjectChip, Pager],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.client.who') }}</h2></div>
      </div>
      <div class="kit-toolbar">
        <div class="kit-bar-start">
          <div class="kit-search kit-search-field">
            <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="t('admin.client.filter_who')" [placeholder]="t('admin.client.filter')"
              [value]="q()" (input)="type($event)" />
          </div>
          <select [attr.aria-label]="t('admin.client.kind')" (change)="setKind($event)">
            <option value="" [selected]="!kind()">{{ t('admin.client.all_kinds') }}</option>
            @for (k of kinds; track k) { <option [value]="k" [selected]="kind() === k">{{ kindLabel(k) }}</option> }
          </select>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      <div class="kit-card-body">
        @if (notice(); as n) { <div class="kit-card-pad"><kit-notice [tone]="n.tone">{{ n.text }}</kit-notice></div> }
        @if (paging.error()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_client_principals.load_failed') }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.client.who')">
          @for (p of paging.items(); track p.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().who">
                <idp-object-chip [obj]="chipOf(p)" />
                @if (p.kind === 'folder') { <span class="kit-note" [title]="t('admin.client.below_title')">{{ t('admin.client.below') }}</span> }
              </kit-data-cell>
              <kit-data-cell [column]="cols().remove">
                @if (canWrite()) {
                  <span class="kit-row-actions">
                    <kit-confirm [iconOnly]="true" [label]="t('admin.theme.remove_aria', { name: p.name })" [question]="question(p)"
                      [cancelLabel]="t('admin.object_client_principals.keep')" [confirmLabel]="t('admin.common.remove')" [busy]="busy()"
                      (confirmed)="remove(p)" />
                  </span>
                }
              </kit-data-cell>
            </div>
          } @empty {
            @if (!paging.loading() && !paging.error()) {
              <div class="kit-empty sm"><p>{{ filtered() ? t('admin.client.nothing') : t('admin.client.nobody', { name: obj().name }) }}</p></div>
            }
          }
          @if (canWrite()) {
            <div class="kit-row kit-data-row add-row" role="row">
              <kit-data-cell [column]="cols().who">
                @if (adding(); as p) {
                  <span>{{ nameOf(p) }}</span> <span class="kit-pill">{{ kindLabel(p.kind) }}</span>
                  <span class="kit-form-foot">
                    <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="adding.set(null)">{{ t('admin.common.cancel') }}</button>
                    <button type="button" class="kit-btn primary" [disabled]="busy()" (click)="add(p)">{{ t('admin.common.add') }}</button>
                  </span>
                } @else {
                  <kit-combobox inputId="principal-pick" [label]="t('admin.client.add_who')" [placeholder]="t('admin.object_client_principals.add_placeholder')"
                    [noMatch]="t('admin.client.nothing')" [clearLabel]="t('admin.ffield.clear_title')" [lookUp]="lookUp" [textOf]="textOf" [minLength]="0"
                    (picked)="adding.set($event)" />
                }
              </kit-data-cell>
              <kit-data-cell [column]="cols().remove"></kit-data-cell>
            </div>
          }
        </kit-data-list>
      </div>
    </section>

  `,
})
export class ObjectClientPrincipals {
  protected readonly t = t;
  protected readonly cols = computed(() => ({
    who: { key: 'who', label: t('admin.access.who'), width: 'minmax(14rem, 1.6fr)' } satisfies KitColumn,
    remove: { key: 'remove', label: '', width: 'minmax(14rem, auto)', align: 'end' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().who, this.cols().remove]);
  protected readonly kinds: PrincipalKind[] = ['user', 'group', 'folder'];
  private readonly api = inject(AdminApi);

  /** The client, from its page. */
  readonly obj = input.required<ClientObj>();
  /** The client as the API answered an add or a remove. */
  readonly changed = output<ClientObj>();

  protected readonly canWrite = computed(() => can(this.obj(), 'write'));
  protected readonly q = signal('');
  protected readonly kind = signal<'' | PrincipalKind>('');
  protected readonly filtered = computed(() => !!this.q().trim() || !!this.kind());
  protected readonly busy = signal(false);
  protected readonly notice = signal<{ tone: 'ok' | 'bad'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly addError = signal<string | null>(null);
  /** The object picked in the add row, not yet added. */
  protected readonly adding = signal<ListObj | null>(null);
  protected readonly paging = new Paging<PrincipalRow>();
  protected chipOf(p: PrincipalRow): ChipObj {
    return { id: p.id, name: p.name, kind: p.kind };
  }
  private readonly debounce = debounced(() => void this.paging.load(this.fetchPage));

  protected readonly lookUp = (q: string) =>
    this.api.search(q, { kinds: ['user', 'group', 'folder'], limit: 10 }).then((p) => p.items);
  protected readonly textOf = (o: ListObj): string => displayName(o);

  /** One page of principals, each named where the caller can read it (one search per page). */
  private readonly fetchPage: Fetch<PrincipalRow> = async (cursor, limit) => {
    const kind = this.kind();
    const page = await this.api.clientPrincipals(this.obj().id, {
      q: this.q().trim(),
      kinds: kind ? [kind] : undefined,
      after: cursor,
      limit,
    });
    const ids = page.items.map((p) => p.principal_id);
    const names = new Map<string, ListObj>();
    if (ids.length) {
      for (const o of (await this.api.search('', { ids, inactive: true, limit: ids.length })).items) names.set(o.id, o);
    }
    return {
      items: page.items.map((p) => ({
        id: p.principal_id,
        kind: p.principal_kind,
        name: this.nameOf({ id: p.principal_id, kind: p.principal_kind, ...names.get(p.principal_id) }),
      })),
      next: page.next,
      total: page.total,
    };
  };

  constructor() {
    // Another client on the page: the filters clear and the list starts over.
    effect(() => {
      this.obj();
      untracked(() => {
        this.q.set('');
        this.kind.set('');
        this.adding.set(null);
        this.notice.set(null);
        void this.paging.load(this.fetchPage);
      });
    });
  }

  protected type(e: Event): void {
    this.q.set((e.target as HTMLInputElement).value);
    this.debounce.call();
  }

  protected setKind(e: Event): void {
    this.kind.set((e.target as HTMLSelectElement).value as '' | PrincipalKind);
    void this.paging.load(this.fetchPage);
  }

  protected kindLabel(k: Kind): string {
    const key = KIND_LABELS[k as keyof typeof KIND_LABELS];
    return key ? t(key) : k;
  }

  /** A principal's name, or its kind and a short id when the caller cannot read it. */
  protected nameOf(o: { id: string; kind: PrincipalKind | Kind; name?: string; display_name?: string }): string {
    if (o.name === undefined) return `${kindWord(o.kind as Kind)} ${o.id.slice(0, 8)}`;
    return displayName({ id: o.id, kind: o.kind as Kind, name: o.name });
  }

  protected question(p: PrincipalRow): string {
    const q = t(REMOVE_QUESTIONS[p.kind as keyof typeof REMOVE_QUESTIONS], { name: p.name });
    return !this.filtered() && this.paging.total() === 1 ? t('admin.client.remove_last', { question: q, client: this.obj().name }) : q;
  }

  protected async add(p: ListObj): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.addError.set(null);
    try {
      const client = await this.api.addClientPrincipal(this.obj().id, p.id);
      this.changed.emit(client);
      this.adding.set(null);
      this.notice.set({ tone: 'ok', text: t('admin.client.added', { name: displayName(p), client: this.obj().name }) });
      await this.paging.load(this.fetchPage);
    } catch {
      this.addError.set(t('admin.object_client_principals.add_failed'));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(p: PrincipalRow): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    try {
      const client = await this.api.removeClientPrincipal(this.obj().id, p.id);
      this.changed.emit(client);
      this.notice.set({ tone: 'ok', text: t('admin.client.removed', { name: p.name, client: this.obj().name }) });
      await this.paging.reload();
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_client_principals.remove_failed') });
    } finally {
      this.busy.set(false);
    }
  }
}
