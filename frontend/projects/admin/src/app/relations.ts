import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type GroupObj, type Member, type Membership, type Ref, type UserObj } from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Notices } from './notices';
import { Paging } from './paging';
import { Picker } from './picker';
import { can, day, displayName, fromDateInput, words } from './rules';

type Row = Member | Membership;
type Mode = 'members' | 'memberships';

interface Form {
  renew: boolean;
  /** The members (members) or the groups (memberships) being added, or the one being renewed. */
  others: Ref[];
  /** A date input's value: the membership ends with that day (UTC). */
  expires: string;
  note: string;
}

const DELAY = 250;

/**
 * A group's Members or a user's Memberships on the Attributes page (design Decision 9): filter,
 * "Expiring only", paging, add (users only) or "Add to group" (groups with `members` the user is not
 * in), renew and remove, each confirmed by a notice.
 */
@Component({
  selector: 'idp-relations',
  imports: [Chip, Confirm, Icon, NgTemplateOutlet, Picker],
  host: { '(document:pointerdown)': 'outside($event)', '(keydown.escape)': 'closeAdd()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ members() ? 'Members' : 'Memberships' }}</h2>
        @if (mayAdd()) {
          <span class="pop">
            <button type="button" aria-haspopup="dialog" [attr.aria-expanded]="form()?.renew === false" (click)="form()?.renew === false ? form.set(null) : open(null)">
              <idp-icon name="plus" /> {{ members() ? 'Add members' : 'Add to groups' }}
            </button>
            @if (form(); as f) {
              @if (!f.renew) {
                <div class="pop-menu add-pop" role="dialog" [attr.aria-label]="members() ? 'Add members' : 'Add to groups'">
                  @if (members()) {
                    <idp-picker label="Search users…" [kinds]="['user']" [exclude]="excluded()" [autofocus]="true" [multi]="true" (picked)="choose($event)" />
                  } @else {
                    <idp-picker label="Search groups you manage…" [kinds]="['group']" need="members" [exclude]="excluded()" [autofocus]="true" [multi]="true"
                      emptyText="No other group you may add members to." (picked)="choose($event)" />
                  }
                  @if (f.others.length) {
                    <ul class="chosen">
                      @for (o of f.others; track o.id) {
                        <li><idp-chip [obj]="o" [link]="false" [showPath]="false" /><button type="button" class="icon-btn" [attr.aria-label]="'Leave out ' + label2(o)" title="Leave out" (click)="unchoose(o)"><idp-icon name="x" /></button></li>
                      }
                    </ul>
                  }
                  <ng-container *ngTemplateOutlet="meta; context: { f }" />
                </div>
              }
            }
          </span>
        }
      </div>
      @if (form(); as f) {
        @if (f.renew) {
          <div class="inline-form">
            <div class="form-row picked"><span class="muted">Renew</span><idp-chip [obj]="f.others[0]" [link]="false" /></div>
            <ng-container *ngTemplateOutlet="meta; context: { f }" />
          </div>
        }
      }
      <ng-template #meta let-f="f">
        <div class="form-row">
          <div class="grow"><label [for]="id + '-exp'">Expires (optional)</label><input [id]="id + '-exp'" type="date" [value]="f.expires" (input)="patch({ expires: value($event) })" /></div>
          <div class="grow2"><label [for]="id + '-note'">Note (optional)</label><input [id]="id + '-note'" [value]="f.note" (input)="patch({ note: value($event) })" /></div>
        </div>
        @for (e of formErrors(); track e) { <p class="kit-field-error">{{ e }}</p> }
        <div class="kit-form-actions">
          <button type="button" class="primary" [disabled]="busy() || !f.others.length" (click)="save()">
            <idp-icon name="check" /> {{ f.renew ? 'Renew' : f.others.length > 1 ? 'Add ' + f.others.length : 'Add' }}
          </button>
          <button type="button" class="ghost" (click)="form.set(null)">Cancel</button>
        </div>
      </ng-template>
      <div class="toolbar">
        <div class="search-field">
          <idp-icon name="search" />
          <input type="search" autocomplete="off" [attr.aria-label]="members() ? 'Filter members' : 'Filter groups'" [placeholder]="members() ? 'Filter members…' : 'Filter groups…'" [value]="q()" (input)="type($event)" />
        </div>
        <button type="button" class="toggle-chip" [attr.aria-pressed]="expiring()" (click)="expiring.set(!expiring()); reload()"><idp-icon name="clock" /> Expiring only</button>
      </div>
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (r of paging.items(); track other(r).id) {
          <li class="row">
            <idp-chip [obj]="other(r)" />
            <span class="row-meta">
              @if (r.note) { <span class="note">{{ r.note }}</span> }
              @if (r.expires_at) { <span class="pill warn"><idp-icon name="clock" /> until {{ day(r.expires_at) }}</span> }
            </span>
            @if (mayChange(r)) {
              <span class="row-actions">
                <button type="button" class="icon-btn" [disabled]="busy()" title="Renew" [attr.aria-label]="'Renew ' + label(r)" (click)="open(r)"><idp-icon name="refresh" /></button>
                <idp-confirm [iconOnly]="true" icon="x" label="Remove" confirmLabel="Remove" [busy]="busy()" [question]="question(r)" (confirmed)="remove(r)" />
              </span>
            }
          </li>
          @if (rowError()?.id === other(r).id) { <li class="row-error kit-field-error">{{ rowError()!.message }}</li> }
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
      @if (paging.items().length) {
        <div class="list-foot">
          <span>{{ countText() }}</span>
          @if (paging.next()) { <button type="button" [disabled]="paging.loading()" (click)="paging.more()">Load more</button> }
        </div>
      }
    </section>
  `,
  styles: `
    .picked { align-items: center; }
    .grow { flex: 1 1 10rem; } .grow2 { flex: 2 1 12rem; }
    .toolbar { border-top: 0; padding-top: 0; }
    .add-pop { width: 30rem; max-width: calc(100vw - 2rem); padding: var(--space-4); display: flex; flex-direction: column; gap: var(--space-3); }
    .chosen { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-1); }
    .chosen li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); padding: 0 0 0 var(--space-2); border-radius: var(--radius-m); background: var(--color-surface-sunken); }
    .row-meta { flex: 0 1 18rem; }
  `,
})
export class Relations {
  private static seq = 0;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly mode = input.required<Mode>();
  readonly obj = input.required<GroupObj | UserObj>();
  protected readonly id = `rel-${++Relations.seq}`;
  protected readonly paging = new Paging<Row>();
  protected readonly q = signal('');
  protected readonly expiring = signal(false);
  protected readonly busy = signal(false);
  protected readonly form = signal<Form | null>(null);
  protected readonly formErrors = signal<string[]>([]);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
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
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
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
            (p) => this.obj().id === id && this.managesGroups.set((p.total ?? 0) > 0),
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

  protected choose(o: Ref): void {
    this.patch({ others: [...(this.form()?.others ?? []), o] });
  }

  protected unchoose(o: Ref): void {
    this.patch({ others: (this.form()?.others ?? []).filter((x) => x.id !== o.id) });
  }

  protected closeAdd(): void {
    if (this.form()?.renew === false) this.form.set(null);
  }

  protected outside(e: Event): void {
    if (this.form()?.renew === false && !this.host.querySelector('.kit-section-head .pop')?.contains(e.target as Node)) this.form.set(null);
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

  protected reload(keep = false): void {
    const id = this.obj().id;
    const q = this.q().trim();
    const expiring = this.expiring();
    void this.paging.load(
      (after) => (this.members() ? this.api.members(id, { q, expiring, after }) : this.api.memberships(id, { q, expiring, after })),
      keep,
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

  protected open(r: Row | null): void {
    this.notices.clear();
    this.formErrors.set([]);
    this.rowError.set(null);
    this.form.set(r ? { renew: true, others: [this.other(r)], expires: day(r.expires_at), note: r.note } : { renew: false, others: [], expires: '', note: '' });
    if (!r && !this.members()) void this.loadCurrentGroups();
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
      this.reload(true);
      if (!this.members()) this.currentGroups.update((ids) => [...ids, ...done.map((o) => o.id)]);
    }
    if (failed.length) {
      this.formErrors.set(failed);
      this.patch({ others: f.others.filter((o) => !done.includes(o)) });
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
      this.reload(true);
    } catch (err) {
      this.rowError.set({ id: this.other(r).id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }
}

