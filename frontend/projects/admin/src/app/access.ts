import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { type AclEntry, AdminApi, type DirObject, type Effective, type Ref } from './admin-api';
import { Chip } from './chip';
import { GrantRow } from './grant-row';
import { Notices } from './notices';
import { Picker } from './picker';
import { type AccessView, PERMISSIONS, displayName, grantable, revocable } from './rules';

/** Incoming entries: those on the object first, then the inherited ones, nearest folder first. */
export function incomingOrder(entries: readonly AclEntry[]): AclEntry[] {
  const own = entries.filter((e) => !e.inherited);
  const up = entries.filter((e) => e.inherited);
  const depth = (e: AclEntry) => e.target.path?.length ?? 0;
  return [...own, ...up.map((e, i) => ({ e, i })).sort((a, b) => depth(b.e) - depth(a.e) || a.i - b.i).map((x) => x.e)];
}

/** Entries of one principal on one target, alike in recursion, inheritance and derivation: one row. */
export interface AclGroup {
  key: string;
  principal: Ref;
  target: Ref;
  via?: Ref;
  recursive: boolean;
  inherited: boolean;
  /** In the permissions' order. */
  entries: AclEntry[];
}

/** One row per principal and target (design Decision 10, run 2): in the order of each row's first entry. */
export function groupEntries(entries: readonly AclEntry[]): AclGroup[] {
  const order = PERMISSIONS.map((x) => x.p);
  const rows = new Map<string, AclGroup>();
  for (const e of entries) {
    const key = [e.principal.id, e.target.id, e.recursive, e.inherited, e.via?.id ?? ''].join('|');
    const g = rows.get(key);
    if (g) g.entries.push(e);
    else rows.set(key, { key, principal: e.principal, target: e.target, via: e.via, recursive: e.recursive, inherited: e.inherited, entries: [e] });
  }
  for (const g of rows.values()) g.entries.sort((a, b) => order.indexOf(a.permission) - order.indexOf(b.permission));
  return [...rows.values()];
}

/** The revoke question, naming everything; a derived entry says whom else it affects. */
export function revokeQuestion(e: AclEntry): string {
  const q = `Revoke ${e.permission}${e.recursive ? ' (and below)' : ''} on ${displayName(e.target)} from ${displayName(e.principal)}?`;
  if (!e.via) return q;
  return e.via.kind === 'group' ? `${q} This affects every member of ${displayName(e.via)}.` : `${q} This affects every user in ${displayName(e.via)} and below.`;
}

/**
 * The Access section (design Decision 10): Incoming (entries that apply to the object) and Outgoing
 * (entries naming it as principal, optionally also through its groups and folders), one five-column
 * row per entry, the grant form aligned below, and "Check a user" under Incoming.
 */
