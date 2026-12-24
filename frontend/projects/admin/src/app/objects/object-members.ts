import { autoClearNotice, noticeTone } from '../notices';
import { ChangeDetectionStrategy, Component, HostListener, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Combobox, DataCell, DataList, KitValueTemplate, MultiValue, Icon, type KitColumn, Notice, Pager, Paging, type Fetch } from '@pico/pico-uikit';
import { AdminApi, type GroupObj, type ListObj, type Membership } from './admin-api';
import { type ChipObj, ObjectChip } from './object-chip';
import { type MembershipRenewal, type MembershipTarget, MembershipDialogs } from './object-membership';
import { ADD_EXPIRY_VARIANT, ExpiryChoice, type ExpiryPreset, expiryAt } from './expiry-presets';
import { can, day, displayName } from './rules';
import { t } from '../i18n/messages';

/** A row of the members list: the membership and its user, by name when the caller can read it. */
interface MemberRow {
  id: string;
  userId: string;
  /** The user as the chip shows it: the listed object, or only its id and kind when the caller cannot read it. */
  obj: ChipObj;
  name: string;
  expires_at: string | null;
  note: string;
  membership: Membership;
}

/**
 * The members of a group: the paged list (cursor paging, the pager in the title bar) and, with members, the form that
 * adds a user. Each row's menu renews or removes, both asking in a dialog.
 */
