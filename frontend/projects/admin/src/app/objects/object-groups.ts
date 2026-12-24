import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, HostListener, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Combobox, DataCell, DataList, KitValueTemplate, MultiValue, Icon, type Fetch, type KitColumn, Notice, Pager, Paging } from '@pico/pico-uikit';
import { AdminApi, type DirObject, type ListObj, type Membership } from './admin-api';
import { type ChipObj, ObjectChip } from './object-chip';
import { type MembershipRenewal, type MembershipTarget, MembershipDialogs } from './object-membership';
import { ADD_EXPIRY_VARIANT, ExpiryChoice, type ExpiryPreset, expiryAt } from './expiry-presets';
import { can, day, displayName } from './rules';
import { t } from '../i18n/messages';

/** A row of the list: one membership of the user, with its group's name where the caller can read it. */
interface GroupRow {
  id: string;
  groupId: string;
  /** The group as the chip shows it: the listed object, or only its id and kind when the caller cannot read it. */
  obj: ChipObj;
  name: string;
  canManage: boolean;
  expires_at: string | null;
  note: string;
  membership: Membership;
}

/**
 * The groups of a user, on its Groups tab: the mirror of a group's members. The paged list of memberships (each row's
 * menu renews or removes, both asking in a dialog), and the add row: pick one or more groups, an expiry preset (Never
 * by default) and a note, then Add.
 */
