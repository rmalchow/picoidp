import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type GroupObj, type Member, type Membership, type Ref, type UserObj } from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Notices } from './notices';
import { Pager } from './pager';
import { Paging } from './paging';
import { Picker } from './picker';
import { UNVERIFIED, can, day, displayName, factorPills, fromDateInput, unverified, words } from './rules';

type Row = Member | Membership;
type Mode = 'members' | 'memberships';

interface Form {
  renew: boolean;
  /** The members (members) or the groups (memberships) being added, or the one being renewed. */
  others: Ref[];
  /** A date input's value: the membership ends with that day, local time. */
  expires: string;
  note: string;
}

const DELAY = 250;

/**
 * A group's Members or a user's Memberships on the Attributes page (design Decision 9): filter,
 * "Expiring only", numbered pages, renew and remove, and as the list's last row the add row: users (members)
 * or groups with `members` the user is not in (memberships), then expiry and note; each confirmed by a notice.
 * Renew edits a row in place: expiry and note open in a row inserted below it, one at a time, closing when
 * the row leaves the shown page (filter, "Expiring only", paging).
 */
@Component({
  selector: 'idp-relations',
  imports: [Chip, Confirm, Icon, NgTemplateOutlet, Pager, Picker],
  host: { '(keydown.escape)': 'closeAdd()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ members() ? 'Members' : 'Memberships' }}</h2>
      </div>
      <ng-template #meta let-f="f">
        <div class="form-row">
          <div class="grow"><label [for]="id + '-exp'">Expires (optional)</label><input [id]="id + '-exp'" type="date" [value]="f.expires" (input)="patch({ expires: value($event) })" /></div>
          <div class="grow2"><label [for]="id + '-note'">Note (optional)</label><input [id]="id + '-note'" [value]="f.note" (input)="patch({ note: value($event) })" /></div>
        </div>
        <div class="form-foot">
          @for (e of formErrors(); track e) { <p class="kit-field-error">{{ e }}</p> }
          <button type="button" class="ghost" (click)="cancel()">Cancel</button>
          <button type="button" class="primary" [disabled]="busy() || !f.others.length" (click)="save()">
            <idp-icon name="check" /> {{ f.renew ? 'Renew' : f.others.length > 1 ? 'Add ' + f.others.length : 'Add' }}
          </button>
        </div>
      </ng-template>
      <div class="toolbar">
        <div class="search-field">
          <idp-icon name="search" />
          <input type="search" autocomplete="off" [attr.aria-label]="members() ? 'Filter members' : 'Filter groups'" [placeholder]="members() ? 'Filter members…' : 'Filter groups…'" [value]="q()" (input)="type($event)" />
        </div>
        <button type="button" class="toggle-chip" [attr.aria-pressed]="expiring()" (click)="expiring.set(!expiring()); reload()"><idp-icon name="clock" /> Expiring only</button>
        <idp-pager [paging]="paging" />
      </div>
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (r of paging.items(); track other(r).id) {
          <li class="row">
            <idp-chip [obj]="other(r)">
              @for (p of factorPills(other(r)); track p) { <span class="pill">{{ p }}</span> }
              @if (unverified(other(r))) { <span class="pill warn" [title]="unverifiedPill.why">{{ unverifiedPill.text }}</span> }
            </idp-chip>
            <span class="row-meta entry">
              @if (r.expires_at) { <span class="pill warn"><idp-icon name="clock" /> until {{ day(r.expires_at) }}</span> }
              @if (r.note) { <span class="note">{{ r.note }}</span> }
            </span>
            @if (mayChange(r)) {
              <span class="row-actions">
                <button type="button" class="icon-btn" [disabled]="busy()" title="Renew" [attr.aria-label]="'Renew ' + label(r)" [attr.aria-expanded]="renewing() === other(r).id" [attr.data-renew]="other(r).id" (click)="open(r)"><idp-icon name="refresh" /></button>
                <idp-confirm [iconOnly]="true" icon="x" label="Remove" confirmLabel="Remove" [busy]="busy()" [question]="question(r)" (confirmed)="remove(r)" />
              </span>
            }
          </li>
          @if (renewing() === other(r).id) {
            <li class="renew-edit" (keydown.escape)="cancel()">
              <div class="inline-form" role="group" [attr.aria-label]="'Renew ' + label(r)">
                @if (rowError()?.id === other(r).id) { <p class="kit-field-error">{{ rowError()!.message }}</p> }
                <ng-container *ngTemplateOutlet="meta; context: { f: form() }" />
              </div>
            </li>
          } @else if (rowError()?.id === other(r).id) { <li class="row-error kit-field-error">{{ rowError()!.message }}</li> }
        }
      </ul>
      @if (!paging.items().length && !paging.loading() && !paging.error()) {
        <div class="empty small">
          <p>
            @if (filtered()) { Nothing matches. }
            @else if (members()) { No members yet. }
            @else { {{ name() }} is not a member of any group. }
          </p>
        </div>
      }
      @if (mayAdd()) {
        <div class="add-row">
          @if (form(); as f) {
            @if (!f.renew) {
              <ul class="chosen">
                @for (o of f.others; track o.id) {
                  <li><idp-chip [obj]="o" [link]="false" [showPath]="false" /><button type="button" class="icon-btn" [attr.aria-label]="'Leave out ' + label2(o)" title="Leave out" (click)="unchoose(o)"><idp-icon name="x" /></button></li>
                }
              </ul>
            }
          }
          @if (members()) {
            <idp-picker label="Add members" placeholder="Add…" [kinds]="['user']" [exclude]="excluded()" [multi]="true" (picked)="choose($event)" />
          } @else {
            <idp-picker label="Add to groups" placeholder="Add…" [kinds]="['group']" need="members" [exclude]="excluded()" [multi]="true"
              emptyText="No other group you may add members to." (picked)="choose($event)" />
          }
          @if (form(); as f) {
            @if (!f.renew) { <ng-container *ngTemplateOutlet="meta; context: { f }" /> }
          }
        </div>
      }
      @if (paging.items().length) {
        <div class="list-foot">
          <span>{{ countText() }}</span>
        </div>
      }
    </section>
  `,
  styles: `
    .picked { align-items: center; }
    .grow { flex: 1 1 10rem; } .grow2 { flex: 2 1 12rem; }
    .toolbar { border-top: 0; padding-top: 0; }
    .chosen { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-1); }
    .chosen li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); padding: 0 0 0 var(--space-2); border-radius: var(--radius-m); background: var(--color-surface-sunken); }
    .row-meta { flex: 0 1 18rem; }
    /* The entry's own data: the expiry, then the note on its own line. */
    .entry { flex-direction: column; align-items: flex-end; }
    /* A long note wraps as a left-aligned block within the column, not ragged on the left. */
    .entry .note { max-width: 100%; text-align: left; overflow-wrap: anywhere; }
    @media (max-width: 48rem) { .entry { align-items: flex-start; } }
    .row:has(+ .renew-edit) .row-actions { opacity: 1; }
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
  protected readonly busy = signal(false);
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
  /** Memberships: every group the user is in, for the "Add to group" picker to leave out. */
  protected readonly currentGroups = signal<string[]>([]);
  protected readonly members = computed(() => this.mode() === 'members');
  protected readonly name = computed(() => displayName(this.obj()));
  protected readonly mayAdd = computed(() => (this.members() ? can(this.obj(), 'members') : this.managesGroups()));
  protected readonly filtered = computed(() => !!this.q().trim() || this.expiring());
  protected readonly loadedIds = computed(() => this.paging.items().map((r) => this.other(r).id));
  /** Not offered by the picker: present relations and those already chosen. */
  protected readonly excluded = computed(() => [
    ...(this.members() ? this.loadedIds() : this.currentGroups()),
    ...(this.form()?.others.map((o) => o.id) ?? []),
  ]);
  protected readonly countText = computed(() => {
    const n = this.paging.total() ?? 0;
    const what = this.members() ? (n === 1 ? 'member' : 'members') : n === 1 ? 'group' : 'groups';
    return `${n} ${what}${this.filtered() ? ' match' : ''}`;
  });
  protected readonly day = day;
  protected readonly factorPills = factorPills;
  protected readonly unverified = unverified;
  protected readonly unverifiedPill = UNVERIFIED;
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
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
          this.api.search('', { kind: 'group', permission: 'members', limit: 0 }).then(
            (p) => {
              if (this.obj().id !== id || !p.total) return;
              this.managesGroups.set(true);
              void this.loadCurrentGroups();
            },
            () => undefined,
          );
        }
      });
    });
  }

  protected other(r: Row): Ref {
    return 'member' in r ? r.member : r.group;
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
    return `Remove ${user} from group ${group}?`;
  }

  protected reload(): void {
    const id = this.obj().id;
    const q = this.q().trim();
    const expiring = this.expiring();
    void this.paging.load((after, limit) =>
      this.members() ? this.api.members(id, { q, expiring, after, limit }) : this.api.memberships(id, { q, expiring, after, limit }),
    );
  }

  protected type(e: Event): void {
    this.q.set(this.value(e));
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.reload(), DELAY);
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
    this.form.set({ renew: true, others: [this.other(r)], expires: day(r.expires_at), note: r.note });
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
    (btn ?? this.host.querySelector<HTMLElement>('.toolbar input[type="search"]'))?.focus();
  }

  /** All of the user's groups (a user is in few), so the picker offers only groups the user is not in. */
  private async loadCurrentGroups(): Promise<void> {
    const ids: string[] = [];
    let after: string | undefined;
    try {
      do {
        const p = await this.api.memberships(this.obj().id, { after, limit: 200 });
        ids.push(...p.items.map((m) => m.group.id));
        after = p.next ?? undefined;
      } while (after);
      this.currentGroups.set(ids);
    } catch {
      this.currentGroups.set(this.loadedIds());
    }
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
        f.renew
          ? `Renewed ${this.members() ? names + ' in ' + this.name() : this.name() + ' in ' + names}.`
          : this.members()
            ? `Added ${names} to ${this.name()}.`
            : `Added ${this.name()} to ${names}.`,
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
      if (!this.members()) this.currentGroups.update((ids) => [...ids, ...done.map((o) => o.id)]);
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
    this.notices.clear();
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.api.removeMember(group.id, member.id);
      this.notices.say(`Removed ${displayName(member)} from ${displayName(group)}.`);
      if (this.renewing() === this.other(r).id) this.form.set(null);
      void this.paging.reload();
    } catch (err) {
      this.rowError.set({ id: this.other(r).id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }
}

