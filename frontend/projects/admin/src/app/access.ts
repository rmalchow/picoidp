import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, apiError } from '@idp/kit';
import { type AclEntry, AdminApi, type DirObject, type Effective, type ListObj, type Ref } from './admin-api';
import { Chip } from './chip';
import { GrantRow } from './grant-row';
import { Action, Notices } from './notices';
import { Picker } from './picker';
import { type Key, T, t } from './i18n';
import { type AccessView, PERMISSIONS, displayName, grantable, revocable, words } from './rules';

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

/** "this folder", "this user", …: the object's own side in a row, by kind. */
export function thisKind(kind: string): Key {
  return `admin.access.this_${kind}` as Key;
}

/** The revoke question, naming everything; a derived entry says whom else it affects. */
export function revokeQuestion(e: AclEntry): string {
  const q = t(e.recursive ? 'admin.access.revoke_q_below' : 'admin.access.revoke_q', { permission: e.permission, target: displayName(e.target), principal: displayName(e.principal) });
  if (!e.via) return q;
  return `${q} ${t(e.via.kind === 'group' ? 'admin.access.affects_members' : 'admin.access.affects_folder', { name: displayName(e.via) })}`;
}

/**
 * The Access section (design Decision 10): Incoming (entries that apply to the object) and Outgoing
 * (entries naming it as principal, always also those through its groups and folders), one five-column
 * row per entry, the grant form aligned below, and "Check a user" under Incoming.
 */