@Component({
  selector: 'idp-object-groups',
  imports: [ExpiryChoice, Combobox, KitValueTemplate, MultiValue, DataCell, DataList, Icon, Notice, ObjectChip, MembershipDialogs, Pager],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    .pending { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-block: var(--space-2); }
  `,
  template: `
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.title.group') }}</h2></div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      <div class="kit-card-body">
        @if (notice(); as n) { <div class="kit-card-pad"><kit-notice [tone]="n.tone">{{ n.text }}</kit-notice></div> }
        @if (addError(); as e) { <div class="kit-card-pad"><kit-notice tone="bad">{{ e }}</kit-notice></div> }
        @if (paging.error()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_groups.load_failed') }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.title.group')">
          @for (g of paging.items(); track g.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().group">
                <idp-object-chip [obj]="g.obj" />
                @if (g.note) { <span class="kit-chip-path">{{ g.note }}</span> }
              </kit-data-cell>
              <kit-data-cell [column]="cols().expires">{{ g.expires_at ? day(g.expires_at) : t('admin.object_groups.never') }}</kit-data-cell>
              <kit-data-cell [column]="cols().remove">
                @if (g.canManage) {
                  <span class="kit-row-actions">
                    <span class="idp-row-menu">
                      <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === g.id"
                        [attr.aria-label]="t('admin.object_groups.actions_of', { name: nameOf(g) })" (click)="toggleMenu(g.id)"><kit-icon name="more" /></button>
                      @if (menuOf() === g.id) {
                        <div class="kit-menu" role="menu">
                          <button type="button" role="menuitem" [disabled]="!g.expires_at"
                            [attr.title]="g.expires_at ? null : t('admin.object_groups.renew_never')" (click)="openRenew(g)"><kit-icon name="rotate-cw" /> {{ t('admin.rel.renew') }}</button>
                          <button type="button" role="menuitem" (click)="openRemove(g)"><kit-icon name="x" /> {{ t('admin.common.remove') }}</button>
                        </div>
                      }
                    </span>
                  </span>
                }
              </kit-data-cell>
            </div>
          } @empty {
            @if (!paging.loading() && !paging.error()) {
              <div class="kit-empty sm"><p>{{ t('admin.object_groups.none') }}</p></div>
            }
          }
          <div class="kit-row kit-data-row add-row" role="row">
            <div class="idp-add-span">
              <span class="kit-label idp-add-title">{{ t('admin.object_groups.add_headline') }}</span>
              <kit-multi #picks variant="tags" addControl="none" [(values)]="pending" [textOf]="groupText"
                                [addLabel]="t('admin.kind.group')" [removeLabel]="unpickLabel" [duplicateText]="duplicateLabel" (added)="addError.set(null)">
              <ng-template kitValue let-g><idp-object-chip [obj]="g" size="compact" /></ng-template>
              <kit-combobox inputId="group-pick" [label]="t('admin.kind.group')" [placeholder]="t('admin.object_groups.pick_placeholder')"
                              [listLabel]="t('admin.title.group')" [noMatch]="t('admin.object_groups.pick_none')" [clearLabel]="t('admin.object_groups.pick_clear')"
                              [lookUp]="lookUpGroups" [textOf]="groupText" [minLength]="0" [(query)]="query" (picked)="picks.add($event)" (cleared)="query.set('')" />
              </kit-multi>
            </div>
          </div>
          @if (pending().length) {
            <div class="kit-row kit-data-row add-row" role="row">
              <div class="idp-add-span">
                <div class="idp-add-fields">
                  <textarea class="idp-note" rows="2" maxlength="200" [attr.aria-label]="t('admin.object_groups.note')" [placeholder]="t('admin.rel.note_optional')"
                                    [value]="note()" (input)="note.set(value($event))"></textarea>
                  <idp-expiry-choice [label]="t('admin.field.expires')" [variant]="expiryVariant" [(value)]="expiry" />
                </div>
                <span class="kit-form-foot">
                  <button type="button" class="kit-btn ghost" [disabled]="busy()" (click)="cancelAdd()">{{ t('admin.common.cancel') }}</button>
                  <button type="button" class="kit-btn primary" [disabled]="busy() || !pending().length || !expiry()" (click)="add()">{{ t('admin.common.add') }}</button>
                </span>
              </div>
            </div>
          }
</kit-data-list>
      </div>
    </section>

    <idp-membership-dialogs #dialogs [removeQuestion]="t('admin.object_groups.remove_question')" (renewed)="onRenewed($event)" (removed)="onRemoved($event)" />
  `,
})
export class ObjectGroups {
  protected readonly t = t;
  protected readonly day = day;
  protected readonly expiryVariant = ADD_EXPIRY_VARIANT;
  protected readonly cols = computed(() => ({
    group: { key: 'group', label: t('admin.kind.group'), width: 'minmax(0, 1fr)' } satisfies KitColumn,
    expires: { key: 'expires', label: t('admin.field.expires'), width: 'minmax(0, 1fr)' } satisfies KitColumn,
    remove: { key: 'remove', label: '', width: 'minmax(6rem, auto)', align: 'end' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().group, this.cols().expires, this.cols().remove]);
  private readonly api = inject(AdminApi);

  /** The user shown, from its page. */
  readonly obj = input.required<DirObject>();

  protected readonly dialogs = viewChild.required(MembershipDialogs);
  protected readonly paging = new Paging<GroupRow>();
  protected readonly notice = signal<{ tone: 'ok' | 'bad'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly addError = signal<string | null>(null);
  protected readonly query = signal('');
  /** The groups picked for the add row, not yet added. */
  protected readonly pending = signal<ListObj[]>([]);
  protected readonly busy = signal(false);
  /** The expiry preset of the membership about to be added: Never unless another is chosen. */
  protected readonly expiry = signal<ExpiryPreset | null>(null);
  protected readonly note = signal('');
  /** The row whose action menu is open. */
  protected readonly menuOf = signal<string | null>(null);

  protected nameOf(g: GroupRow): string {
    return g.name || g.groupId.slice(0, 8);
  }

  protected toggleMenu(id: string): void {
    this.menuOf.set(this.menuOf() === id ? null : id);
  }

  /** A click outside a row's menu closes it. */
  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.idp-row-menu')) this.menuOf.set(null);
  }

  protected openRenew(g: GroupRow): void {
    this.menuOf.set(null);
    this.dialogs().openRenew(this.targetOf(g));
  }

  protected openRemove(g: GroupRow): void {
    this.menuOf.set(null);
    this.dialogs().openRemove(this.targetOf(g));
  }

  /** The membership a row's dialogs act on: its group, and this user in it. */
  private targetOf(g: GroupRow): MembershipTarget {
    return { groupId: g.groupId, userId: this.obj().id, name: this.nameOf(g), note: g.note };
  }

  protected readonly lookUpGroups = (q: string) => this.api.search(q, { kinds: ['group'], limit: 5 }).then((p) => p.items);
  protected readonly groupText = (o: ListObj): string => displayName(o);

  /** One page of the user's memberships, each with its group's name and whether the caller may manage it. */
  private readonly fetchPage: Fetch<GroupRow> = async (cursor, limit) => {
    const page = await this.api.memberships(this.obj().id, { after: cursor, limit });
    const ids = [...new Set(page.items.map((m: Membership) => m.group_id))];
    const groups = new Map<string, ListObj>();
    if (ids.length) {
      for (const o of (await this.api.search('', { ids, inactive: true, limit: ids.length })).items) groups.set(o.id, o);
    }
    return {
      items: page.items.map((m: Membership) => {
        const g = groups.get(m.group_id);
        return {
          id: m.id,
          groupId: m.group_id,
          obj: g ?? { id: m.group_id, kind: 'group' },
          name: g ? displayName(g) : '',
          canManage: can(g, 'members'),
          expires_at: m.expires_at,
          note: m.note ?? '',
          membership: m,
        };
      }),
      next: page.next,
      total: page.total,
    };
  };

  constructor() {
    effect(() => {
      this.obj();
      untracked(() => void this.paging.load(this.fetchPage));
    });
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement | HTMLSelectElement).value;
  }

  /** The name a picked value's X gives its button. */
  protected readonly unpickLabel = (text: string): string => t('admin.object_groups.unpick', { name: text });

  /** A value picked twice: the line the field shows. */
  protected readonly duplicateLabel = (text: string): string => t('admin.common.already_listed', { name: text });

  protected cancelAdd(): void {
    this.pending.set([]);
    this.query.set('');
    this.expiry.set(null);
    this.note.set('');
    this.addError.set(null);
  }

  /** Adds the user to every picked group, with the same expiry and note. */
  protected async add(): Promise<void> {
    const groups = this.pending();
    if (!groups.length || !this.expiry() || this.busy()) return;
    this.busy.set(true);
    this.addError.set(null);
    const expiresAt = expiryAt(this.expiry() ?? 'never');
    try {
      for (const g of groups) {
        await this.api.addMember(g.id, this.obj().id, expiresAt, this.note().trim());
      }
      this.pending.set([]);
      this.query.set('');
      this.expiry.set(null);
      this.note.set('');
      this.notice.set({
        tone: 'ok',
        text: groups.length === 1 ? t('admin.object_groups.added', { name: displayName(groups[0]) }) : t('admin.object_groups.added_many', { n: groups.length }),
      });
      await this.paging.reload();
    } catch {
      this.addError.set(t('admin.object_groups.add_failed'));
      await this.paging.reload();
    } finally {
      this.busy.set(false);
    }
  }

  /** The renew dialog confirmed: the membership gets the new expiry, and the list says so. */
  protected async onRenewed({ target, expiresAt, note }: MembershipRenewal): Promise<void> {
    try {
      await this.api.addMember(target.groupId, target.userId, expiresAt, note);
      this.notice.set({ tone: 'ok', text: t('admin.object_groups.renewed', { name: target.name }) });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_membership.renew_failed') });
    }
    await this.paging.reload();
  }

  /** The remove dialog confirmed: the user leaves the group. */
  protected async onRemoved(target: MembershipTarget): Promise<void> {
    try {
      await this.api.removeMember(target.groupId, target.userId);
      this.notice.set({ tone: 'ok', text: t('admin.object_groups.removed') });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_groups.remove_failed') });
    }
    await this.paging.reload();
  }
}
