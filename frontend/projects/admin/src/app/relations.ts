import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Icon, apiError } from '@idp/kit';
import { AdminApi, type GroupObj, type Member, type Membership, type Ref, type UserObj } from './admin-api';
import { Chip } from './chip';
import { Confirm } from './confirm';
import { Notices } from './notices';
import { Paging } from './paging';
import { Picker } from './picker';
import { can, day, displayName, fromLocalInput, toLocalInput } from './rules';

type Row = Member | Membership;
type Mode = 'members' | 'memberships';

interface Form {
  renew: boolean;
  /** The member (members) or the group (memberships) being added or renewed. */
  other: Ref | null;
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
  imports: [Chip, Confirm, Icon, Picker],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ members() ? 'Members' : 'Memberships' }}</h2>
        @if (mayAdd() && !form()) {
          <button type="button" (click)="open(null)"><idp-icon name="plus" /> {{ members() ? 'Add member' : 'Add to group' }}</button>
        }
      </div>
      @if (form(); as f) {
        <div class="inline-form">
          @if (f.other; as o) {
            <div class="form-row picked">
              <span class="muted">{{ f.renew ? 'Renew' : 'Add' }}</span>
              <idp-chip [obj]="o" [link]="false" />
              @if (!f.renew) { <button type="button" class="link-btn" (click)="patch({ other: null })">Change</button> }
            </div>
            <div class="form-row">
              <div class="grow"><label [for]="id + '-exp'">Expires (optional)</label><input [id]="id + '-exp'" type="datetime-local" [value]="f.expires" (input)="patch({ expires: value($event) })" /></div>
              <div class="grow2"><label [for]="id + '-note'">Note (optional)</label><input [id]="id + '-note'" [value]="f.note" (input)="patch({ note: value($event) })" /></div>
            </div>
            @if (formError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
            <div class="kit-form-actions">
              <button type="button" class="primary" [disabled]="busy()" (click)="save()"><idp-icon name="check" /> {{ f.renew ? 'Renew' : 'Add' }}</button>
              <button type="button" class="ghost" (click)="form.set(null)">Cancel</button>
            </div>
          } @else {
            @if (members()) {
              <idp-picker label="Search users…" [kinds]="['user']" [exclude]="loadedIds()" [autofocus]="true" (picked)="patch({ other: $event })" />
            } @else {
              <idp-picker label="Search groups you manage…" [kinds]="['group']" need="members" [exclude]="currentGroups()" [autofocus]="true"
                emptyText="No other group you may add members to." (picked)="patch({ other: $event })" />
            }
            <div class="kit-form-actions"><button type="button" class="ghost" (click)="form.set(null)">Cancel</button></div>
          }
        </div>
      }
      <div class="toolbar">
        <div class="search-field">
          <idp-icon name="search" />
          <input type="search" autocomplete="off" [attr.aria-label]="members() ? 'Filter members' : 'Filter groups'" [placeholder]="members() ? 'Filter members…' : 'Filter groups…'" [value]="q()" (input)="type($event)" />
        </div>
        <label class="check"><input type="checkbox" [checked]="expiring()" (change)="expiring.set(checked($event)); reload()" /> Expiring only</label>
      </div>
      @if (paging.error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <ul class="rows">
        @for (r of paging.items(); track other(r).id) {
          <li class="row">
            <idp-chip [obj]="other(r)" />
            <span class="row-meta">
              @if (r.expires_at) { <span class="pill warn"><idp-icon name="clock" /> until {{ day(r.expires_at) }}</span> }
              @if (r.note) { <span class="note">“{{ r.note }}”</span> }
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
    .grow { flex: 1 1 13rem; } .grow2 { flex: 2 1 16rem; }
    .toolbar { border-top: 0; padding-top: 0; }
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
  protected readonly formError = signal<string | null>(null);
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
    return `Remove ${user} from ${group}?`;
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
    this.formError.set(null);
    this.rowError.set(null);
    this.form.set(r ? { renew: true, other: this.other(r), expires: toLocalInput(r.expires_at), note: r.note } : { renew: false, other: null, expires: '', note: '' });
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
    if (!f?.other) return;
    const { group, member } = this.pair(f.other);
    this.notices.clear();
    this.busy.set(true);
    this.formError.set(null);
    try {
      await this.api.addMember(group.id, member.id, fromLocalInput(f.expires), f.note);
      this.form.set(null);
      this.notices.say(`${f.renew ? 'Renewed' : 'Added'} ${displayName(member)} ${f.renew ? 'in' : 'to'} ${displayName(group)}.`);
      this.reload(true);
    } catch (err) {
      this.formError.set(apiError(err).message);
    } finally {
      this.busy.set(false);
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

