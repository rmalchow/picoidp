import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Icon, Pager, Paging, Toggle, apiError, debounced } from '@idp/shared';
import { AdminApi, type GroupObj, type Membership, type Ref, type Resolved, type UserObj, resolved } from './admin-api';
import { Chip } from './chip';
import { Confirm } from '@idp/shared';
import { Action, Notices } from './notices';
import { T, t } from './i18n';
import { Picker } from './picker';
import { UNVERIFIED, can, day, displayName, factorPills, fromDateInput, unverified, words } from './rules';

/** A membership row with its other side: the member (members) or the group (memberships), resolved when readable. */
type Row = Resolved<Membership>;
type Mode = 'members' | 'memberships';

interface Form {
  renew: boolean;
  /** The members (members) or the groups (memberships) being added, or the one being renewed. */
  others: Ref[];
  /** A date input's value: the membership ends with that day, local time. */
  expires: string;
  note: string;
}


/**
 * A group's Members or a user's Memberships on the Attributes page (design Decision 9): membership rows,
 * newest first, each page's other sides resolved with one search (object-query Decision 17; one the caller
 * cannot read is shown by kind alone, offering only Remove); filter, "Expiring only", numbered pages, renew and remove, and as the list's last row the add row: users (members)
 * or groups with `members` the user is not in (memberships), then expiry and note; each confirmed by a notice.
 * Renew edits a row in place: expiry and note open in a row inserted below it, one at a time, closing when
 * the row leaves the shown page (filter, "Expiring only", paging).
 */