@Component({
  selector: 'idp-access',
  imports: [Chip, GrantRow, Icon, Picker, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <section class="kit-card flush">
      <div class="kit-card-head">
        <h2>{{ heading() | t }}</h2>
        <span class="heads">
          @if (views().length > 1) {
            <nav class="kit-seg" [attr.aria-label]="'admin.access.view' | t">
              <a [routerLink]="[]" [queryParams]="{ view: null }" [class.is-current]="current() === 'incoming'" [attr.aria-current]="current() === 'incoming' ? 'page' : null">{{ 'admin.access.incoming' | t }}</a>
              <a [routerLink]="[]" [queryParams]="{ view: 'outgoing' }" queryParamsHandling="merge" [class.is-current]="current() === 'outgoing'" [attr.aria-current]="current() === 'outgoing' ? 'page' : null">{{ 'admin.access.outgoing' | t }}</a>
            </nav>
          }
        </span>
      </div>
      @if (error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ e }}</p> }
      <div class="idp-acl-grid" role="table" [attr.aria-label]="(current() === 'incoming' ? 'admin.access.incoming_entries' : 'admin.access.outgoing_entries') | t">
        <div class="idp-acl-head" role="row"><span role="columnheader">{{ (current() === 'incoming' ? 'admin.access.who' : 'admin.access.through') | t }}</span><span role="columnheader">{{ 'admin.access.may' | t }}</span><span></span><span role="columnheader">{{ 'admin.access.on' | t }}</span><span></span></div>
        @for (g of groups(); track g.key; let i = $index) {
          @if (current() === 'incoming' && g.inherited && (i === 0 || !groups()[i - 1].inherited)) {
            <div class="idp-acl-sep" role="row">{{ 'admin.access.inherited' | t }}</div>
          }
          <div class="idp-acl-row" role="row">
            <div class="idp-acl-who" role="cell">
              @if (current() === 'incoming') {
                <idp-chip [obj]="g.principal" />
              } @else if (g.via; as via) {
                <idp-chip [obj]="via" />
              } @else {
                <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip>
              }
            </div>
            <div class="idp-acl-may" role="cell">
              @for (e of g.entries; track e.id) {
                <span class="kit-pill info">{{ e.permission }}
                  @if (current() === 'outgoing' || !e.inherited) {
                    @if (revocable(e)) {
                      <button type="button" [disabled]="busy()" [attr.aria-label]="'admin.access.revoke_from' | t: { permission: e.permission, name: name(e.principal) }" [title]="'admin.access.revoke' | t" (click)="asking.set(e.id)"><idp-icon name="x" /></button>
                    }
                  }
                </span>
              }
              @if (g.recursive) { <span class="idp-below-tag" [title]="'admin.access.everything_below' | t"><idp-icon name="corner-down-right" /> {{ 'admin.access.below' | t }}</span> }
            </div>
            <div class="idp-acl-arrow" aria-hidden="true"><idp-icon name="arrow-right" /></div>
            <div class="idp-acl-on" role="cell">
              @if (g.target.id === obj().id) { <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip> } @else { <idp-chip [obj]="g.target" /> }
            </div>
            <div class="idp-acl-act" role="cell">
              @if (current() === 'incoming' && g.inherited) {
                <a class="kit-btn icon" [routerLink]="['/objects', g.target.id, 'access']" [title]="'admin.access.change_on' | t: { name: name(g.target) }" [attr.aria-label]="'admin.access.open_access_of' | t: { name: name(g.target) }"><idp-icon name="arrow-right" /></a>
              }
            </div>
          </div>
          @for (e of g.entries; track e.id) {
            @if (asking() === e.id) {
              <div class="idp-acl-row confirm" role="row">
                <span class="idp-ask">
                  <span>{{ question(e) }}</span>
                  <button type="button" class="kit-btn danger" [disabled]="busy()" (click)="revoke(e)">{{ 'admin.access.revoke' | t }}</button>
                  <button type="button" class="kit-btn ghost" (click)="asking.set(null)">{{ 'admin.common.cancel' | t }}</button>
                </span>
              </div>
            }
            @if (rowError()?.id === e.id) { <div class="idp-acl-row confirm kit-field-error" role="row">{{ rowError()!.message }}</div> }
          }
        } @empty {
          @if (!loading()) {
            <div class="idp-acl-sep none" role="row">
              {{ (current() === 'incoming' ? 'admin.access.no_entries' : 'admin.access.no_outgoing') | t }}
            </div>
          }
        }
        @if (mayGrant()) {
          <idp-grant-row [obj]="obj()" [view]="current()" (granted)="load()" />
        }
      </div>
    </section>
    @if (current() === 'outgoing') {
      <p class="muted below">{{ 'admin.access.outgoing_note' | t }}</p>
    } @else {
      <details class="kit-card check-user">
        <summary><h2>{{ 'admin.access.check_user' | t }}</h2><span class="muted">{{ 'admin.access.check_user_sub' | t }}</span></summary>
        <div class="pick"><idp-picker [label]="'admin.access.search_users' | t" [kinds]="['user']" (picked)="check($event)" /></div>
        @if (checkError(); as e) { <p class="kit-notice bad" role="alert">{{ e }}</p> }
        @if (checked_(); as c) {
          <p class="answer">
            <strong>{{ name(c.user) }}</strong>
            @if (c.result.permissions.length) { {{ 'admin.access.holds' | t }} <strong>{{ words(c.result.permissions) }}</strong> } @else { {{ 'admin.access.holds_nothing' | t }} }
            @if (c.result.read_from_below) { <span>{{ 'admin.access.read_from_below' | t: { name: name(obj()) } }}</span> }
            @if (c.result.read_as_member) { <span>{{ 'admin.access.read_as_member' | t: { name: name(obj()) } }}</span> }
          </p>
          @if (c.result.entries.length) {
            <div class="idp-acl-grid flat">
              @for (g of checkGroups(); track g.key) {
                <div class="idp-acl-row">
                  <div class="idp-acl-who"><idp-chip [obj]="g.principal" /></div>
                  <div class="idp-acl-may">
                    @for (e of g.entries; track e.id) { <span class="kit-pill info">{{ e.permission }}</span> }
                    @if (g.recursive) { <span class="idp-below-tag"><idp-icon name="corner-down-right" /> {{ 'admin.access.below' | t }}</span> }
                  </div>
                  <div class="idp-acl-arrow" aria-hidden="true"><idp-icon name="arrow-right" /></div>
                  <div class="idp-acl-on">@if (g.target.id === obj().id) { <idp-chip [obj]="obj()" [link]="false"><span class="kit-pill">{{ thisKind(obj().kind) | t }}</span></idp-chip> } @else { <idp-chip [obj]="g.target" /> }</div>
                  <div class="idp-acl-act"></div>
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
    .idp-ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); font-size: var(--font-size-s); }
    .idp-ask > span { flex: 1 1 16rem; }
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
    .flat .idp-acl-row { padding-left: 0; padding-right: 0; }
    .flat .idp-acl-row + .idp-acl-row::before { left: 0; right: 0; }
  `,
})
export class Access {
  protected readonly words = words;
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<DirObject>();
  /** The views the object offers (rules.accessViews). */
  readonly views = input.required<AccessView[]>();
  /** `?view=`: absent or unknown means the first offered view. */
  readonly view = input<string>();
  protected readonly current = computed<AccessView>(() =>
    this.view() === 'outgoing' && this.views().includes('outgoing') ? 'outgoing' : (this.views()[0] ?? 'incoming'),
  );
  protected readonly revocable = revocable;
  protected readonly question = revokeQuestion;
  protected readonly thisKind = thisKind;
  protected readonly heading = computed(() => `admin.access.${this.current() === 'incoming' ? 'who' : 'held'}_${this.obj().kind}` as Key);
  protected readonly entries = signal<AclEntry[]>([]);
  protected readonly groups = computed(() => groupEntries(this.entries()));
  protected readonly checkGroups = computed(() => groupEntries(this.checked_()?.result.entries ?? []));
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly rowError = signal<{ id: string; message: string } | null>(null);
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  protected readonly asking = signal<string | null>(null);
  protected readonly mayGrant = computed(() => (this.current() === 'incoming' ? grantable(this.obj()).length > 0 : true));
  protected readonly checked_ = signal<{ user: Ref; result: Effective } | null>(null);
  protected readonly checkError = signal<string | null>(null);
  private seq = 0;

  constructor() {
    effect(() => {
      this.obj().id;
      this.current();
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
      const items = view === 'incoming' ? incomingOrder(await this.api.acl(id)) : await this.api.principalAcl(id);
      if (seq === this.seq) this.entries.set(items);
    } catch (err) {
      if (seq === this.seq) this.error.set(apiError(err).message);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }

  protected async revoke(e: AclEntry): Promise<void> {
    this.rowError.set(null);
    await this.action.run(async () => {
      await this.api.revoke(e.target.id, e.id);
      this.asking.set(null);
      this.notices.say(t(e.recursive ? 'admin.access.revoked_below' : 'admin.access.revoked', { permission: e.permission, target: displayName(e.target), principal: displayName(e.principal) }));
      await this.load();
    }, (message) => this.rowError.set({ id: e.id, message }));
    this.asking.set(null);
  }

  protected async check(user: ListObj): Promise<void> {
    this.checkError.set(null);
    try {
      this.checked_.set({ user, result: await this.api.effective(this.obj().id, user.id) });
    } catch (err) {
      this.checkError.set(apiError(err).message);
    }
  }
}