@Component({
  selector: 'idp-access',
  imports: [Chip, GrantRow, Icon, Picker, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ current() === 'incoming' ? 'Who has access to this ' + obj().kind : 'Access held by this ' + obj().kind }}</h2>
        <span class="heads">
          @if (current() === 'outgoing') {
            <nav class="seg" aria-label="Which entries">
              <a [routerLink]="[]" [queryParams]="{ through: '0' }" queryParamsHandling="merge" [class.on]="!all()" [attr.aria-current]="!all() ? 'page' : null" title="Entries naming this {{ obj().kind }}">Direct</a>
              <a [routerLink]="[]" [queryParams]="{ through: '1' }" queryParamsHandling="merge" [class.on]="all()" [attr.aria-current]="all() ? 'page' : null" title="Also entries held through its groups and folders">All</a>
            </nav>
          }
          @if (views().length > 1) {
            <nav class="seg" aria-label="Access view">
              <a [routerLink]="[]" [queryParams]="{ view: null, through: null }" [class.on]="current() === 'incoming'" [attr.aria-current]="current() === 'incoming' ? 'page' : null">Incoming</a>
              <a [routerLink]="[]" [queryParams]="{ view: 'outgoing' }" queryParamsHandling="merge" [class.on]="current() === 'outgoing'" [attr.aria-current]="current() === 'outgoing' ? 'page' : null">Outgoing</a>
            </nav>
          }
        </span>
      </div>
      @if (error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      <div class="acl-grid" role="table" [attr.aria-label]="current() === 'incoming' ? 'Incoming entries' : 'Outgoing entries'">
        <div class="acl-head" role="row"><span role="columnheader">{{ current() === 'incoming' ? 'Who' : 'Through' }}</span><span role="columnheader">May</span><span></span><span role="columnheader">On</span><span></span></div>
        @for (g of groups(); track g.key; let i = $index) {
          @if (current() === 'incoming' && g.inherited && (i === 0 || !groups()[i - 1].inherited)) {
            <div class="acl-sep" role="row">Inherited from folders above</div>
          }
          <div class="acl-row" role="row">
            <div class="acl-who" role="cell">
              @if (current() === 'incoming') {
                <idp-chip [obj]="g.principal" />
              } @else if (g.via; as via) {
                <span class="acl-via">via</span> <idp-chip [obj]="via" />
              }
            </div>
            <div class="acl-may" role="cell">
              @for (e of g.entries; track e.id) {
                <span class="perm-pill">{{ e.permission }}
                  @if (current() === 'outgoing' || !e.inherited) {
                    @if (revocable(e)) {
                      <button type="button" [disabled]="busy()" [attr.aria-label]="'Revoke ' + e.permission + ' from ' + name(e.principal)" title="Revoke" (click)="asking.set(e.id)"><idp-icon name="x" /></button>
                    }
                  }
                </span>
              }
              @if (g.recursive) { <span class="below-tag" title="Also everything below"><idp-icon name="corner-down-right" /> below</span> }
            </div>
            <div class="acl-arrow" aria-hidden="true"><idp-icon name="arrow-right" /></div>
            <div class="acl-on" role="cell">
              @if (g.target.id === obj().id) { <span class="acl-self">this {{ obj().kind }}</span> } @else { <idp-chip [obj]="g.target" /> }
            </div>
            <div class="acl-act" role="cell">
              @if (current() === 'incoming' && g.inherited) {
                <a class="icon-btn" [routerLink]="['/objects', g.target.id, 'access']" [title]="'Change on ' + name(g.target)" [attr.aria-label]="'Open the access of ' + name(g.target)"><idp-icon name="arrow-right" /></a>
              }
            </div>
          </div>
          @for (e of g.entries; track e.id) {
            @if (asking() === e.id) {
              <div class="acl-row confirm" role="row">
                <span class="ask">
                  <span>{{ question(e) }}</span>
                  <button type="button" class="danger" [disabled]="busy()" (click)="revoke(e)">Revoke</button>
                  <button type="button" class="ghost" (click)="asking.set(null)">Cancel</button>
                </span>
              </div>
            }
            @if (rowError()?.id === e.id) { <div class="acl-row confirm kit-field-error" role="row">{{ rowError()!.message }}</div> }
          }
        } @empty {
          @if (!loading()) {
            <div class="acl-sep none" role="row">
              {{ current() === 'incoming' ? 'No entries.' : 'No entries on objects whose access you administer.' }}
            </div>
          }
        }
        @if (mayGrant()) {
          <idp-grant-row [obj]="obj()" [view]="current()" (granted)="load()" />
        }
      </div>
    </section>
    @if (current() === 'outgoing') {
      <p class="muted below">Lists the entries on objects whose access you administer.</p>
    } @else {
      <details class="card check-user">
        <summary><h2>Check a user</h2><span class="muted">What may a user do here, and why?</span></summary>
        <div class="pick"><idp-picker label="Search users…" [kinds]="['user']" (picked)="check($event)" /></div>
        @if (checkError(); as e) { <p class="kit-msg bad" role="alert">{{ e }}</p> }
        @if (checked_(); as c) {
          <p class="answer">
            <strong>{{ name(c.user) }}</strong>
            @if (c.result.permissions.length) { holds <strong>{{ c.result.permissions.join(', ') }}</strong> } @else { holds nothing here }
            @if (c.result.read_from_below) { <span> — read from access to objects inside {{ name(obj()) }}</span> }
          </p>
          @if (c.result.entries.length) {
            <div class="acl-grid flat">
              @for (g of checkGroups(); track g.key) {
                <div class="acl-row">
                  <div class="acl-who"><idp-chip [obj]="g.principal" /></div>
                  <div class="acl-may">
                    @for (e of g.entries; track e.id) { <span class="perm-pill">{{ e.permission }}</span> }
                    @if (g.recursive) { <span class="below-tag"><idp-icon name="corner-down-right" /> below</span> }
                  </div>
                  <div class="acl-arrow" aria-hidden="true"><idp-icon name="arrow-right" /></div>
                  <div class="acl-on">@if (g.target.id === obj().id) { <span class="acl-self">this {{ obj().kind }}</span> } @else { <idp-chip [obj]="g.target" /> }</div>
                  <div class="acl-act"></div>
                </div>
              }
            </div>
          }
        }
      </details>
    }
  `,
  styles: `
    .confirm { display: block; background: var(--tone-bad-bg); }
    .confirm:hover { background: var(--tone-bad-bg); }
    .ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); font-size: var(--font-size-s); }
    .ask > span { flex: 1 1 16rem; }
    .none { text-transform: none; letter-spacing: 0; font-weight: 400; font-size: var(--font-size-s); padding-bottom: var(--space-4); }
    .none::after { display: none; }
    .heads { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .below { margin: 0; padding: 0 var(--space-2); font-size: var(--font-size-s); }
    .check-user summary { display: flex; align-items: baseline; flex-wrap: wrap; gap: var(--space-1) var(--space-3); cursor: pointer; list-style: none; }
    .check-user summary::-webkit-details-marker { display: none; }
    .check-user summary h2 { margin: 0; }
    .check-user summary::before { content: '›'; color: var(--color-text-muted); transition: transform var(--transition-fast); }
    .check-user[open] summary::before { transform: rotate(90deg); }
    .pick { max-width: 28rem; margin-top: var(--space-4); }
    .answer { margin: var(--space-4) 0 var(--space-2); }
    .flat .acl-row { padding-left: 0; padding-right: 0; }
    .flat .acl-row + .acl-row::before { left: 0; right: 0; }
  `,
})
export class Access {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<DirObject>();
  /** The views the object offers (rules.accessViews). */
  readonly views = input.required<AccessView[]>();
  /** `?view=`: absent or unknown means the first offered view. */
  readonly view = input<string>();
  /** `?through=`: 1 all entries, 0 direct ones; absent: all for a user, direct otherwise. */
  readonly through = input<string>();
  protected readonly all = computed(() => this.through() === '1' || (this.through() !== '0' && this.obj().kind === 'user'));
  protected readonly current = computed<AccessView>(() =>
    this.view() === 'outgoing' && this.views().includes('outgoing') ? 'outgoing' : (this.views()[0] ?? 'incoming'),
  );
  protected readonly revocable = revocable;
  protected readonly question = revokeQuestion;
  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly groups = computed(() => groupEntries(this.entries()));
  protected readonly checkGroups = computed(() => groupEntries(this.checked_()?.result.entries ?? []));
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  protected readonly busy = signal(false);
  protected readonly asking = signal<string | null>(null);
  protected readonly mayGrant = computed(() => (this.current() === 'incoming' ? grantable(this.obj()).length > 0 : true));
  protected readonly checked_ = signal<{ user: Ref; result: Effective } | null>(null);
  protected readonly checkError = signal<string | null>(null);
  private seq = 0;

  constructor() {
    effect(() => {
      this.obj().id;
      this.current();
      this.all();
      untracked(() => {
        this.entries.set([]);
        this.asking.set(null);
        this.rowError.set(null);
        void this.load();
      });
    });
  }

  protected name(o: Ref): string {
    return displayName(o);
  }

  async load(): Promise<void> {
    const id = this.obj().id;
    const view = this.current();
    const seq = ++this.seq;
    this.loading.set(true);
    this.error.set(null);
    try {
      const items = view === 'incoming' ? incomingOrder(await this.api.acl(id)) : await this.api.principalAcl(id, this.all() ? 'all' : 'direct');
      if (seq === this.seq) this.entries.set(items);
    } catch (err) {
      if (seq === this.seq) this.error.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }

  protected async revoke(e: AclEntry): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.rowError.set(null);
    try {
      await this.api.revoke(e.target.id, e.id);
      this.asking.set(null);
      this.notices.say(`Revoked ${e.permission}${e.recursive ? ' (and below)' : ''} on ${displayName(e.target)} from ${displayName(e.principal)}.`);
      await this.load();
    } catch (err) {
      this.asking.set(null);
      this.rowError.set({ id: e.id, message: apiError(err).message });
    } finally {
      this.busy.set(false);
    }
  }

  protected async check(user: DirObject): Promise<void> {
    this.checkError.set(null);
    try {
      this.checked_.set({ user, result: await this.api.effective(this.obj().id, user.id) });
    } catch (err) {
      this.checkError.set(apiError(err).message);
    }
  }
}