@Component({
  selector: 'idp-relations',
  imports: [Chip, Confirm, Icon, NgTemplateOutlet, Pager, Picker, T, Toggle],
  host: { '(keydown.escape)': 'closeAdd()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card" [attr.aria-busy]="paging.loading() || null">
      <div class="kit-card-head">
        <h2>{{ (members() ? 'admin.rel.members' : 'admin.rel.memberships') | t }}</h2>
      </div><div class="kit-card-body">
      <ng-template #meta let-f="f">
        <div class="kit-form-row">
          <div class="grow"><label [for]="id + '-exp'">{{ 'admin.rel.expires_optional' | t }}</label><input [id]="id + '-exp'" type="date" [value]="f.expires" (input)="patch({ expires: value($event) })" /></div>
          <div class="grow2"><label [for]="id + '-note'">{{ 'admin.rel.note_optional' | t }}</label><input [id]="id + '-note'" [value]="f.note" (input)="patch({ note: value($event) })" /></div>
        </div>
        <div class="kit-form-foot">
          @for (e of formErrors(); track e) { <p class="kit-field-error">{{ e }}</p> }
          <button type="button" class="kit-btn ghost" (click)="cancel()">{{ 'admin.common.cancel' | t }}</button>
          <button type="button" class="kit-btn primary" [disabled]="busy() || !f.others.length" (click)="save()">
            <kit-icon name="check" /> {{ f.renew ? ('admin.rel.renew' | t) : f.others.length > 1 ? ('admin.rel.add_n' | t: { n: f.others.length }) : ('admin.common.add' | t) }}
          </button>
        </div>
      </ng-template>
      <div class="kit-toolbar">
        <div class="kit-bar-start">
        <div class="kit-search kit-search-field">
          <kit-icon name="search" />
          <input type="search" maxlength="100" autocomplete="off" [attr.aria-label]="(members() ? 'admin.rel.filter_members' : 'admin.rel.filter_groups') | t" [placeholder]="(members() ? 'admin.rel.filter_members_ph' : 'admin.rel.filter_groups_ph') | t" [value]="q()" (input)="type($event)" />
        </div>
        <kit-toggle [checked]="expiring()" (changed)="expiring.set($event); reload()">{{ 'admin.rel.expiring_only' | t }}</kit-toggle>
        </div>
        <div class="kit-bar-end"><kit-pager [paging]="paging" /></div>
      </div>
      @if (paging.error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ e }}</p> }
      <ul class="kit-rows">
        @for (r of paging.items(); track other(r).id) {
          <li class="kit-row">
            <idp-chip [obj]="other(r)">
              @for (p of factorPills(other(r)); track p) { <span class="kit-pill">{{ p }}</span> }
              @if (unverified(other(r))) { <span class="kit-pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            </idp-chip>
            <span class="kit-row-meta entry">
              @if (r.row.expires_at) { <span class="kit-pill warn"><kit-icon name="clock" /> {{ 'admin.rel.until' | t: { date: day(r.row.expires_at) } }}</span> }
              @if (r.row.note) { <span class="kit-note">{{ r.row.note }}</span> }
            </span>
            @if (mayChange(r)) {
              <span class="kit-row-actions">
                @if (can(other(r), 'read')) {
                  <button type="button" class="kit-btn icon" [disabled]="busy()" [title]="'admin.rel.renew' | t" [attr.aria-label]="'admin.rel.renew_of' | t: { name: label(r) }" [attr.aria-expanded]="renewing() === other(r).id" [attr.data-renew]="other(r).id" (click)="open(r)"><kit-icon name="refresh" /></button>
                }
                <kit-confirm [cancelLabel]="'admin.common.cancel' | t" [iconOnly]="true" icon="x" [label]="'admin.common.remove' | t" [confirmLabel]="'admin.common.remove' | t" [busy]="busy()" [question]="question(r)" (confirmed)="remove(r)" />
              </span>
            }
          </li>
          @if (renewing() === other(r).id) {
            <li class="renew-edit" (keydown.escape)="cancel()">
              <div class="kit-inline-form" role="group" [attr.aria-label]="'admin.rel.renew_of' | t: { name: label(r) }">
                @if (rowError()?.id === other(r).id) { <p class="kit-field-error">{{ rowError()!.message }}</p> }
                <ng-container *ngTemplateOutlet="meta; context: { f: form() }" />
              </div>
            </li>
          } @else if (rowError()?.id === other(r).id) { <li class="kit-row-error kit-field-error">{{ rowError()!.message }}</li> }
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="kit-empty small">
          <p>
            @if (filtered()) { {{ 'admin.rel.nothing_matches' | t }} }
            @else if (members()) { {{ 'admin.rel.no_members' | t }} }
            @else { {{ 'admin.rel.no_groups' | t: { name: name() } }} }
          </p>
        </div>
      }
      @if (mayAdd()) {
        <div class="kit-add-row">
          @if (form(); as f) {
            @if (!f.renew) {
              <ul class="chosen">
                @for (o of f.others; track o.id) {
                  <li><idp-chip [obj]="o" [link]="false" [showPath]="false" /><button type="button" class="kit-btn icon" [attr.aria-label]="'admin.rel.leave_out_of' | t: { name: label2(o) }" [title]="'admin.rel.leave_out' | t" (click)="unchoose(o)"><kit-icon name="x" /></button></li>
                }
              </ul>
            }
          }
          @if (members()) {
            <idp-picker [label]="'admin.rel.add_members' | t" [placeholder]="'admin.rel.add_placeholder' | t" [kinds]="['user']" [exclude]="excluded()" [listedIn]="{ member_of: obj().id }" [multi]="true" (picked)="choose($event)" />
          } @else {
            <idp-picker [label]="'admin.rel.add_to_groups' | t" [placeholder]="'admin.rel.add_placeholder' | t" [kinds]="['group']" need="members" [exclude]="excluded()" [listedIn]="{ member: obj().id }" [multi]="true"
              [emptyText]="'admin.rel.no_other_group' | t" (picked)="choose($event)" />
          }
          @if (form(); as f) {
            @if (!f.renew) { <ng-container *ngTemplateOutlet="meta; context: { f }" /> }
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="kit-list-foot">
          <span>{{ countText() }}</span>
        </div>
      }
    </div></section>
  `,
  styles: `
    .picked { align-items: center; }
    .grow { flex: 1 1 10rem; } .grow2 { flex: 2 1 12rem; }
    .kit-toolbar { border-top: 0; padding-top: 0; }
    .chosen { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-1); }
    .chosen li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); padding: 0 0 0 var(--space-2); border-radius: var(--radius-m); background: var(--color-surface-sunken); }
    .kit-row-meta { flex: 0 1 18rem; }
    /* The entry's own data: the expiry, then the note on its own line. */
    .entry { flex-direction: column; align-items: flex-end; }
    /* A long note wraps as a left-aligned block within the column, not ragged on the left. */
    .entry .kit-note { max-width: 100%; text-align: left; overflow-wrap: anywhere; }
    @media (max-width: 48rem) { .entry { align-items: flex-start; } }
    .kit-row:has(+ .renew-edit) .kit-row-actions { opacity: 1; }
    .renew-edit > .inline-form { margin-top: var(--space-1); }
    .renew-edit > .inline-form > .kit-field-error { margin: 0; }
  `,
})
export class Relations {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  readonly mode = input.required<Mode>();
  readonly obj = input.required<GroupObj | UserObj>();
  protected readonly id = `rel-${++Relations.seq}`;
  protected readonly paging = new Paging<Row>();
  protected readonly q = signal('');
  protected readonly expiring = signal(false);
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  protected readonly form = signal<Form | null>(null);
  protected readonly formErrors = signal<string[]>([]);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  /** The id of the row being renewed, whose edit row is open below it. */
  protected readonly renewing = computed(() => {
    const f = this.form();
    return f?.renew ? f.others[0].id : null;
  });
  /** Memberships: the caller holds `members` on some group. */
  private readonly managesGroups = signal(false);
  protected readonly members = computed(() => this.mode() === 'members');
  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly mayAdd = computed(() => (this.members() ? can(this.obj(), 'members') : this.managesGroups()));
  protected readonly filtered = computed(() => !!this.q().trim() || this.expiring());
  protected readonly loadedIds = computed(() => this.paging.items().map((r) => this.other(r).id));
  /** Not offered by the picker besides what `listedIn` lists: the shown relations and those already chosen. */
  protected readonly excluded = computed(() => [...this.loadedIds(), ...(this.form()?.others.map((o) => o.id) ?? [])]);
  protected readonly countText = computed(() => {
    const n = this.paging.total() ?? 0;
    const key = this.members()
      ? this.filtered() ? 'admin.rel.count_members_match' : 'admin.rel.count_members'
      : this.filtered() ? 'admin.rel.count_groups_match' : 'admin.rel.count_groups';
    return t(key, { n });
  });
  protected readonly day = day;
  protected readonly can = can;
  protected readonly factorPills = factorPills;
  protected readonly unverified = unverified;
  protected readonly unverifiedPill = UNVERIFIED;
  private readonly debounce = debounced(() => this.reload());

  constructor() {
    // An edit row whose row left the shown page closes rather than lingering unseen.
    effect(() => {
      const id = this.renewing();
      if (id && !this.loadedIds().includes(id)) this.form.set(null);
    });
    effect(() => {
      const id = this.obj().id;
      const mode = this.mode();
      untracked(() => {
        this.form.set(null);
        this.rowError.set(null);
        this.q.set('');
        this.expiring.set(false);
        this.managesGroups.set(false);
        this.reload();
        if (mode === 'memberships') {
          this.api.search('', { kinds: ['group'], permission: 'members', limit: 0 }).then(
            (p) => {
              if (this.obj().id === id) this.managesGroups.set(!!p.total);
            },
            () => undefined,
          );
        }
      });
    });
  }

  protected other(r: Row): Ref {
    return r.other;
  }

  protected label(r: Row): string {
    return displayName(this.other(r));
  }

  protected label2(o: Ref): string {
    return displayName(o);
  }

  /** A pick in the add row: the rest of the form appears with the first one. */
  protected choose(o: Ref): void {
    const f = this.form();
    if (!f || f.renew) {
      this.notices.clear();
      this.formErrors.set([]);
      this.rowError.set(null);
      this.form.set({ renew: false, others: [o], expires: '', note: '' });
    } else {
      this.patch({ others: [...f.others, o] });
    }
  }

  protected unchoose(o: Ref): void {
    const others = (this.form()?.others ?? []).filter((x) => x.id !== o.id);
    if (others.length) this.patch({ others });
    else this.form.set(null);
  }

  protected closeAdd(): void {
    if (this.form()?.renew === false) this.form.set(null);
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }

  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  /** Members: `members` on the group; memberships: `members` on that row's group. */
  protected mayChange(r: Row): boolean {
    return this.members() ? can(this.obj(), 'members') : can(this.other(r), 'members');
  }

  protected question(r: Row): string {
    const [user, group] = this.members() ? [this.label(r), this.name()] : [this.name(), this.label(r)];
    return t('admin.rel.remove_q', { user, group });
  }

  protected reload(): void {
    const id = this.obj().id;
    const q = this.q().trim();
    const expiring = this.expiring();
    const members = this.members();
    void this.paging.load(async (after, limit) => {
      const page = await (members ? this.api.members(id, { q, expiring, after, limit }) : this.api.memberships(id, { q, expiring, after, limit }));
      return resolved(this.api, page, (m) => (members ? { id: m.member_user_id, kind: 'user' } : { id: m.group_id, kind: 'group' }));
    });
  }

  protected type(e: Event): void {
    this.q.set(this.value(e));
    this.debounce.call();
  }

  protected patch(p: Partial<Form>): void {
    this.form.update((f) => (f ? { ...f, ...p } : f));
  }

  /** Renews r: its edit row opens below it, closing any other form, and takes the focus; again, closes it. */
  protected open(r: Row): void {
    if (this.renewing() === this.other(r).id) {
      this.cancel();
      return;
    }
    this.notices.clear();
    this.formErrors.set([]);
    this.rowError.set(null);
    this.form.set({ renew: true, others: [this.other(r)], expires: day(r.row.expires_at), note: r.row.note ?? '' });
    afterNextRender(() => this.host.querySelector<HTMLElement>(`#${this.id}-exp`)?.focus(), { injector: this.injector });
  }

  /** Cancel or Escape: closes the form; a renew gives the focus back to its row's Renew button. */
  protected cancel(): void {
    const id = this.renewing();
    this.form.set(null);
    if (id) this.refocus(id);
  }

  /**
   * After the next render, focuses the Renew button of row id, or the filter field when that row is gone,
   * so the focus never falls back to the page.
   */
  private refocus(id: string): void {
    afterNextRender(() => this.focusBack(id), { injector: this.injector });
  }

  private focusBack(id: string): void {
    const btn = this.host.querySelector<HTMLElement>(`button[data-renew="${id}"]`);
    (btn ?? this.host.querySelector<HTMLElement>('.kit-toolbar input[type="search"]'))?.focus();
  }

  /** The group and the member of a form or row, by mode. */
  private pair(other: Ref): { group: Ref; member: Ref } {
    return this.members() ? { group: this.obj(), member: other } : { group: other, member: this.obj() };
  }

  protected async save(): Promise<void> {
    const f = this.form();
    if (!f?.others.length) return;
    this.notices.clear();
    this.busy.set(true);
    this.formErrors.set([]);
    const done: Ref[] = [];
    const failed: string[] = [];
    for (const o of f.others) {
      const { group, member } = this.pair(o);
      try {
        await this.api.addMember(group.id, member.id, fromDateInput(f.expires), f.note);
        done.push(o);
      } catch (err) {
        failed.push(`${displayName(o)}: ${apiError(err).message}`);
      }
    }
    this.busy.set(false);
    if (done.length) {
      const names = words(done.map((o) => displayName(o)));
      this.notices.say(
        t(f.renew ? 'admin.rel.renewed' : 'admin.rel.added', this.members() ? { member: names, group: this.name() } : { member: this.name(), group: names }),
      );
      const reloaded = this.paging.reload();
      // A renewed row may leave the page (Expiring only): the focus then goes to the filter field.
      if (f.renew && !failed.length) {
        const id = f.others[0].id;
        void reloaded.then(() =>
          afterNextRender(
            () => {
              const a = document.activeElement;
              if (!this.form() && (!a || a === document.body)) this.focusBack(id);
            },
            { injector: this.injector },
          ),
        );
      }
    }
    if (failed.length) {
      this.formErrors.set(failed);
      this.patch({ others: f.others.filter((o) => !done.includes(o)) });
    } else if (f.renew) {
      this.cancel();
    } else {
      this.form.set(null);
    }
  }

  protected async remove(r: Row): Promise<void> {
    const { group, member } = this.pair(this.other(r));
    this.rowError.set(null);
    await this.action.run(async () => {
      await this.api.removeMember(group.id, member.id);
      this.notices.say(t('admin.rel.removed', { member: displayName(member), group: displayName(group) }));
      if (this.renewing() === this.other(r).id) this.form.set(null);
      void this.paging.reload();
    }, (message) => this.rowError.set({ id: this.other(r).id, message }));
  }
}