@Component({
  selector: 'idp-object-members',
  imports: [ExpiryChoice, Combobox, KitValueTemplate, MultiValue, DataCell, DataList, Icon, MembershipDialogs, Notice, ObjectChip, Pager],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <div class="kit-bar-start"><h2>{{ t('admin.rel.members') }}</h2></div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      <div class="kit-card-body">
        @if (notice(); as n) { <div class="kit-card-pad"><kit-notice [tone]="n.tone">{{ n.text }}</kit-notice></div> }
        @if (paging.error()) { <div class="kit-card-pad"><kit-notice tone="bad">{{ t('admin.object_members.load_failed') }}</kit-notice></div> }
        @if (addError(); as e) { <div class="kit-card-pad"><kit-notice tone="bad">{{ e }}</kit-notice></div> }
        <kit-data-list [columns]="columns()" [label]="t('admin.rel.members')">
          @for (m of paging.items(); track m.id) {
            <div class="kit-row kit-data-row" role="row">
              <kit-data-cell [column]="cols().member">
                <idp-object-chip [obj]="m.obj" />
                @if (m.note) { <span class="kit-chip-path">{{ m.note }}</span> }
              </kit-data-cell>
              <kit-data-cell [column]="cols().expires">{{ m.expires_at ? day(m.expires_at) : t('admin.object_members.never') }}</kit-data-cell>
              <kit-data-cell [column]="cols().remove">
                @if (canMembers()) {
                  <span class="kit-row-actions">
                    <span class="idp-row-menu">
                      <button type="button" class="kit-btn icon" aria-haspopup="menu" [attr.aria-expanded]="menuOf() === m.id"
                        [attr.aria-label]="t('admin.object_members.actions_of', { name: memberName(m) })" (click)="toggleMenu(m.id)"><kit-icon name="more" /></button>
                      @if (menuOf() === m.id) {
                        <div class="kit-menu" role="menu">
                          <button type="button" role="menuitem" [disabled]="!m.expires_at"
                            [attr.title]="m.expires_at ? null : t('admin.object_members.renew_never')"
                            (click)="openRenew(m)"><kit-icon name="rotate-cw" /> {{ t('admin.rel.renew') }}</button>
                          <button type="button" role="menuitem" (click)="openRemove(m)"><kit-icon name="x" /> {{ t('admin.common.remove') }}</button>
                        </div>
                      }
                    </span>
                  </span>
                }
              </kit-data-cell>
            </div>
          } @empty {
            @if (!paging.loading() && !paging.error()) {
              <div class="kit-empty sm"><p>{{ t('admin.rel.no_members') }}</p></div>
            }
          }
          @if (canMembers()) {
            <div class="kit-row kit-data-row add-row" role="row">
              <div class="idp-add-span">
                <span class="kit-label idp-add-title">{{ t('admin.object_members.add_headline') }}</span>
                <kit-multi #picks variant="tags" addControl="none" [(values)]="pending" [textOf]="userText"
                                  [addLabel]="t('admin.object_members.member')" [removeLabel]="unpickLabel" [duplicateText]="duplicateLabel" (added)="addError.set(null)">
                <ng-template kitValue let-g><idp-object-chip [obj]="g" size="compact" /></ng-template>
                <kit-combobox inputId="member-pick" [label]="t('admin.object_members.member')" [placeholder]="t('admin.object_members.pick_placeholder')"
                                  [listLabel]="t('admin.client.users')" [noMatch]="t('admin.object_members.pick_none')" [clearLabel]="t('admin.object_members.pick_clear')"
                                  [lookUp]="lookUpUsers" [textOf]="userText" [minLength]="0" [(query)]="query" (picked)="picks.add($event)" (cleared)="query.set('')" />
                </kit-multi>
              </div>
            </div>
            @if (pending().length) {
              <div class="kit-row kit-data-row add-row" role="row">
                <div class="idp-add-span">
                  <div class="idp-add-fields">
                    <textarea class="idp-note" rows="2" maxlength="200" [attr.aria-label]="t('admin.object_members.note')" [placeholder]="t('admin.rel.note_optional')"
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
                }
</kit-data-list>
      </div>
    </section>

    <idp-membership-dialogs #dialogs [removeQuestion]="t('admin.object_members.remove_question')" (renewed)="onRenewed($event)" (removed)="onRemoved($event)" />
  `,
  styles: `
  `,
})
export class ObjectMembers {
  protected readonly t = t;
  protected readonly day = day;
  protected readonly expiryVariant = ADD_EXPIRY_VARIANT;
  protected readonly cols = computed(() => ({
    member: { key: 'member', label: t('admin.object_members.member'), width: 'minmax(0, 1fr)' } satisfies KitColumn,
    expires: { key: 'expires', label: t('admin.field.expires'), width: 'minmax(0, 1fr)' } satisfies KitColumn,
    remove: { key: 'remove', label: '', width: 'minmax(6rem, auto)', align: 'end' } satisfies KitColumn,
  }));
  protected readonly columns = computed<KitColumn[]>(() => [this.cols().member, this.cols().expires, this.cols().remove]);
  private readonly api = inject(AdminApi);

  /** The group shown, from its page. */
  readonly obj = input.required<GroupObj>();

  protected readonly dialogs = viewChild.required(MembershipDialogs);
  protected readonly canMembers = computed(() => can(this.obj(), 'members'));
  protected readonly paging = new Paging<MemberRow>();
  protected readonly notice = signal<{ tone: 'ok' | 'bad'; text: string } | null>(null);
  private readonly autoClear = autoClearNotice(this.notice, noticeTone);
  protected readonly query = signal('');
  /** The users picked for the add row, not yet added. */
  protected readonly pending = signal<ListObj[]>([]);
  protected readonly busy = signal(false);
  protected readonly addError = signal<string | null>(null);
  /** The expiry preset of the member about to be added: Never unless another is chosen. */
  protected readonly expiry = signal<ExpiryPreset | null>(null);
  protected readonly note = signal('');
  /** The row whose action menu is open. */
  protected readonly menuOf = signal<string | null>(null);

  protected memberName(m: MemberRow): string {
    return m.name || m.userId.slice(0, 8);
  }

  protected toggleMenu(id: string): void {
    this.menuOf.set(this.menuOf() === id ? null : id);
  }

  /** A click outside a row's menu closes it. */
  @HostListener('document:click', ['$event'])
  protected closeMenu(e: Event): void {
    if (!(e.target as Element).closest?.('.idp-row-menu')) this.menuOf.set(null);
  }

  protected openRenew(m: MemberRow): void {
    this.menuOf.set(null);
    this.dialogs().openRenew(this.targetOf(m));
  }

  protected openRemove(m: MemberRow): void {
    this.menuOf.set(null);
    this.dialogs().openRemove(this.targetOf(m));
  }

  /** The membership a row's dialogs act on: this group, and the row's user in it. */
  private targetOf(m: MemberRow): MembershipTarget {
    return { groupId: this.obj().id, userId: m.userId, name: this.memberName(m), note: m.note };
  }

  protected readonly lookUpUsers = (q: string) => this.api.search(q, { kinds: ['user'], limit: 5 }).then((p) => p.items);
  protected readonly userText = (o: ListObj): string => displayName(o);

  /** One page of members, with each user's name where the caller can read it. */
  private readonly fetchPage: Fetch<MemberRow> = async (cursor, limit) => {
    const page = await this.api.members(this.obj().id, { after: cursor, limit });
    const ids = page.items.map((m: Membership) => m.member_user_id);
    const names = new Map<string, ListObj>();
    if (ids.length) {
      for (const o of (await this.api.search('', { ids, inactive: true, limit: ids.length })).items) names.set(o.id, o);
    }
    return {
      items: page.items.map((m: Membership) => ({
        id: m.id,
        userId: m.member_user_id,
        obj: names.get(m.member_user_id) ?? { id: m.member_user_id, kind: 'user' },
        name: names.get(m.member_user_id) ? displayName(names.get(m.member_user_id)!) : '',
        expires_at: m.expires_at,
        note: m.note ?? '',
        membership: m,
      })),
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

  /** A pick joins the list; the search box is cleared for the next one. */
  /** The name a picked value's X gives its button. */
  protected readonly unpickLabel = (text: string): string => t('admin.object_members.unpick', { name: text });

  /** A value picked twice: the line the field shows. */
  protected readonly duplicateLabel = (text: string): string => t('admin.common.already_listed', { name: text });

  protected cancelAdd(): void {
    this.pending.set([]);
    this.query.set('');
    this.expiry.set(null);
    this.note.set('');
    this.addError.set(null);
  }

  /** Adds every picked user with the same expiry and note. */
  protected async add(): Promise<void> {
    const users = this.pending();
    if (!users.length || this.busy()) return;
    this.busy.set(true);
    this.addError.set(null);
    const expiresAt = expiryAt(this.expiry() ?? 'never');
    try {
      for (const u of users) {
        await this.api.addMember(this.obj().id, u.id, expiresAt, this.note().trim());
      }
      this.pending.set([]);
      this.query.set('');
      this.expiry.set(null);
      this.note.set('');
      this.notice.set({
        tone: 'ok',
        text:
          users.length === 1
            ? t('admin.object_members.added', { name: displayName(users[0]) })
            : t('admin.object_members.added_many', { n: users.length }),
      });
      await this.paging.reload();
    } catch {
      this.addError.set(t('admin.object_members.add_failed'));
      await this.paging.reload();
    } finally {
      this.busy.set(false);
    }
  }

  /** The renew dialog confirmed: the member gets the new expiry, and the list says so. */
  protected async onRenewed({ target, expiresAt, note }: MembershipRenewal): Promise<void> {
    try {
      await this.api.addMember(target.groupId, target.userId, expiresAt, note);
      this.notice.set({ tone: 'ok', text: t('admin.object_members.renewed', { name: target.name }) });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_membership.renew_failed') });
    }
    await this.paging.reload();
  }

  /** The remove dialog confirmed: the member leaves the group. */
  protected async onRemoved(target: MembershipTarget): Promise<void> {
    try {
      await this.api.removeMember(target.groupId, target.userId);
      this.notice.set({ tone: 'ok', text: t('admin.object_members.removed') });
    } catch {
      this.notice.set({ tone: 'bad', text: t('admin.object_members.remove_failed') });
    }
    await this.paging.reload();
  }
}
